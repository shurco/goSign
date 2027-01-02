package files

import (
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/testutil"
)

func TestStore_SignedAddress(t *testing.T) {
	testutil.UseSecretKey(t)
	now := time.Date(2026, 5, 1, 10, 30, 0, 0, time.UTC)
	s := &Store{now: func() time.Time { return now }}

	for at, hour := range map[time.Time]int{
		time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC):   11,
		time.Date(2026, 5, 1, 10, 0, 0, 500, time.UTC): 12,
		now: 12,
	} {
		now = at
		address, err := url.Parse(s.URL("page-id", KindThumb))
		if err != nil {
			t.Fatal(err)
		}
		want := strconv.FormatInt(time.Date(2026, 5, 1, hour, 0, 0, 0, time.UTC).Unix(), 10)
		if exp := address.Query().Get("exp"); exp != want || address.Path != "/v1/files/page-id" {
			t.Errorf("at %s: %s, want exp %s", at, address, want)
		}
	}

	now = time.Date(2026, 5, 1, 10, 30, 0, 0, time.UTC)
	address, _ := url.Parse(s.URL("page-id", KindThumb))
	exp, sig := address.Query().Get("exp"), address.Query().Get("sig")
	if left, ok := s.Signed("page-id", KindThumb, exp, sig); !ok || left != 90*time.Minute {
		t.Errorf("the address: %s, %t, want 1h30m", left, ok)
	}
	for name, got := range map[string][4]string{
		"another id":      {"other-id", KindThumb, exp, sig},
		"another variant": {"page-id", KindPreview, exp, sig},
		"a later end":     {"page-id", KindThumb, exp + "0", sig},
		"no number":       {"page-id", KindThumb, "soon", sig},
		"another sig":     {"page-id", KindThumb, exp, "A" + sig[1:] + "A"},
		"no sig":          {"page-id", KindThumb, exp, ""},
	} {
		if _, ok := s.Signed(got[0], got[1], got[2], got[3]); ok {
			t.Errorf("%s is taken", name)
		}
	}
	now = time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	if _, ok := s.Signed("page-id", KindThumb, exp, sig); ok {
		t.Error("an expired address is taken")
	}
}

func TestStore_ArchiveAddress(t *testing.T) {
	testutil.UseSecretKey(t)
	asked := time.Date(2026, 5, 1, 10, 30, 0, 0, time.UTC)
	now := asked
	s := &Store{now: func() time.Time { return now }}

	address, err := url.Parse(s.ArchiveURL("file-id"))
	if err != nil {
		t.Fatal(err)
	}
	query := address.Query()
	exp, sig := query.Get("exp"), query.Get("sig")
	if left, ok := s.Signed("file-id", "", exp, sig); !ok || left != time.Minute || query.Has("variant") || address.Path != "/v1/files/file-id" {
		t.Errorf("%s: %s, %t, want one minute and no variant", address, left, ok)
	}
	if _, ok := s.Signed("file-id", KindPreview, exp, sig); ok {
		t.Error("the signature of an archive opens a picture")
	}
	picture, _ := url.Parse(s.URL("file-id", KindPreview))
	if _, ok := s.Signed("file-id", "", picture.Query().Get("exp"), picture.Query().Get("sig")); ok {
		t.Error("the signature of a picture opens an archive")
	}
	now = asked.Add(time.Minute)
	if _, ok := s.Signed("file-id", "", exp, sig); ok {
		t.Error("an expired address is taken")
	}
}
