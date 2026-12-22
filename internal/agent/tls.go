package agent

import (
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
)

// ParseFingerprint lee la huella sha256 de un certificado en hexadecimal,
// con o sin ":" (como la muestra openssl x509 -fingerprint -sha256).
func ParseFingerprint(s string) ([]byte, error) {
	b, err := hex.DecodeString(strings.ReplaceAll(s, ":", ""))
	if err != nil || len(b) != sha256.Size {
		return nil, errors.New("has to be the sha256 of the certificate: 64 hexadecimal digits, with or without colons")
	}
	return b, nil
}

// errFingerprint sale si el agent muestra otro certificado.
var errFingerprint = errors.New("the agent's certificate is not the one in cert_sha256")

// pinned es un transporte que acepta un solo certificado, el de la huella.
func pinned(fingerprint string) http.RoundTripper {
	want, err := ParseFingerprint(fingerprint)
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.TLSClientConfig = &tls.Config{
		MinVersion: tls.VersionTLS13,
		// Apaga la validación contra las CA, que un certificado autofirmado
		// no pasa; la reemplaza VerifyConnection. El handshake sigue
		// probando que el agent tiene la clave privada del certificado.
		InsecureSkipVerify: true,
		VerifyConnection: func(cs tls.ConnectionState) error {
			if err != nil {
				return err
			}
			if len(cs.PeerCertificates) == 0 {
				return errFingerprint
			}
			got := sha256.Sum256(cs.PeerCertificates[0].Raw)
			if subtle.ConstantTimeCompare(got[:], want) != 1 {
				return errFingerprint
			}
			return nil
		},
	}
	return t
}
