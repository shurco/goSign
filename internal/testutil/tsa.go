package testutil

import (
	"crypto"
	"crypto/elliptic"
	"crypto/x509"
	"encoding/asn1"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/digitorus/timestamp"
)

// NewTSA starts a time service on 127.0.0.1 and returns its address. edit, if there is one, sees every
// request and changes the answer before it is signed.
func NewTSA(t testing.TB, edit func(*http.Request, *timestamp.Timestamp)) string {
	t.Helper()

	return NewTSAWith(t, NewCert("Time service", ECKey(elliptic.P256()), nil, ForTimestamps), edit)
}

// ForTimestamps makes a certificate one of a time service, see NewCert.
func ForTimestamps(c *x509.Certificate) {
	c.UnknownExtKeyUsage, c.ExtKeyUsage = nil, []x509.ExtKeyUsage{x509.ExtKeyUsageTimeStamping}
}

// NewTSAWith is NewTSA with this certificate.
func NewTSAWith(t testing.TB, cert *Cert, edit func(*http.Request, *timestamp.Timestamp)) string {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("time service: %v", err)
			return
		}
		request, err := timestamp.ParseRequest(body)
		if err != nil {
			t.Errorf("time service: %v", err)
			return
		}
		answer := timestamp.Timestamp{
			HashAlgorithm: request.HashAlgorithm, HashedMessage: request.HashedMessage, Nonce: request.Nonce,
			Time: time.Now(), Policy: asn1.ObjectIdentifier{1, 2, 3, 4, 1}, AddTSACertificate: request.Certificates,
		}
		if edit != nil {
			edit(r, &answer)
		}
		token, err := answer.CreateResponseWithOpts(cert.Certificate, cert.Key, crypto.SHA256)
		if err != nil {
			t.Errorf("time service: %v", err)
			return
		}
		w.Header().Set("Content-Type", "application/timestamp-reply")
		_, _ = w.Write(token)
	}))
	t.Cleanup(server.Close)
	return server.URL
}
