package verify

import (
	"bytes"
	"crypto"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"slices"

	"github.com/digitorus/pdf"
	pdfsign "github.com/digitorus/pdfsign/verify"
	"github.com/digitorus/pkcs7"

	"github.com/shurco/firmisto/pkg/pdf/sign"
)

// timestampFilter marks a signature that is the time stamp of a document.
const timestampFilter = "ETSI.RFC3161"

const levelTimestamp = "timestamp"

// timeStampToken is the attribute with a time stamp of a signature (RFC 3161, appendix A).
var timeStampToken = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 16, 2, 14}

// unconfirmed is a signature of which nothing is confirmed.
func unconfirmed() Signature {
	return Signature{Integrity: CheckFailed, Trust: CheckUnknown, Revocation: CheckUnknown}
}

// signature checks everything but the coverage.
func (s *source) signature(v pdf.Value, o Options) Signature {
	// Before the parser of the library and ours: both copy a value at every level of its nesting.
	if len(v.Key("Contents").RawString()) > maxCMS {
		return unconfirmed()
	}
	if result, ok := s.verified(v, o); ok {
		return result
	}
	return s.claimed(v)
}

// verified checks a signature with the library. It is false if the library cannot confirm that the
// signature belongs to the bytes that it covers.
func (s *source) verified(v pdf.Value, o Options) (Signature, bool) {
	result := unconfirmed()
	end, err := covered(s.data, v)
	if err != nil {
		return result, false
	}
	contents := []byte(v.Key("Contents").RawString())
	message, err := pkcs7.Parse(contents) // the library reads it with the same parser
	if err != nil {
		return result, false
	}
	// Before the library builds the chains.
	if s.certificates += countCertificates(message); s.certificates > maxDocumentCertificates {
		s.refused = true // there is no report, so nothing is left to check
		return result, true
	}
	// Without requests: the library makes them for untrusted certificates too, and none if the signature
	// brings an answer of its own. Only the bytes that it covers: whether the later ones were allowed is
	// the question of unchanged.
	options := pdfsign.VerifyOptions{TrustedRoots: o.Roots, AtTime: o.Now, ValidateTimestampCertificates: true}
	signer, err := pdfsign.VerifySignature(v, s.meter(end), int64(end), &options)
	if err != nil || !signer.ValidSignature || len(signer.Certificates) == 0 {
		return result, false
	}
	cert := signer.Certificates[0].Certificate
	if !names(message, cert) {
		return result, false
	}

	result.Integrity = CheckPassed
	if read, ok := readCertificate(cert.Raw); ok {
		result.describe(read, signer.Name) // of the dictionary as it was signed
	}
	result.SignedAt = signer.SignatureTime
	if signer.TimestampTrusted {
		result.TimestampAt = &signer.TimeStamp.Time
	}
	result.IssuedHere = o.Own != nil && o.Own(result.Fingerprint)

	mayDoThis := sign.MaySign(cert)
	switch subFilter := v.Key("SubFilter").Name(); {
	case subFilter == timestampFilter:
		result.Level = levelTimestamp
		mayDoThis = signer.TimestampTrusted
	case subFilter == "ETSI.CAdES.detached" && signer.TimeStamp != nil:
		result.Level = "B-T"
	case subFilter == "ETSI.CAdES.detached":
		result.Level = "B-B"
	}
	result.Trust = CheckFailed
	chain := chainOf(signer, o, result.TimestampAt)
	if !mayDoThis || isWeak(message, signer, result.Level == levelTimestamp) {
		return result, true
	}
	if len(chain) == 0 {
		if o.NoList {
			result.Trust = CheckUnknown
		}
		if result.TimestampAt == nil {
			claimed := result.SignedAt
			if m, ok := readMessage(contents); ok && claimed == nil {
				claimed = m.signingTime()
			}
			result.ExpiredAt = expiredSince(signer, o, claimed)
		}
		return result, true
	}
	result.Trust = CheckPassed
	// Only now: the certificate tells the addresses, and anybody can write a certificate.
	result.Revocation = s.revocation(signer, chain, o, result.TimestampAt)
	return result, true
}

// countCertificates counts those of a signature and of its time stamps.
func countCertificates(message *pkcs7.PKCS7) int {
	count := len(message.Certificates)
	for _, signer := range message.Signers {
		for _, attribute := range signer.UnauthenticatedAttributes {
			if !attribute.Type.Equal(timeStampToken) {
				continue
			}
			if stamp, err := pkcs7.Parse(attribute.Value.Bytes); err == nil {
				count += len(stamp.Certificates)
			}
		}
	}
	return count
}

// The attributes of a signature that name its certificate (RFC 5035).
var (
	signingCertificate   = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 16, 2, 12}
	signingCertificateV2 = asn1.ObjectIdentifier{1, 2, 840, 113549, 1, 9, 16, 2, 47}
)

type certificateID struct {
	Algorithm pkix.AlgorithmIdentifier `asn1:"optional"` // SHA-256 without it, SHA-1 in the old attribute
	Hash      []byte
	Issuer    asn1.RawValue `asn1:"optional"`
}

type certificateIDs struct {
	Certificates []certificateID
	Policies     asn1.RawValue `asn1:"optional"`
}

// names tells whether the signed part of a signature names this certificate. The certificate itself is
// not signed: without this check somebody could change the name in a self-signed one. PAdES asks for the
// attribute, older signatures can be without it.
func names(message *pkcs7.PKCS7, cert *x509.Certificate) bool {
	for _, attribute := range message.Signers[0].AuthenticatedAttributes {
		var hash crypto.Hash
		switch {
		case attribute.Type.Equal(signingCertificate):
			hash = crypto.SHA1
		case attribute.Type.Equal(signingCertificateV2):
			hash = crypto.SHA256
		default:
			continue
		}
		var ids certificateIDs
		if _, err := asn1.Unmarshal(attribute.Value.Bytes, &ids); err != nil || len(ids.Certificates) == 0 {
			return false
		}
		named := ids.Certificates[0]
		if len(named.Algorithm.Algorithm) > 0 {
			hash = strongHash(named.Algorithm.Algorithm)
		}
		if hash == 0 {
			return false
		}
		digest := hash.New()
		digest.Write(cert.Raw)
		if !bytes.Equal(digest.Sum(nil), named.Hash) {
			return false
		}
	}
	return true
}

// strongHash returns 0 for a hash that is broken or unknown.
func strongHash(id asn1.ObjectIdentifier) crypto.Hash {
	switch {
	case id.Equal(pkcs7.OIDDigestAlgorithmSHA256):
		return crypto.SHA256
	case id.Equal(pkcs7.OIDDigestAlgorithmSHA384):
		return crypto.SHA384
	case id.Equal(pkcs7.OIDDigestAlgorithmSHA512):
		return crypto.SHA512
	default:
		return 0
	}
}

// isWeak tells whether the hash is one for which two files with the same value can be made, as for
// SHA-1. Such a signature fits more than one document, so its signer says nothing about this one.
func isWeak(message *pkcs7.PKCS7, signer *pdfsign.Signer, isTimestamp bool) bool {
	if isTimestamp && !slices.Contains([]crypto.Hash{crypto.SHA256, crypto.SHA384, crypto.SHA512}, signer.TimeStamp.HashAlgorithm) {
		return true
	}
	return strongHash(message.Signers[0].DigestAlgorithm.Algorithm) == 0
}
