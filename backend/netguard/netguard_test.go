package netguard

import (
	"context"
	"errors"
	"net/netip"
	"testing"
)

type fakeResolver map[string][]string

func (f fakeResolver) LookupNetIP(_ context.Context, _, host string) ([]netip.Addr, error) {
	raw, ok := f[host]
	if !ok {
		return nil, errors.New("no such host")
	}
	var out []netip.Addr
	for _, r := range raw {
		out = append(out, netip.MustParseAddr(r))
	}
	return out, nil
}

func TestCheckHost(t *testing.T) {
	g := &Guard{
		Resolver: fakeResolver{
			"postgres":          {"172.18.0.2"},
			"nas.lan":           {"192.168.1.20"},
			"rebind.example":    {"127.0.0.1"},
			"meta.example":      {"169.254.169.254"},
			"mixed.example":     {"192.168.1.5", "::1"},
			"internal.example":  {"172.18.0.2"},
			"tailnet.ts.net":    {"100.101.102.103"},
			"public.example":    {"203.0.113.10"},
			"v6mapped.example":  {"::ffff:127.0.0.1"},
			"zero-net.example":  {"0.1.2.3"},
			"alibaba.meta.test": {"100.100.100.200"},
		},
		BlockedHosts: ComposeHosts,
	}
	cases := []struct {
		host    string
		blocked bool
	}{
		{"127.0.0.1", true},
		{"::1", true},
		{"localhost", true},
		{"LOCALHOST.", true},
		{"foo.localhost", true},
		{"169.254.169.254", true},
		{"fe80::1", true},
		{"0.0.0.0", true},
		{"::", true},
		{"224.0.0.1", true},
		{"postgres", true},
		{"clocess_redis", true},
		{"rebind.example", true},
		{"meta.example", true},
		{"mixed.example", true},
		{"internal.example", true},
		{"172.18.0.2", true},
		{"v6mapped.example", true},
		{"zero-net.example", true},
		{"alibaba.meta.test", true},
		{"fd00:ec2::254", true},
		{"", true},
		{"192.168.1.20", false},
		{"10.0.0.5", false},
		{"172.20.1.1", false},
		{"100.64.0.1", false},
		{"fd7a:115c:a1e0::1", false},
		{"nas.lan", false},
		{"tailnet.ts.net", false},
		{"public.example", false},
	}
	for _, tc := range cases {
		err := g.CheckHost(context.Background(), tc.host)
		if got := err != nil; got != tc.blocked {
			t.Errorf("CheckHost(%q) blocked=%v want %v (err %v)", tc.host, got, tc.blocked, err)
		}
		if tc.blocked && err != nil && !errors.Is(err, ErrBlocked) {
			t.Errorf("CheckHost(%q) error %v is not ErrBlocked", tc.host, err)
		}
	}
}

func TestDialControlRechecksDialedIP(t *testing.T) {
	g := &Guard{Resolver: fakeResolver{"postgres": {"172.18.0.2"}}, BlockedHosts: ComposeHosts}
	ctl := g.DialControl(context.Background())
	if err := ctl("tcp", "127.0.0.1:22", nil); !errors.Is(err, ErrBlocked) {
		t.Fatalf("loopback dial not blocked: %v", err)
	}
	if err := ctl("tcp", "172.18.0.2:22", nil); !errors.Is(err, ErrBlocked) {
		t.Fatalf("compose service ip not blocked: %v", err)
	}
	if err := ctl("tcp", "[fd7a:115c:a1e0::1]:22", nil); err != nil {
		t.Fatalf("tailscale v6 blocked: %v", err)
	}
	if err := ctl("tcp", "192.168.1.10:22", nil); err != nil {
		t.Fatalf("lan blocked: %v", err)
	}
}
