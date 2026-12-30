package verify

import (
	"context"
	"crypto/x509"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/digitorus/pdf"
	pdfsign "github.com/digitorus/pdfsign/verify"
	"golang.org/x/crypto/ocsp"
)

const (
	maxRevocationList = 20 << 20
	requestTimeLimit  = 20 * time.Second // of all requests for one signature
	// An answer that does not say when the next one comes is good for a day.
	defaultValidity = 24 * time.Hour
)

// askAuthorities checks the signature again, now with requests to the addresses in its certificates.
func (s *source) askAuthorities(v pdf.Value, end int, options pdfsign.VerifyOptions, client *http.Client) (*pdfsign.Signer, error) {
	ctx, cancel := context.WithTimeout(s.ctx, requestTimeLimit)
	defer cancel()
	options.EnableExternalRevocationCheck = true
	options.HTTPClient, options.Context, options.MaxCRLResponseBytes = client, ctx, maxRevocationList
	return pdfsign.VerifySignature(v, io.NewSectionReader(s, 0, int64(end)), int64(end), &options)
}

// chainOf returns the certificates from the one of the signer to a root. The library has built the same
// chain, but does not return it.
func chainOf(signer *pdfsign.Signer, roots *x509.CertPool, at time.Time) []*x509.Certificate {
	issuers := x509.NewCertPool()
	for _, c := range signer.Certificates[1:] {
		issuers.AddCert(c.Certificate)
	}
	chains, err := signer.Certificates[0].Certificate.Verify(x509.VerifyOptions{
		Roots: roots, Intermediates: issuers, CurrentTime: at, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny},
	})
	if err != nil {
		return nil
	}
	return chains[0]
}

// revocation is the worst answer for a certificate of the chain. A root answers to nobody.
func revocation(signer *pdfsign.Signer, chain []*x509.Certificate, at time.Time) Check {
	if len(chain) == 0 {
		return CheckUnknown
	}
	result := CheckPassed
	for i, cert := range chain[:len(chain)-1] {
		known := slices.IndexFunc(signer.Certificates, func(c pdfsign.Certificate) bool { return cert.Equal(c.Certificate) })
		if known < 0 {
			result = CheckUnknown
			continue
		}
		switch answer(signer.Certificates[known], chain[i+1], at) {
		case CheckFailed:
			return CheckFailed
		case CheckUnknown:
			result = CheckUnknown
		}
	}
	return result
}

// answer is what is known about one certificate. The library believes some answers that the signer has
// put into the signature: a list of revoked certificates without a check of who made it, and an old
// answer of an authority. Both would help the owner of a revoked certificate, so they count as nothing.
func answer(c pdfsign.Certificate, issuer *x509.Certificate, at time.Time) Check {
	if c.RevocationTime != nil && !c.RevocationTime.IsZero() && c.RevokedBeforeSigning {
		return CheckFailed
	}
	if c.CRLExternal || c.OCSPResponse != nil && c.OCSPResponse.Status == ocsp.Good && isAnswerOf(issuer, c.OCSPResponse) && isCurrent(c.OCSPResponse, at) {
		return CheckPassed
	}
	return CheckUnknown
}

// isAnswerOf tells whether the issuer has signed the answer, or somebody whom it allowed to (RFC 6960, 4.2.2.2).
func isAnswerOf(issuer *x509.Certificate, response *ocsp.Response) bool {
	responder := response.Certificate
	if responder == nil || responder.Equal(issuer) {
		return response.CheckSignatureFrom(issuer) == nil
	}
	return slices.Contains(responder.ExtKeyUsage, x509.ExtKeyUsageOCSPSigning) && responder.CheckSignatureFrom(issuer) == nil &&
		response.CheckSignatureFrom(responder) == nil
}

func isCurrent(response *ocsp.Response, at time.Time) bool {
	until := response.NextUpdate
	if until.IsZero() {
		until = response.ThisUpdate.Add(defaultValidity)
	}
	return !at.After(until)
}
