package verify

import (
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/digitorus/pdfsign"
	"github.com/digitorus/pdfsign/revocation"
	"golang.org/x/crypto/ocsp"

	"github.com/shurco/firmisto/internal/testutil"
)

func TestVerify_Trust(t *testing.T) {
	a, stranger := newAuthority(t), newAuthority(t)
	alice := a.issue("Alice", nil)
	selfSigned := testutil.NewCert("ООО Ромашка", testutil.ECKey(elliptic.P256()), nil, nil)
	// It names the key of the trusted authority as its issuer, but another key has signed it. The old
	// check compared only this name.
	foreign := stranger.issue("Mallory", func(c *x509.Certificate) { c.AuthorityKeyId = a.SubjectKeyId })
	forServers := a.issue("Server", func(c *x509.Certificate) {
		c.UnknownExtKeyUsage, c.ExtKeyUsage = nil, []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	})
	own := func(want *testutil.Cert) func(string) bool {
		sum := sha256.Sum256(want.Raw)
		return func(fingerprint string) bool { return fingerprint == hex.EncodeToString(sum[:]) }
	}

	for name, c := range map[string]struct {
		signer *testutil.Cert
		edit   func(*Options)
		want   Status
		here   bool
	}{
		"chain to a root":        {alice, nil, StatusValid, false},
		"own and trusted":        {alice, func(o *Options) { o.Own = own(alice) }, StatusValid, true},
		"self-signed":            {selfSigned, nil, StatusUntrusted, false},
		"self-signed, own":       {selfSigned, func(o *Options) { o.Own = own(selfSigned) }, StatusUntrusted, true},
		"foreign issuer":         {foreign, nil, StatusUntrusted, false},
		"empty list":             {alice, func(o *Options) { o.Roots = x509.NewCertPool() }, StatusUntrusted, false},
		"no list":                {alice, func(o *Options) { o.Roots = nil }, StatusUntrusted, false},
		"not for documents":      {forServers, nil, StatusUntrusted, false},
		"certificate is too old": {alice, func(o *Options) { o.Now = o.Now.AddDate(2, 0, 0) }, StatusUntrusted, false},
	} {
		o := a.options(t)
		if c.edit != nil {
			c.edit(&o)
		}
		report := mustCheck(t, seal(t, contract(), c.signer), o)
		if report.Status != c.want || len(report.Signatures) != 1 {
			t.Errorf("%s: %+v, want %s", name, report, c.want)
			continue
		}
		signature := report.Signatures[0]
		if signature.IssuedHere != c.here || signature.Signer != c.signer.Subject.CommonName || signature.Issuer != c.signer.Issuer.CommonName ||
			!own(c.signer)(signature.Fingerprint) || signature.SignedAt == nil || signature.TimestampAt != nil ||
			signature.Integrity != CheckPassed || signature.Coverage != CheckPassed {
			t.Errorf("%s: %+v", name, signature)
		}
	}
}

// Nobody signs the certificate of a self-signed signature except its owner, and the library accepts a changed one.
func TestVerify_ChangedCertificate(t *testing.T) {
	a := newAuthority(t)
	sealed := seal(t, contract(), testutil.NewCert("Romashka", testutil.ECKey(elliptic.P256()), nil, nil))
	changed := []byte(strings.ReplaceAll(string(sealed), hex.EncodeToString([]byte("Romashka")), hex.EncodeToString([]byte("Rosneftt"))))
	if string(changed) == string(sealed) {
		t.Fatal("the certificate has no name")
	}
	if report := mustCheck(t, changed, a.options(t)); report.Status != StatusModified {
		t.Errorf("%+v, want modified", report)
	}
}

func TestVerify_Revoked(t *testing.T) {
	a := newAuthority(t)
	clock := a.issue("Clock", testutil.ForTimestamps)
	withTime := func(b *pdfsign.SignBuilder) {
		b.Format(pdfsign.PAdES_B_T).Timestamp(testutil.NewTSAWith(t, clock, nil))
	}
	onlyList := func(c *x509.Certificate) { c.OCSPServer = nil }

	for name, c := range map[string]struct {
		issue      func(*x509.Certificate)
		sign       func(*pdfsign.SignBuilder)
		at         time.Duration
		want       Status
		conclusion string
	}{
		"before":                     {nil, nil, -time.Minute, StatusRevoked, "INDETERMINATE"},
		"only a list":                {onlyList, nil, -time.Minute, StatusRevoked, "INDETERMINATE"},
		"before the confirmed time":  {nil, withTime, -time.Minute, StatusRevoked, "TOTAL-FAILED"},
		"after the confirmed time":   {nil, withTime, time.Hour, StatusValid, "TOTAL-PASSED"},
		"later, but no time to know": {nil, nil, time.Hour, StatusRevoked, "INDETERMINATE"},
	} {
		alice := a.issue("Alice", c.issue)
		file := approve(t, contract(), alice, c.sign)
		a.revoke(alice, time.Now().Add(c.at))
		report := mustCheck(t, file, a.options(t))
		if report.Status != c.want || report.Signatures[0].Conclusion != c.conclusion || (report.Signatures[0].TimestampAt != nil) != (c.sign != nil) {
			t.Errorf("%s: %+v, want %s and %s", name, report, c.want, c.conclusion)
		}
	}
}

