package verify

// Who signed is read with encoding/asn1 alone: crypto/x509 reads no certificate of many national
// algorithms, and a signature that nothing here can check still has to say who made it.

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/hex"
	"math/big"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/digitorus/pdf"
	"github.com/digitorus/pkcs7"
)

const (
	maxCMS    = 4 << 20 // bytes of a signature that is read, by the library too
	maxText   = 256     // characters of a name
	maxSerial = 256     // bits of a serial number, RFC 5280 allows 160
)

// cmsMessage is what a signature says: its first signer, and the certificates that came with it.
type cmsMessage struct {
	info         signerInfo
	certificates [][]byte     // DER
	content      []byte       // what the signature has inside, nil if it is detached
	cert         *certificate // of the signer
}

// The structures of RFC 5652 and RFC 5280, as far as they are read here.
type contentInfo struct {
	Type    asn1.ObjectIdentifier
	Content asn1.RawValue `asn1:"explicit,optional,tag:0"`
}

type signedData struct {
	Version          int
	DigestAlgorithms asn1.RawValue
	Content          contentInfo
	Certificates     asn1.RawValue `asn1:"optional,tag:0"`
	CRLs             asn1.RawValue `asn1:"optional,tag:1"`
	SignerInfos      asn1.RawValue
}

type signerInfo struct {
	Version            int
	ID                 asn1.RawValue // issuer and serial number, or [0] the identifier of the key
	DigestAlgorithm    pkix.AlgorithmIdentifier
	Attributes         asn1.RawValue `asn1:"optional,tag:0"`
	SignatureAlgorithm pkix.AlgorithmIdentifier
	Signature          []byte
}

type certificate struct {
	Raw asn1.RawContent
	TBS struct {
		Version    int `asn1:"optional,explicit,default:0,tag:0"`
		Serial     *big.Int
		Signature  pkix.AlgorithmIdentifier
		Issuer     asn1.RawValue
		Validity   asn1.RawValue
		Subject    asn1.RawValue
		PublicKey  asn1.RawValue
		IssuerID   asn1.BitString   `asn1:"optional,tag:1"`
		SubjectID  asn1.BitString   `asn1:"optional,tag:2"`
		Extensions []pkix.Extension `asn1:"optional,explicit,tag:3"`
	}
}

var (
	subjectKeyID = asn1.ObjectIdentifier{2, 5, 29, 14}
	commonName   = asn1.ObjectIdentifier{2, 5, 4, 3}
	surname      = asn1.ObjectIdentifier{2, 5, 4, 4}
	countryName  = asn1.ObjectIdentifier{2, 5, 4, 6}
	organization = asn1.ObjectIdentifier{2, 5, 4, 10}
	givenName    = asn1.ObjectIdentifier{2, 5, 4, 42}
)

func readCertificate(der []byte) (*certificate, bool) {
	var c certificate
	_, err := asn1.Unmarshal(der, &c)
	return &c, err == nil
}

// readMessage reads a CMS signature, in DER or BER. It is false without a certificate of the first signer,
// and with more certificates than the library reads.
func readMessage(contents []byte) (*cmsMessage, bool) {
	der, err := pkcs7.BER2DER(contents)
	if err != nil {
		return nil, false
	}
	var outer contentInfo
	var data signedData
	var m cmsMessage
	if _, err := asn1.Unmarshal(der, &outer); err != nil || !outer.Type.Equal(pkcs7.OIDSignedData) {
		return nil, false
	}
	if _, err := asn1.Unmarshal(outer.Content.Bytes, &data); err != nil {
		return nil, false
	}
	if _, err := asn1.Unmarshal(data.SignerInfos.Bytes, &m.info); err != nil {
		return nil, false
	}
	m.content = octets(data.Content.Content.Bytes)
	for rest := data.Certificates.Bytes; len(rest) > 0; {
		if len(m.certificates) == pkcs7.MaxCertificates {
			return nil, false
		}
		var one asn1.RawValue
		if rest, err = asn1.Unmarshal(rest, &one); err != nil {
			break
		}
		m.certificates = append(m.certificates, one.FullBytes)
		if c, ok := readCertificate(one.FullBytes); ok && m.cert == nil && m.info.identifies(c) {
			m.cert = c
		}
	}
	return &m, m.cert != nil
}

// octets are the bytes of an OCTET STRING, which can be in pieces.
func octets(der []byte) []byte {
	var value asn1.RawValue
	if _, err := asn1.Unmarshal(der, &value); err != nil {
		return nil
	}
	if !value.IsCompound {
		return value.Bytes
	}
	var all []byte
	for rest := value.Bytes; len(rest) > 0; {
		var piece []byte
		var err error
		if rest, err = asn1.Unmarshal(rest, &piece); err != nil {
			return nil
		}
		all = append(all, piece...)
	}
	return all
}

