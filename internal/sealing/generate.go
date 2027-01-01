package sealing

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"fmt"
	"math/big"
	"time"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/pdf/sign"
)

const (
	generatedBits  = 3072
	generatedYears = 10
	maxNamePart    = 64 // characters of a common name and of an organization in X.520
	clockSkew      = time.Hour
)

// generate makes a key and a self-signed certificate with the name of the organization. It takes up
// to a second.
func (k *Keys) generate(ctx context.Context, orgID string) (queries.SigningKey, error) {
	org, err := queries.NewOrganizationQueries(k.pool).GetSender(ctx, orgID)
	if err != nil {
		return queries.SigningKey{}, fmt.Errorf("sealing: read the organization: %w", err)
	}
	private, err := k.newPrivate()
	if err != nil {
		return queries.SigningKey{}, fmt.Errorf("sealing: make a key: %w", err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return queries.SigningKey{}, fmt.Errorf("sealing: make a serial number: %w", err)
	}

	name := firstCharacters(org.Name, maxNamePart)
	now := k.now()
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: name, Organization: []string{name}},
		NotBefore:             now.Add(-clockSkew), // the clock of whoever verifies may be behind
		NotAfter:              now.AddDate(generatedYears, 0, 0),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageContentCommitment,
		UnknownExtKeyUsage:    []asn1.ObjectIdentifier{sign.DocumentSigning},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, private.Public(), private)
	if err != nil {
		return queries.SigningKey{}, fmt.Errorf("sealing: make a certificate: %w", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return queries.SigningKey{}, fmt.Errorf("sealing: read the new certificate: %w", err)
	}
	return newKey(kindGenerated, name, keyFile{signer: private, cert: cert})
}

func newPrivate() (*rsa.PrivateKey, error) { return rsa.GenerateKey(rand.Reader, generatedBits) }

func firstCharacters(text string, n int) string {
	characters := []rune(text)
	return string(characters[:min(n, len(characters))])
}
