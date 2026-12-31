package verify

// A signature that the library did not verify is changed, unless it is one that nothing here can check.

import (
	"bytes"
	"crypto"
	"crypto/rsa"
	_ "crypto/sha1" // the oldest signatures use it
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"slices"

	"github.com/digitorus/pdf"
	"github.com/digitorus/pkcs7"
)

const (
	// rsaFilter is the signature without CMS: /Contents is the RSA signature, /Cert the certificate.
	rsaFilter  = "adbe.x509.rsa_sha1"
	sha1Filter = "adbe.pkcs7.sha1"
	maxRSABits = 16384
)

// The algorithms of the keys, and the curves of an elliptic one, that crypto/x509 has. pkcs7 adds the
// curves of RFC 5639.
var (
	ellipticKey   = asn1.ObjectIdentifier{1, 2, 840, 10045, 2, 1}
	keyAlgorithms = []asn1.ObjectIdentifier{
		{1, 2, 840, 113549, 1, 1, 1},                                                                            // RSA
		{1, 3, 101, 112},                                                                                        // Ed25519
		{2, 16, 840, 1, 101, 3, 4, 3, 17}, {2, 16, 840, 1, 101, 3, 4, 3, 18}, {2, 16, 840, 1, 101, 3, 4, 3, 19}, // ML-DSA
	}
	curves = []asn1.ObjectIdentifier{
		{1, 3, 132, 0, 33}, {1, 2, 840, 10045, 3, 1, 7}, {1, 3, 132, 0, 34}, {1, 3, 132, 0, 35}, // P-224, 256, 384, 521
	}
)

// checkedFilters are the SubFilters of the signatures that the library checks.
var checkedFilters = []string{"adbe.pkcs7.detached", "ETSI.CAdES.detached", timestampFilter}

// claimed describes a signature that the library did not verify, with what the file says about it.
func (s *source) claimed(v pdf.Value) Signature {
	result := unconfirmed()
	m, ok := readSigner(v)
	if !ok {
		return result
	}
	result.describe(m.cert, v.Key("Name").Text())
	result.SignedAt = claimedTime(v, m)
	if s.cannotCheck(v, m) {
		result.Integrity = CheckUnknown
	}
	return result
}

func readSigner(v pdf.Value) (*cmsMessage, bool) {
	contents := []byte(v.Key("Contents").RawString())
	if v.Key("SubFilter").Name() != rsaFilter {
		return readMessage(contents)
	}
	written := v.Key("Cert")
	if written.Kind() == pdf.Array {
		written = written.Index(0)
	}
	der := []byte(written.RawString())
	cert, ok := readCertificate(der)
	m := &cmsMessage{cert: cert}
	if _, err := asn1.Unmarshal(contents, &m.info.Signature); err != nil {
		return nil, false
	}
	return m, ok
}

func hasRange(v pdf.Value) bool { return slices.Contains(v.Keys(), "ByteRange") }

// cannotCheck tells whether nothing here can check the signature. It is not so if the signature shows
// all the same that the file was changed.
func (s *source) cannotCheck(v pdf.Value, m *cmsMessage) bool {
	subFilter := v.Key("SubFilter").Name()
	hash, supported := pkcs7.Algorithms(m.info.DigestAlgorithm, m.info.SignatureAlgorithm)
	// known: the kind of the signature is one that is checked here.
	known := supported && knownKeys(m) && slices.Contains(checkedFilters, subFilter)
	if subFilter == rsaFilter { // the signature alone, its hash is inside of it
		known = knownKey(m.cert)
	}
	// Without the range nobody can tell what was signed. A signature of a known kind has lost it: a change.
	if !hasRange(v) {
		return !known
	}
	end, err := covered(s.data, v)
	if err != nil {
		return false
	}
	parts := v.Key("ByteRange")
	signed := [][]byte{s.data[:parts.Index(1).Int64()], s.data[parts.Index(2).Int64():end]} // no copy of the file
	if subFilter == rsaFilter {
		return rsaMayMatch(m, signed)
	}
	if known && !m.info.byKeyID() {
		return false
	}
	return digestMayMatch(m, subFilter, hash, signed)
}

