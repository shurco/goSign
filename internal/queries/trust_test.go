package queries

import (
	"crypto/elliptic"
	"crypto/x509"
	"testing"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
)

func TestTrust_Roots(t *testing.T) {
	pool := testutil.NewTestDB(t)
	q := TrustQueries{pool}
	mustExec(t, pool, `DELETE FROM trust_list`)
	first, second := testutil.NewCA("First", nil), testutil.NewCA("Second", nil)
	// trusts tells which of the two authorities the pool of roots has.
	trusts := func(step string, wantFirst, wantSecond bool) {
		t.Helper()
		roots, err := q.Roots(t.Context())
		if err != nil || roots == nil {
			t.Fatalf("%s: roots = %v, %v, want a pool", step, roots, err)
		}
		for ca, want := range map[*testutil.Cert]bool{first: wantFirst, second: wantSecond} {
			_, err := testutil.NewCert("Alice", testutil.ECKey(elliptic.P256()), ca, nil).
				Verify(x509.VerifyOptions{Roots: roots, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageAny}})
			if (err == nil) != want {
				t.Errorf("%s: a certificate of %s: %v, want trusted = %v", step, ca.Subject.CommonName, err, want)
			}
		}
	}
	list := func(ca *testutil.Cert) []models.TrustCert {
		return []models.TrustCert{{Name: ca.Subject.CommonName, DER: ca.Raw}}
	}

	trusts("no lists", false, false)
	if last, err := q.TimeUpdateAdobeTL(t.Context()); err != nil || last != nil {
		t.Errorf("last update = %v, %v, want never", last, err)
	}
	for name, ca := range map[string]*testutil.Cert{"a": first, "b": second} {
		if err := q.ReplaceList(t.Context(), name, list(ca)); err != nil {
			t.Fatal(err)
		}
	}
	trusts("two lists", true, true)

	for name, broken := range map[string][]models.TrustCert{"empty": nil, "without a certificate": {{Name: "Broken"}}} {
		if err := q.ReplaceList(t.Context(), "a", broken); err == nil {
			t.Errorf("%s: no error", name)
		}
		trusts(name, true, true)
	}

	if err := q.ReplaceList(t.Context(), "a", list(second)); err != nil {
		t.Fatal(err)
	}
	trusts("a new list", false, true)
	if last, err := q.TimeUpdateAdobeTL(t.Context()); err != nil || last == nil {
		t.Errorf("last update = %v, %v, want a time", last, err)
	}
}

func TestTrust_Migration(t *testing.T) {
	const (
		trustDER   = 20261230000006
		beforeDER  = 20261230000005
		addOld     = `INSERT INTO trust_list (list, name, aki, ski) VALUES ('tl12', 'Old', 'A', 'B')`
		countLists = `SELECT count(*)::text FROM trust_list`
	)
	pool := testutil.NewTestDBAt(t, beforeDER)
	migrations := schemaMigrations(t, pool)
	mustExec(t, pool, addOld)
	if _, err := migrations.UpTo(t.Context(), trustDER); err != nil {
		t.Fatalf("up: %v", err)
	}
	if got := text(t, pool, countLists); got != "0" {
		t.Errorf("%s rows after up, want none: the worker downloads the lists only into an empty table", got)
	}
	mustExec(t, pool, `INSERT INTO trust_list (list, name, der) VALUES ('tl12', 'New', '\x00')`)
	if _, err := migrations.DownTo(t.Context(), beforeDER); err != nil {
		t.Fatalf("down: %v", err)
	}
	mustExec(t, pool, addOld)
	if got := text(t, pool, countLists); got != "1" {
		t.Errorf("%s rows after down, want only the one of this test", got)
	}
}
