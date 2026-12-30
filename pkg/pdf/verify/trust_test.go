package verify

import (
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/digitorus/pdfsign"

	"github.com/shurco/gosign/internal/testutil"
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
