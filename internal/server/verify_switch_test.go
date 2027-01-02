package server

import (
	"crypto/elliptic"
	"testing"

	"golang.org/x/crypto/ocsp"

	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/verify"
)

type switchedFile struct {
	Status     verify.Status `json:"status"`
	Signatures []struct {
		Trust      verify.Check `json:"trust"`
		Revocation verify.Check `json:"revocation"`
	} `json:"signatures"`
	RevocationCheckOff bool `json:"revocation_check_off"`
	NoTrustList        bool `json:"no_trust_list"`
}

// checkedWith checks a file on a server with these switches, which trusts the authority if it is given.
func checkedWith(t *testing.T, revocationCheck, download, trusted bool, file func(*testutil.Cert) []byte) switchedFile {
	t.Helper()

	d := testDeps(t)
	d.cfg.RevocationCheck, d.cfg.TrustListDownload = revocationCheck, download
	app := accessApp{App: newApp(d), pool: d.pool}
	authority := testutil.NewCert("Stranger authority", testutil.ECKey(elliptic.P256()), nil, nil)
	if trusted {
		authority = app.trustedAuthority(t)
	}
	return answerData[switchedFile](t, app.checkFile(t, file(authority)))
}

func TestVerifyAPI_Switches(t *testing.T) {
	testutil.UseRedis(t)
	sealed := func(authority *testutil.Cert) []byte {
		return sealWith(t, contractPDF(), testutil.NewCert("Alice", testutil.ECKey(elliptic.P256()), authority, nil))
	}

	on := checkedWith(t, true, true, true, sealed)
	if on.RevocationCheckOff || on.NoTrustList || on.Status != verify.StatusUnconfirmed {
		t.Errorf("on: %+v", on)
	}

	// Nobody asked: a trusted certificate is not called fine.
	off := checkedWith(t, false, true, true, sealed)
	if !off.RevocationCheckOff || off.Status != verify.StatusUnconfirmed || off.Signatures[0].Revocation != verify.CheckUnknown {
		t.Errorf("revocation off: %+v", off)
	}
	// The signed answer of the authority in the file is still read.
	carried := checkedWith(t, false, true, true, func(authority *testutil.Cert) []byte {
		return answered(t, testutil.NewCert("Carol", testutil.ECKey(elliptic.P256()), authority, nil), authority, ocsp.Good)
	})
	if carried.Status != verify.StatusValid {
		t.Errorf("revocation off, answer in the file: %+v", carried)
	}

	// Lists that are already there are used.
	kept := checkedWith(t, true, false, true, sealed)
	if kept.NoTrustList || kept.Signatures[0].Trust != verify.CheckPassed {
		t.Errorf("download off with a list: %+v", kept)
	}
	// Without one the issuer was not looked up, which is not the same as not trusted.
	none := checkedWith(t, true, false, false, sealed)
	if !none.NoTrustList || none.Signatures[0].Trust != verify.CheckUnknown || none.Status != verify.StatusUntrusted {
		t.Errorf("download off without a list: %+v", none)
	}
	waiting := checkedWith(t, true, true, false, sealed)
	if waiting.NoTrustList || waiting.Signatures[0].Trust != verify.CheckFailed {
		t.Errorf("download on without a list: %+v", waiting)
	}
}
