// Package netguard decides which hosts the backend may open SSH connections to.
//
// Users pair their own machines, which usually sit on a LAN (RFC 1918) or on Tailscale
// (100.64.0.0/10, fd7a:115c:a1e0::/48), so private ranges stay allowed. What is blocked is
// everything that points back into the backend's own host or compose network: loopback,
// link-local (this covers the 169.254.169.254 cloud metadata address), unspecified and
// multicast addresses, a few known metadata IPs, the compose service names and whatever
// IPs those names resolve to.
package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"syscall"
)

var ErrBlocked = errors.New("host is not allowed")

// ComposeHosts are the service and container names from compose.yaml. A remote pointing at one of
// them would reach the database, redis or the monitoring tools from inside the compose network.
var ComposeHosts = []string{
	"postgres", "redis", "backend", "frontend", "beszel", "beszel-agent", "dozzle", "mailpit",
	"clocess_db", "clocess_redis", "clocess_backend", "clocess_frontend",
	"localhost", "host.docker.internal", "gateway.docker.internal",
}

// metadataIPs are cloud metadata endpoints outside the link-local range.
var metadataIPs = []netip.Addr{
	netip.MustParseAddr("100.100.100.200"), // Alibaba Cloud
	netip.MustParseAddr("fd00:ec2::254"),   // AWS IPv6
}

type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

type Guard struct {
	Resolver     Resolver
	BlockedHosts []string
	// AllowIPs are exceptions to the IP rules (not to the blocked names). Empty in production;
	// tests use it to reach an SSH server on 127.0.0.1.
	AllowIPs []netip.Prefix
}

// New returns a guard with the default compose host list and the system resolver.
func New() *Guard {
	return &Guard{Resolver: net.DefaultResolver, BlockedHosts: ComposeHosts}
}

// CheckIP applies the fixed address rules.
func CheckIP(ip netip.Addr) error {
	ip = ip.Unmap()
	switch {
	case !ip.IsValid(),
		ip.IsLoopback(),
		ip.IsLinkLocalUnicast(),
		ip.IsLinkLocalMulticast(),
		ip.IsInterfaceLocalMulticast(),
		ip.IsMulticast(),
		ip.IsUnspecified():
		return fmt.Errorf("%w: %s", ErrBlocked, ip)
	}
	// 0.0.0.0/8 means "this network" and reaches the local host on Linux
	if ip.Is4() && ip.As4()[0] == 0 {
		return fmt.Errorf("%w: %s", ErrBlocked, ip)
	}
	for _, m := range metadataIPs {
		if ip == m {
			return fmt.Errorf("%w: %s", ErrBlocked, ip)
		}
	}
	return nil
}

func normalizeHost(host string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
}

// CheckHost validates a user-supplied host name or IP before anything is dialed.
func (g *Guard) CheckHost(ctx context.Context, host string) error {
	h := normalizeHost(host)
	if h == "" {
		return fmt.Errorf("%w: empty host", ErrBlocked)
	}
	for _, b := range g.BlockedHosts {
		if h == b || strings.HasSuffix(h, ".localhost") {
			return fmt.Errorf("%w: %s", ErrBlocked, h)
		}
	}
	ips, err := g.resolve(ctx, h)
	if err != nil {
		return err
	}
	blocked := g.blockedIPs(ctx)
	for _, ip := range ips {
		if err := g.checkResolved(ip, blocked); err != nil {
			return err
		}
	}
	return nil
}

func (g *Guard) resolve(ctx context.Context, host string) ([]netip.Addr, error) {
	if ip, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{ip}, nil
	}
	ips, err := g.Resolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve host: %w", err)
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("cannot resolve host %s", host)
	}
	return ips, nil
}

// blockedIPs resolves the compose names; outside compose they do not resolve and are skipped.
func (g *Guard) blockedIPs(ctx context.Context) map[netip.Addr]bool {
	out := map[netip.Addr]bool{}
	for _, b := range g.BlockedHosts {
		ips, err := g.Resolver.LookupNetIP(ctx, "ip", b)
		if err != nil {
			continue
		}
		for _, ip := range ips {
			out[ip.Unmap()] = true
		}
	}
	return out
}

func (g *Guard) checkResolved(ip netip.Addr, blocked map[netip.Addr]bool) error {
	for _, p := range g.AllowIPs {
		if p.Contains(ip.Unmap()) {
			return nil
		}
	}
	if err := CheckIP(ip); err != nil {
		return err
	}
	if blocked[ip.Unmap()] {
		return fmt.Errorf("%w: %s belongs to an internal service", ErrBlocked, ip.Unmap())
	}
	return nil
}

// DialControl is a net.Dialer Control hook that checks the address actually being dialed,
// so a DNS answer that changes between CheckHost and the dial (rebinding) is still caught.
func (g *Guard) DialControl(ctx context.Context) func(network, address string, c syscall.RawConn) error {
	return func(network, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil {
			return fmt.Errorf("%w: %s", ErrBlocked, address)
		}
		return g.checkResolved(ap.Addr(), g.blockedIPs(ctx))
	}
}