// byKeyID tells whether the signer names his certificate by the key, which the library does not read.
func (i *signerInfo) byKeyID() bool { return i.ID.Class == asn1.ClassContextSpecific && i.ID.Tag == 0 }

func (i *signerInfo) identifies(c *certificate) bool {
	if i.byKeyID() {
		return slices.ContainsFunc(c.TBS.Extensions, func(e pkix.Extension) bool {
			return e.Id.Equal(subjectKeyID) && bytes.Equal(octets(e.Value), i.ID.Bytes)
		})
	}
	var id struct {
		Issuer asn1.RawValue
		Serial *big.Int
	}
	_, err := asn1.Unmarshal(i.ID.FullBytes, &id)
	return err == nil && bytes.Equal(id.Issuer.FullBytes, c.TBS.Issuer.FullBytes) && id.Serial.Cmp(c.TBS.Serial) == 0
}

// attribute reads a signed attribute into out.
func (m *cmsMessage) attribute(id asn1.ObjectIdentifier, out any) bool {
	for rest := m.info.Attributes.Bytes; len(rest) > 0; {
		var one struct {
			Type   asn1.ObjectIdentifier
			Values asn1.RawValue
		}
		var err error
		if rest, err = asn1.Unmarshal(rest, &one); err != nil {
			return false
		}
		if one.Type.Equal(id) {
			_, err = asn1.Unmarshal(one.Values.Bytes, out)
			return err == nil
		}
	}
	return false
}

// signingTime is the time that the signer claims in the signature, nil if he claims none.
func (m *cmsMessage) signingTime() *time.Time {
	var at time.Time
	if !m.attribute(pkcs7.OIDAttributeSigningTime, &at) {
		return nil
	}
	return &at
}

// describe says who the certificate is of. name is the /Name of the signature.
func (s *Signature) describe(c *certificate, name string) {
	subject, issuer := c.TBS.Subject.FullBytes, c.TBS.Issuer.FullBytes
	s.Signer = cmp.Or(nameOf(subject, commonName), nameOf(subject, organization))
	s.Issuer = cmp.Or(nameOf(issuer, commonName), nameOf(issuer, organization))
	family, given := nameOf(subject, surname), nameOf(subject, givenName)
	person, written := strings.TrimSpace(family+" "+given), clean(name)
	s.Name = cmp.Or(written, person)
	names := []string{nameOf(subject, commonName), person, strings.TrimSpace(given + " " + family)}
	s.NameInCertificate = written == "" || slices.ContainsFunc(names, func(n string) bool { return strings.EqualFold(written, n) })
	s.Organization, s.Country = nameOf(subject, organization), nameOf(subject, countryName)
	if c.TBS.Serial.BitLen() <= maxSerial {
		s.SerialNumber = strings.ToUpper(c.TBS.Serial.Text(16))
	}
	fingerprint := sha256.Sum256(c.Raw)
	s.Fingerprint = hex.EncodeToString(fingerprint[:])
}

type nameAttribute struct {
	Type  asn1.ObjectIdentifier
	Value asn1.RawValue
}

type nameSET []nameAttribute // encoding/asn1 reads a SET for a type with this end

// nameOf is the first value of a type in a distinguished name. It reads the strings itself: encoding/asn1
// gives up on the whole name for one character that does not belong to its string type.
func nameOf(name []byte, id asn1.ObjectIdentifier) string {
	var parts []nameSET
	if _, err := asn1.Unmarshal(name, &parts); err != nil {
		return ""
	}
	for _, part := range parts {
		for _, attribute := range part {
			if !attribute.Type.Equal(id) {
				continue
			}
			value := attribute.Value.Bytes
			if attribute.Value.Tag != asn1.TagBMPString {
				return clean(string(value))
			}
			units := make([]uint16, len(value)/2)
			for i := range units {
				units[i] = uint16(value[2*i])<<8 | uint16(value[2*i+1])
			}
			return clean(string(utf16.Decode(units)))
		}
	}
	return ""
}

// clean makes a text from a file fit for showing it: without control and formatting characters, which can
// turn the text around, and not longer than a name.
func clean(text string) string {
	runes := []rune(strings.Map(func(r rune) rune {
		if !unicode.IsGraphic(r) || r == unicode.ReplacementChar {
			return -1
		}
		return r
	}, strings.ToValidUTF8(text, "")))
	return strings.TrimSpace(string(runes[:min(len(runes), maxText)]))
}

// claimedTime is the /M of the signature, else the time in it.
func claimedTime(v pdf.Value, m *cmsMessage) *time.Time {
	if at, err := time.Parse("D:20060102150405Z07'00'", v.Key("M").Text()); err == nil {
		return &at
	}
	return m.signingTime()
}
