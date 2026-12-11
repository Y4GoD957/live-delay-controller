package output

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"time"
)

// Probe checks that the server of a destination can be reached, including the
// TLS handshake for RTMPS. It deliberately does not publish, which on a real
// platform could start a broadcast, so it does not verify the stream key.
func (d Destination) Probe(ctx context.Context, tlsConfig *tls.Config) (time.Duration, error) {
	u, err := d.target()
	if err != nil {
		return 0, err
	}
	port := u.Port()
	if port == "" {
		port = "1935"
		if u.Scheme == "rtmps" {
			port = "443"
		}
	}
	ctx, cancel := context.WithTimeout(ctx, connectTimeout)
	defer cancel()

	var dialer interface {
		DialContext(ctx context.Context, network, address string) (net.Conn, error)
	} = &net.Dialer{}
	if u.Scheme == "rtmps" {
		dialer = &tls.Dialer{Config: tlsConfig}
	}
	start := time.Now()
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(u.Hostname(), port))
	if err != nil {
		return 0, errors.New(d.redact(fmt.Sprintf("cannot reach the server: %v", err)))
	}
	elapsed := time.Since(start)
	return elapsed, conn.Close()
}
