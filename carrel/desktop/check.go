// The instance check of the first Remote launch (D-2): the answer names what
// answered — the health code, the certificate's issuer and day, the server's
// version — not «could not connect». The same idea as connecting to a DAV
// server (S-6): every second self-hosted instance trips on its own
// certificate, and the person must see what they are standing on.
package main

import (
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// instanceCheck is what the check learned about one address.
type instanceCheck struct {
	Healthz int // the code of the liveliness check
	// Version and Commit are the build the instance names (/api/version,
	// C-5.1); empty when it does not answer with one.
	Version string
	Commit  string
	// CertIssuer and CertExpires name the certificate of an https address;
	// empty and zero on plain http.
	CertIssuer  string
	CertExpires time.Time
	// CertPrint is that certificate's SHA-256 (lowercase hex, no colons): what
	// the person confirms to trust a self-signed instance (frame desktop-13),
	// and what the pin holds.
	CertPrint string
}

// checkInstance asks the address what it is: healthz, /api/version, and — for
// https — who signed the certificate and until when. A refusal is an error
// that names the address and what went wrong, never a bare «no».
func checkInstance(addr string) (instanceCheck, error) {
	var out instanceCheck

	// The check's client skips verification on purpose: D-2 names the
	// self-signed certificate instead of refusing it, and this is the one
	// place the product does so — the check reports what it saw, the sign-in
	// after it goes through the verified proxy as usual.
	client := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
	resp, err := client.Get(instanceURL(addr, "healthz"))
	if err != nil {
		return out, fmt.Errorf("%s: no answer in 10 s: %v", addr, err)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<10))
	_ = resp.Body.Close()
	out.Healthz = resp.StatusCode

	// The version reads even from an instance that has nobody signed in.
	vresp, err := client.Get(instanceURL(addr, "api/version"))
	if err == nil {
		var v struct {
			Version string `json:"version"`
			Commit  string `json:"commit"`
		}
		if json.NewDecoder(io.LimitReader(vresp.Body, 4<<10)).Decode(&v) == nil {
			out.Version, out.Commit = v.Version, v.Commit
		}
		_ = vresp.Body.Close()
	}

	// The certificate: the connection is made again, TLS-wise only, so the
	// chain is read even on a self-signed one — the check reports it, not
	// refuses it (D-2). Plain http leaves both fields empty. The issuer is
	// the organisation: Let's Encrypt signs as «R3»/«E1» without a common
	// name, and a person recognises «Let's Encrypt», not «R3».
	if u := tlsOf(addr); u != "" {
		conn, err := (&netdialer{}).tlsDial(u)
		if err == nil {
			st := conn.ConnectionState()
			if len(st.PeerCertificates) > 0 {
				cert := st.PeerCertificates[0]
				out.CertIssuer = issuerOf(cert)
				out.CertExpires = cert.NotAfter
				out.CertPrint = fingerprintOf(cert)
			}
			_ = conn.Close()
		}
	}
	return out, nil
}

// checkSentence is what the check learned, in one line: the address, the
// health code, the server's version and commit, the certificate's issuer and
// day when there is one. The words of the settings page's Check (D-2).
func checkSentence(addr string, c instanceCheck) string {
	out := fmt.Sprintf("%s: healthz %d", strings.TrimSuffix(addr, "/"), c.Healthz)
	switch {
	case c.Version != "" && c.Commit != "":
		out += ", server " + c.Version + " (" + c.Commit + ")"
	case c.Version != "":
		out += ", server " + c.Version
	default:
		out += ", server names no version"
	}
	if !c.CertExpires.IsZero() {
		out += fmt.Sprintf(", certificate %s, until %s", c.CertIssuer, c.CertExpires.Format("2006-01-02"))
	}
	if c.CertPrint != "" {
		out += ", fingerprint " + c.CertPrint
	}
	return out
}
