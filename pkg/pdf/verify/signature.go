package verify

import (
	"bytes"
	"crypto"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/hex"
	"io"
	"slices"

	"github.com/digitorus/pdf"
	pdfsign "github.com/digitorus/pdfsign/verify"
	"github.com/digitorus/pkcs7"

	"github.com/shurco/gosign/pkg/pdf/sign"
)

// timestampFilter marks a signature that is the time stamp of a document.
const timestampFilter = "ETSI.RFC3161"

const levelTimestamp = "timestamp"

// signature checks everything but the coverage.
func (s *source) signature(v pdf.Value, o Options) Signature {
	result := Signature{Integrity: CheckFailed, Trust: CheckUnknown, Revocation: CheckUnknown}
	end, err := covered(s.data, v)
	if err != nil {
		return result
	}
	options := pdfsign.VerifyOptions{TrustedRoots: o.Roots, AtTime: o.Now, ValidateTimestampCertificates: true}
	// Only the bytes that it covers: whether the later ones were allowed is the question of unchanged.
	revision := io.NewSectionReader(s, 0, int64(end))
	signer, err := pdfsign.VerifySignature(v, revision, int64(end), &options)
	if err != nil || !signer.ValidSignature || len(signer.Certificates) == 0 {
		return result
	}
	contents := []byte(v.Key("Contents").RawString())
	cert := signer.Certificates[0].Certificate
	message, err := pkcs7.Parse(contents)
	if err != nil || !names(message, cert) {
		return result
	}

	result.Integrity = CheckPassed
	result.Signer, result.Issuer = displayName(cert.Subject), displayName(cert.Issuer)
	fingerprint := sha256.Sum256(cert.Raw)
	result.Fingerprint = hex.EncodeToString(fingerprint[:])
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
	if !signer.TrustedIssuer || !mayDoThis || isWeak(message, signer, result.Level == levelTimestamp) {
		return result
	}
	result.Trust = CheckPassed

	at := o.Now
	if result.TimestampAt != nil {
		at = *result.TimestampAt
	}
	chain := chainOf(signer, o.Roots, at)
	if o.HTTP != nil && len(chain) > 1 {
		// Only now: the certificate tells the addresses, and anybody can write a certificate.
		if asked, err := s.askAuthorities(v, end, options, o.HTTP); err == nil {
			signer = asked
		}
	}
	result.Revocation = revocation(signer, chain, at)
	return result
}

func displayName(name pkix.Name) string {
	if name.CommonName != "" || len(name.Organization) == 0 {
		return name.CommonName
	}
	return name.Organization[0]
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
