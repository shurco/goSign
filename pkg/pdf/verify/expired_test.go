package verify

import (
	"crypto/x509"
	"testing"
	"time"

	"github.com/digitorus/pdfsign"
	"github.com/digitorus/pkcs7"

	"github.com/shurco/firmisto/internal/testutil"
)

// A signature without a time stamp that was good when it claims to be made says when that ended.
func TestVerify_ExpiredSince(t *testing.T) {
	a, clockwork := newAuthority(t), newAuthority(t)
	month := time.Now().AddDate(0, 1, 0)
	until := func(end time.Time, edit func(*x509.Certificate)) *testutil.Cert {
		return a.issue("Alice", func(c *x509.Certificate) {
			c.NotAfter = end
			if edit != nil {
				edit(c)
			}
		})
	}
	short, long := until(month, nil), until(time.Now().AddDate(3, 0, 0), nil) // the authority lasts a year
	forServers := until(month, func(c *x509.Certificate) {
		c.UnknownExtKeyUsage, c.ExtKeyUsage = nil, []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	})
	stamped := func(cert *testutil.Cert) []byte {
		return approve(t, contract(), cert, func(b *pdfsign.SignBuilder) {
			b.Format(pdfsign.PAdES_B_T).Timestamp(testutil.NewTSAWith(t, a.issue("Clock", testutil.ForTimestamps), nil))
		})
	}
	later := func(o *Options) { o.Now = time.Now().AddDate(0, 2, 0) }
	muchLater := func(o *Options) { o.Now = time.Now().AddDate(2, 0, 0) }

	for name, c := range map[string]struct {
		file  []byte
		edit  func(*Options)
		trust Check
		want  *time.Time
	}{
		"the signer":           {approve(t, contract(), short, nil), later, CheckFailed, &short.NotAfter},
		"the authority":        {approve(t, contract(), long, nil), muchLater, CheckFailed, &a.NotAfter},
		"not yet":              {approve(t, contract(), short, nil), nil, CheckPassed, nil},
		"an unknown authority": {approve(t, contract(), short, nil), func(o *Options) { later(o); o.Roots = clockwork.options(t).Roots }, CheckFailed, nil},
		"not for documents":    {approve(t, contract(), forServers, nil), later, CheckFailed, nil},
		"with a time stamp":    {stamped(short), later, CheckPassed, nil},
	} {
		t.Run(name, func(t *testing.T) {
			o := a.options(t)
			if c.edit != nil {
				c.edit(&o)
			}
			got := mustCheck(t, c.file, o).Signatures[0]
			if got.Trust != c.trust || (got.ExpiredAt == nil) != (c.want == nil) || c.want != nil && !got.ExpiredAt.Equal(*c.want) {
				t.Errorf("signature: %+v, expired at %v, want trust %s and %v", got, got.ExpiredAt, c.trust, c.want)
			}
		})
	}

	// Without /M the time in the signature is the claimed one.
	root, err := pkcs7.ParseCertificate(readFixture(t, "brainpoolP256r1.ca.der"))
	if err != nil {
		t.Fatal(err)
	}
	o := a.options(t)
	o.Roots, o.Now = x509.NewCertPool(), time.Date(2200, 1, 1, 0, 0, 0, 0, time.UTC)
	o.Roots.AddCert(root)
	if got := mustCheck(t, readFixture(t, "brainpoolP256r1.pdf"), o).Signatures[0]; got.ExpiredAt == nil || got.ExpiredAt.Year() > 2199 {
		t.Errorf("without /M: %+v, expired at %v", got, got.ExpiredAt)
	}
}
