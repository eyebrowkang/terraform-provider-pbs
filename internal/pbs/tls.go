package pbs

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

// newTLSConfig returns the TLS settings for a server. Without a fingerprint, the system's
// CAs check the certificate. With one, the certificate is pinned, the way PVE connects to
// PBS: its fingerprint is checked, not its chain or its name.
func newTLSConfig(fingerprint string) (*tls.Config, error) {
	cfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if fingerprint == "" {
		return cfg, nil
	}

	want, err := parseFingerprint(fingerprint)
	if err != nil {
		return nil, err
	}
	// The chain isn't checked; VerifyConnection checks the pinned fingerprint instead.
	cfg.InsecureSkipVerify = true
	cfg.VerifyConnection = func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) == 0 {
			return errors.New("the server sent no certificate")
		}
		got := sha256.Sum256(cs.PeerCertificates[0].Raw)
		if got != want {
			return fmt.Errorf("the server's certificate has the fingerprint %s, expected %s",
				formatFingerprint(got), formatFingerprint(want))
		}
		return nil
	}
	return cfg, nil
}

// parseFingerprint reads a SHA-256 fingerprint written as PBS shows it: 32 bytes in hex,
// separated by colons.
func parseFingerprint(s string) ([sha256.Size]byte, error) {
	var fp [sha256.Size]byte
	parts := strings.Split(s, ":")
	if len(parts) != sha256.Size {
		return fp, fmt.Errorf("fingerprint %q isn't 32 bytes in hex separated by colons", s)
	}
	for i, p := range parts {
		b, err := hex.DecodeString(p)
		if err != nil || len(b) != 1 {
			return fp, fmt.Errorf("fingerprint %q isn't 32 bytes in hex separated by colons", s)
		}
		fp[i] = b[0]
	}
	return fp, nil
}

func formatFingerprint(fp [sha256.Size]byte) string {
	parts := make([]string, len(fp))
	for i, b := range fp {
		parts[i] = hex.EncodeToString([]byte{b})
	}
	return strings.Join(parts, ":")
}
