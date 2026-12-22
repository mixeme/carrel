// Trusting one self-signed certificate (frame desktop-13: «Trust this
// instance's self-signed certificate … it trusts that one fingerprint,
// checking stays on»). The check of the chain stays on for everything else:
// the transport refuses every certificate but the one whose SHA-256 the
// person was shown and confirmed. Nothing is trusted without a pin.
package main

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

// fingerprintOf is a certificate's SHA-256, lowercase hex without colons, as
// `openssl x509 -fingerprint -sha256` prints it: the one string the person
// confirms and the one the pin holds.
func fingerprintOf(cert *x509.Certificate) string { return x509Sha256(cert) }

func x509Sha256(cert *x509.Certificate) string {
	sum := sha256.Sum256(cert.Raw)
	return hex.EncodeToString(sum[:])
}

// pinnedTransport is the proxy's way to an instance: the usual transport, but
// a TLS check that accepts exactly the pinned certificate. An empty pin
// accepts nothing: the frame's line appears only after a certificate was
// rejected, so there is no unpinned mode here.
func pinnedTransport(pin string) *http.Transport {
	pin = normalisePin(pin)
	return &http.Transport{
		TLSClientConfig: &tls.Config{
			// The chain check is replaced, not dropped: VerifyPeerCertificate
			// below is the only thing that may accept a certificate, and it
			// compares the bytes of the one presented with the pin.
			InsecureSkipVerify: true,
			VerifyPeerCertificate: func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
				if len(rawCerts) == 0 {
					return errors.New("the server presented no certificate")
				}
				if pin == "" {
					return errors.New("the certificate is not trusted: confirm its fingerprint first")
				}
				sum := sha256.Sum256(rawCerts[0])
				if got := hex.EncodeToString(sum[:]); got != pin {
					return fmt.Errorf("the certificate's fingerprint is %s, not the confirmed %s", got, pin)
				}
				return nil
			},
		},
	}
}

// normalisePin is a fingerprint as typed or copied: lowercase, no colons or
// spaces.
func normalisePin(pin string) string {
	pin = strings.ToLower(strings.TrimSpace(pin))
	pin = strings.ReplaceAll(pin, ":", "")
	return strings.ReplaceAll(pin, " ", "")
}
