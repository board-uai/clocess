// Package sshconn opens SSH connections to paired servers with host-key pinning and the
// SSRF guard applied to the address that is actually dialed.
package sshconn

import (
	"context"
	"errors"
	"net"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/crypto/ssh"
)

var ErrHostKeyMismatch = errors.New("host key mismatch")

type Target struct {
	Host string
	Port int32
	User string
}

type Dialer struct {
	// Control runs on every dialed address; production sets it to netguard's DialControl.
	// nil means no check and is only used by tests that dial 127.0.0.1.
	Control func(ctx context.Context) func(network, address string, c syscall.RawConn) error
	Timeout time.Duration
}

// Dial authenticates with privateKeyPEM. expectedFingerprint == "" accepts any host key (trust on
// first use, only for pairing a new server); otherwise a different key fails with ErrHostKeyMismatch.
func (d Dialer) Dial(ctx context.Context, t Target, privateKeyPEM []byte, expectedFingerprint string) (*ssh.Client, string, error) {
	signer, err := ssh.ParsePrivateKey(privateKeyPEM)
	if err != nil {
		return nil, "", err
	}
	var fingerprint string
	cfg := &ssh.ClientConfig{
		User: t.User,
		Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
			fingerprint = ssh.FingerprintSHA256(key)
			if expectedFingerprint != "" && fingerprint != expectedFingerprint {
				return ErrHostKeyMismatch
			}
			return nil
		},
		Timeout: d.Timeout,
	}
	nd := net.Dialer{Timeout: d.Timeout}
	if d.Control != nil {
		nd.Control = d.Control(ctx)
	}
	addr := net.JoinHostPort(t.Host, strconv.Itoa(int(t.Port)))
	conn, err := nd.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, "", err
	}
	if d.Timeout > 0 {
		_ = conn.SetDeadline(time.Now().Add(d.Timeout))
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, addr, cfg)
	if err != nil {
		_ = conn.Close()
		return nil, "", err
	}
	// the handshake is done, transfers may take as long as they need
	_ = conn.SetDeadline(time.Time{})
	return ssh.NewClient(c, chans, reqs), fingerprint, nil
}
