package main

// The TLS half of the instance check: the host is cut out of the address, and
// the certificate is read from a bare handshake — one that does not verify and
// so reports a self-signed one instead of refusing it (D-2).

import (
	"crypto/tls"
	"crypto/x509"
	"net"
	"net/url"
	"time"
)

// tlsOf is the host:port behind an https address; empty on plain http.
func tlsOf(addr string) string {
	u, err := url.Parse(addr)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return ""
	}
	host := u.Host
	if _, _, err := net.SplitHostPort(host); err != nil {
		host += ":443"
	}
	return host
}

// tlsDial makes the handshake without verification: the check is exactly the
// place where a self-signed certificate is named, not refused.
func (netdialer) tlsDial(host string) (*tls.Conn, error) {
	d := &net.Dialer{Timeout: 10 * time.Second}
	return tls.DialWithDialer(d, "tcp", host, &tls.Config{InsecureSkipVerify: true})
}

// netdialer keeps the TLS dial in one place, apart from the HTTP checks.
type netdialer struct{}

// issuerOf is who signed the certificate, named the way a person reads it:
// the organisation — «Let's Encrypt» —, or the common name when there is no
// organisation (a self-signed one often names nothing there either).
func issuerOf(cert *x509.Certificate) string {
	if org := cert.Issuer.Organization; len(org) > 0 && org[0] != "" {
		return org[0]
	}
	return cert.Issuer.CommonName
}
