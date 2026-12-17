package client

import (
	"crypto/x509"
	"errors"
	"fmt"
	"os"
)

// LoadCAPool returns the system certificate pool extended with the PEM
// certificates of path (TAUTULLI_CA_FILE). It fails if the file cannot be read
// or holds no certificate, so a bad CA file never degrades to insecure TLS.
func LoadCAPool(path string) (*x509.CertPool, error) {
	pem, err := os.ReadFile(path) // #nosec G304 -- path is operator configuration
	if err != nil {
		return nil, fmt.Errorf("read CA file: %w", err)
	}

	pool, err := x509.SystemCertPool()
	if err != nil || pool == nil {
		pool = x509.NewCertPool()
	}
	if !pool.AppendCertsFromPEM(pem) {
		return nil, errors.New("CA file " + path + " contains no PEM certificate")
	}
	return pool, nil
}
