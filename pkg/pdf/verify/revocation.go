package verify

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"slices"
	"time"

	pdfsign "github.com/digitorus/pdfsign/verify"
	"golang.org/x/crypto/ocsp"

	"github.com/shurco/firmisto/pkg/netguard"
)

const (
	maxRevocationList   = 20 << 20
	maxRevocationAnswer = 1 << 20
	requestTimeLimit    = 20 * time.Second // of all requests for one signature
	// An answer that does not say when the next one comes is good for a day.
	defaultValidity = 24 * time.Hour
)

// chainOf returns the certificates from the one of the signer to a root, or nothing. The library builds
// a chain too, but asks that its root may be used for web servers, and many roots for documents may not.
// Whether the signer may sign documents is not decided here.
func chainOf(signer *pdfsign.Signer, o Options, confirmed *time.Time) []*x509.Certificate {
	issuers := x509.NewCertPool()
	for _, c := range signer.Certificates[1:] {
		issuers.AddCert(c.Certificate)
	}
	at := o.Now
	if confirmed != nil {
		at = *confirmed
	}
	chains, err := signer.Certificates[0].Certificate.Verify(x509.VerifyOptions{
		Roots: o.Roots, Intermediates: issuers, CurrentTime: at, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny},
	})
	if err != nil {
		return nil
	}
	return chains[0]
}

// expiredSince tells why there is no chain now, if a certificate of the chain has expired since the time that
// the signer claims: the end of the first one of them. It is nil if there was no chain then either.
func expiredSince(signer *pdfsign.Signer, o Options, claimed *time.Time) *time.Time {
	var end *time.Time
	if claimed == nil {
		return nil
	}
	for _, cert := range chainOf(signer, o, claimed) {
		if cert.NotAfter.Before(o.Now) && (end == nil || cert.NotAfter.Before(*end)) {
			end = &cert.NotAfter
		}
	}
	return end
}

// revocation is the worst answer for a certificate of the chain. A root answers to nobody. confirmed is
// the time of the signature, if a time service tells it.
func (s *source) revocation(signer *pdfsign.Signer, chain []*x509.Certificate, o Options, confirmed *time.Time) Check {
	ctx, cancel := context.WithTimeout(s.ctx, requestTimeLimit)
	defer cancel()
	result := CheckPassed
	for i, cert := range chain[:len(chain)-1] {
		// The authority is asked first, whatever the signature brings: that comes from the signer.
		answer := CheckUnknown
		if o.HTTP != nil {
			answer = ask(ctx, o.HTTP, cert, chain[i+1], o.Now, confirmed)
		}
		if answer == CheckUnknown {
			answer = brought(signer, cert, chain[i+1], o.Now, confirmed)
		}
		if answer == CheckFailed {
			return CheckFailed
		}
		if answer == CheckUnknown {
			result = CheckUnknown
		}
	}
	return result
}

// brought is the answer that the signer has put into the signature. The library believes a list of
// revoked certificates without a check of who made it, and an old answer of an authority. Both would
// help the owner of a revoked certificate, so they count only against him.
func brought(signer *pdfsign.Signer, cert, issuer *x509.Certificate, now time.Time, confirmed *time.Time) Check {
	known := slices.IndexFunc(signer.Certificates, func(c pdfsign.Certificate) bool { return cert.Equal(c.Certificate) })
	if known < 0 {
		return CheckUnknown
	}
	c := signer.Certificates[known]
	if c.RevocationTime != nil && !c.RevocationTime.IsZero() && c.RevokedBeforeSigning {
		return CheckFailed
	}
	at := now
	if confirmed != nil {
		at = *confirmed
	}
	if c.OCSPResponse != nil && c.OCSPResponse.Status == ocsp.Good && isAnswerOf(issuer, c.OCSPResponse) && isCurrent(c.OCSPResponse.ThisUpdate, c.OCSPResponse.NextUpdate, at) {
		return CheckPassed
	}
	return CheckUnknown
}

// ask requests the state of a certificate from its authority, first about this one, then the list of all.
func ask(ctx context.Context, client *http.Client, cert, issuer *x509.Certificate, now time.Time, confirmed *time.Time) Check {
	for _, address := range cert.OCSPServer {
		response, err := askService(ctx, client, address, cert, issuer)
		if err != nil || !isAnswerOf(issuer, response) {
			continue
		}
		if response.Status == ocsp.Revoked {
			return revokedAt(response.RevokedAt, confirmed)
		}
		if response.Status == ocsp.Good && isCurrent(response.ThisUpdate, response.NextUpdate, now) {
			return CheckPassed
		}
	}
	for _, address := range cert.CRLDistributionPoints {
		list, err := askList(ctx, client, address)
		if err != nil || list.CheckSignatureFrom(issuer) != nil {
			continue
		}
		for _, entry := range list.RevokedCertificateEntries {
			if entry.SerialNumber.Cmp(cert.SerialNumber) == 0 {
				return revokedAt(entry.RevocationTime, confirmed)
			}
		}
		if isCurrent(list.ThisUpdate, list.NextUpdate, now) {
			return CheckPassed
		}
	}
	return CheckUnknown
}

// revokedAt judges a revoked certificate: without a confirmed time nobody knows what was first.
func revokedAt(revoked time.Time, confirmed *time.Time) Check {
	if confirmed != nil && revoked.After(*confirmed) {
		return CheckPassed
	}
	return CheckFailed
}

func askService(ctx context.Context, client *http.Client, address string, cert, issuer *x509.Certificate) (*ocsp.Response, error) {
	question, err := ocsp.CreateRequest(cert, issuer, nil)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, bytes.NewReader(question))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/ocsp-request")
	body, err := netguard.Fetch(client, request, maxRevocationAnswer)
	if err != nil {
		return nil, err
	}
	return ocsp.ParseResponseForCert(body, cert, nil)
}

func askList(ctx context.Context, client *http.Client, address string) (*x509.RevocationList, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	body, err := netguard.Fetch(client, request, maxRevocationList)
	if err != nil {
		return nil, err
	}
	if block, _ := pem.Decode(body); block != nil { // against the standard, but it happens
		body = block.Bytes
	}
	return x509.ParseRevocationList(body)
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

func isCurrent(from, until, at time.Time) bool {
	if until.IsZero() {
		until = from.Add(defaultValidity)
	}
	return !at.After(until)
}