// The signer can put into the signature what he likes: here an answer and a list from an authority of his own.
func TestVerify_RevokedWithOwnAnswer(t *testing.T) {
	a, own := newAuthority(t), newAuthority(t)
	noList := func(c *x509.Certificate) { c.CRLDistributionPoints = nil }
	noService := func(c *x509.Certificate) { c.OCSPServer = nil }
	for name, issue := range map[string]func(*x509.Certificate){"both": nil, "only a service": noList, "only a list": noService} {
		alice := a.issue("Alice", issue)
		a.revoke(alice, time.Now().Add(-time.Hour))
		file := approve(t, contract(), alice, func(b *pdfsign.SignBuilder) {
			b.Format(pdfsign.DefaultFormat).CertificateChains([][]*x509.Certificate{{alice.Certificate, a.Certificate}})
			b.RevocationFunction(func(cert, _ *x509.Certificate, brought *revocation.InfoArchival) error {
				list, err := x509.CreateRevocationList(rand.Reader, &x509.RevocationList{
					Number: big.NewInt(1), ThisUpdate: time.Now(), NextUpdate: time.Now().Add(time.Hour),
					RevokedCertificateEntries: []x509.RevocationListEntry{{SerialNumber: big.NewInt(7), RevocationTime: time.Now()}},
				}, own.Certificate, own.Key)
				if err != nil {
					return err
				}
				answer, err := ocsp.CreateResponse(own.Certificate, own.Certificate, ocsp.Response{
					Status: ocsp.Good, SerialNumber: cert.SerialNumber, ThisUpdate: time.Now(), NextUpdate: time.Now().Add(time.Hour),
				}, own.Key)
				if err != nil {
					return err
				}
				return errors.Join(brought.AddCRL(list), brought.AddOCSP(answer))
			})
		})
		if report := mustCheck(t, file, a.options(t)); report.Status != StatusRevoked {
			t.Errorf("%s: %+v, want revoked", name, report)
		}
	}
}

// Many roots for documents say what they are for, and web servers are not in it.
func TestVerify_RootWithUsage(t *testing.T) {
	root := testutil.NewCert("Root for mail", testutil.ECKey(elliptic.P256()), nil, func(c *x509.Certificate) {
		c.IsCA, c.KeyUsage, c.UnknownExtKeyUsage = true, x509.KeyUsageCertSign, nil
		c.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageEmailProtection}
	})
	o := newAuthority(t).options(t)
	o.Roots.AddCert(root.Certificate)
	report := mustCheck(t, seal(t, contract(), testutil.NewCert("Alice", testutil.ECKey(elliptic.P256()), root, nil)), o)
	if report.Status != StatusUnconfirmed || report.Signatures[0].Trust != CheckPassed {
		t.Errorf("%+v, want trusted, and unconfirmed without an address", report)
	}
}

func TestVerify_NoRevocationData(t *testing.T) {
	a := newAuthority(t)
	noAddress := func(c *x509.Certificate) { c.OCSPServer, c.CRLDistributionPoints = nil, nil }
	withAddress := seal(t, contract(), a.issue("Alice", nil))

	offline := a.options(t)
	offline.HTTP = nil
	reports := map[string]*Report{
		"no address": mustCheck(t, seal(t, contract(), a.issue("Alice", noAddress)), a.options(t)),
		"no network": mustCheck(t, withAddress, offline),
	}
	a.silent = true
	reports["no answer"] = mustCheck(t, withAddress, a.options(t))
	for name, report := range reports {
		if report.Status != StatusUnconfirmed || report.Signatures[0].Revocation != CheckUnknown || report.Signatures[0].Conclusion != "INDETERMINATE" {
			t.Errorf("%s: %+v, want unconfirmed", name, report)
		}
	}
}

func TestVerify_NoFetchUntrusted(t *testing.T) {
	a, stranger := newAuthority(t), newAuthority(t)
	report := mustCheck(t, seal(t, contract(), stranger.issue("Mallory", nil)), a.options(t))
	if report.Status != StatusUntrusted || stranger.requests.Load() != 0 {
		t.Errorf("%s with %d requests to the addresses in the certificate, want untrusted and none", report.Status, stranger.requests.Load())
	}
	if mustCheck(t, seal(t, contract(), a.issue("Alice", nil)), a.options(t)); a.requests.Load() == 0 {
		t.Error("no request to the trusted authority, so the test shows nothing")
	}
}

func TestVerify_NoOrganization(t *testing.T) {
	a := newAuthority(t)
	for want, subject := range map[string]pkix.Name{
		"":      {},
		"Alice": {CommonName: "Alice"},
		"ACME":  {Organization: []string{"ACME"}},
	} {
		report := mustCheck(t, seal(t, contract(), a.issue("", func(c *x509.Certificate) { c.Subject = subject })), a.options(t))
		if report.Status != StatusValid || report.Signatures[0].Signer != want {
			t.Errorf("%+v, want valid and the signer %q", report, want)
		}
	}
}

// A server that has no list of authorities and gets none has not looked the issuer up.
func TestVerify_NoList(t *testing.T) {
	a := newAuthority(t)
	file := seal(t, contract(), a.issue("Alice", nil))

	o := a.options(t)
	o.Roots, o.NoList = nil, true
	report := mustCheck(t, file, o)

	if got := report.Signatures[0]; got.Trust != CheckUnknown || report.Status != StatusUntrusted {
		t.Errorf("trust = %s, status = %s, want unknown and untrusted", got.Trust, report.Status)
	}
}