// knownKeys tells whether all certificates have keys of a kind that can be used here. The library reads
// none of a signature if it cannot read one of them.
func knownKeys(m *cmsMessage) bool {
	for _, der := range m.certificates {
		if c, ok := readCertificate(der); ok && !knownKey(c) {
			return false
		}
	}
	return true
}

// knownKey looks only at the names of the algorithm and the curve: damaged bytes of a key are a change,
// not a kind that nobody can check.
func knownKey(c *certificate) bool {
	var key struct {
		Algorithm pkix.AlgorithmIdentifier
		Bits      asn1.BitString
	}
	if _, err := asn1.Unmarshal(c.TBS.PublicKey.FullBytes, &key); err != nil {
		return true
	}
	if !key.Algorithm.Algorithm.Equal(ellipticKey) {
		return slices.ContainsFunc(keyAlgorithms, key.Algorithm.Algorithm.Equal)
	}
	var curve asn1.ObjectIdentifier
	_, err := asn1.Unmarshal(key.Algorithm.Parameters.FullBytes, &curve)
	return err != nil || slices.ContainsFunc(curves, curve.Equal) || pkcs7.BrainpoolCurve(curve) != nil
}

// digestMayMatch compares with the signed bytes what can be compared: the hash inside of adbe.pkcs7.sha1
// and of a time stamp, and the one in the signed attributes. It is true if nothing speaks against them.
func digestMayMatch(m *cmsMessage, subFilter string, hash crypto.Hash, signed [][]byte) bool {
	switch subFilter {
	case sha1Filter: // the signature has the hash of the bytes inside, and signs that
		if !bytes.Equal(m.content, sum(crypto.SHA1, signed...)) {
			return false
		}
		signed = [][]byte{m.content}
	case timestampFilter: // the same with the hash in the answer of the time service
		var stamp struct {
			Version int
			Policy  asn1.ObjectIdentifier
			Imprint struct {
				Algorithm pkix.AlgorithmIdentifier
				Hash      []byte
			}
		}
		if _, err := asn1.Unmarshal(m.content, &stamp); err != nil {
			return false
		}
		imprint, _ := pkcs7.Algorithms(stamp.Imprint.Algorithm, pkix.AlgorithmIdentifier{})
		if imprint != 0 && !bytes.Equal(stamp.Imprint.Hash, sum(imprint, signed...)) {
			return false
		}
		signed = [][]byte{m.content}
	}
	if hash == 0 || len(m.info.Attributes.Bytes) == 0 {
		return true
	}
	var digest []byte
	return m.attribute(pkcs7.OIDAttributeMessageDigest, &digest) && bytes.Equal(digest, sum(hash, signed...))
}

func sum(hash crypto.Hash, parts ...[]byte) []byte {
	digest := hash.New()
	for _, part := range parts {
		digest.Write(part)
	}
	return digest.Sum(nil)
}

// rsaMayMatch checks the signature of adbe.x509.rsa_sha1, whose hash is inside of it. It is true if the
// key cannot be used here.
func rsaMayMatch(m *cmsMessage, signed [][]byte) bool {
	parsed, _ := x509.ParsePKIXPublicKey(m.cert.TBS.PublicKey.FullBytes)
	key, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return !knownKey(m.cert)
	}
	if key.N.BitLen() > maxRSABits {
		return true
	}
	return slices.ContainsFunc([]crypto.Hash{crypto.SHA1, crypto.SHA256, crypto.SHA384, crypto.SHA512}, func(hash crypto.Hash) bool {
		return rsa.VerifyPKCS1v15(key, hash, sum(hash, signed...), m.info.Signature) == nil
	})
}
