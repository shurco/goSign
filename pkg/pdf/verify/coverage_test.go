package verify

import (
	"bytes"
	"crypto/elliptic"
	"encoding/asn1"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/digitorus/pkcs7"

	"github.com/shurco/firmisto/internal/testutil"
)

var writtenRange = regexp.MustCompile(`/ByteRange \[0 (\d+) (\d+) (\d+)\] *`)

func TestCoverage_ByteRange(t *testing.T) {
	sealed := seal(t, contract(), testutil.NewCert("Alice", testutil.ECKey(elliptic.P256()), nil, nil))
	place := writtenRange.FindSubmatchIndex(sealed)
	number := func(i int) int {
		n, err := strconv.Atoi(string(sealed[place[2*i]:place[2*i+1]]))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	gap, after, length := number(1), number(2), number(3)
	numbers := func(a, b, c, d any) string { return fmt.Sprintf("[%v %v %v %v]", a, b, c, d) }

	for name, c := range map[string]struct {
		written string
		want    int // 0: refused
	}{
		"as it was made":             {numbers(0, gap, after, length), len(sealed)},
		"ends before the last byte":  {numbers(0, gap, after, length-1), len(sealed) - 1},
		"begins at the second byte":  {numbers(1, gap-1, after, length), 0},
		"gap begins before":          {numbers(0, gap-1, after, length), 0},
		"gap begins after":           {numbers(0, gap+1, after, length), 0},
		"gap ends before":            {numbers(0, gap, after-1, length+1), 0},
		"gap ends after":             {numbers(0, gap, after+1, length-1), 0},
		"parts overlap":              {numbers(0, gap, gap-10, length), 0},
		"behind the end of the file": {numbers(0, gap, after, length+1), 0},
		"nothing after the gap":      {numbers(0, gap, after, 0), 0},
		"negative":                   {numbers(0, gap, after, -length), 0},
		"over 64 bits":               {numbers(0, gap, after, fmt.Sprint("1844674407370955", 1616+length)), 0}, // 2^64 + length
		"a real number":              {numbers(0, gap, after, fmt.Sprint(length, ".0")), 0},
		"a reference":                {fmt.Sprintf("[0 %d %d 3 0 R]", gap, after), 0},
		"three numbers":              {fmt.Sprintf("[0 %d %d]", gap, after), 0},
		"six numbers":                {fmt.Sprintf("[0 %d %d 1 %d 1]", gap, after, len(sealed)-1), 0},
		"no array":                   {"0", 0},
	} {
		text := fmt.Sprintf("%-*s", place[1]-place[0], "/ByteRange "+c.written)
		if len(text) != place[1]-place[0] {
			t.Fatalf("%s: no room in the file for %s", name, c.written)
		}
		file := bytes.Clone(sealed)
		copy(file[place[0]:], text)
		signature := rootOf(t, file).Key("AcroForm").Key("Fields").Index(0).Key("V")
		if end, err := covered(file, signature); end != c.want || (err == nil) != (c.want > 0) {
			t.Errorf("%s: %d, %v, want %d", name, end, err, c.want)
		}
	}
}

// Every change of a file is seen, wherever it is. A few bytes of a signature are signed by nobody: its
// padding, its header before the certificate, and the version before the signer. Another name of an
// algorithm there makes the signature one that cannot be checked, which is no good answer either.
func TestVerify_AnyByte(t *testing.T) {
	cert := testutil.NewCert("Alice", testutil.ECKey(elliptic.P256()), nil, nil)
	sealed := seal(t, contract(), cert)
	o := newAuthority(t).options(t)
	o.Own = func(string) bool { return true }
	place := writtenRange.FindSubmatch(sealed)
	start, _ := strconv.Atoi(string(place[1]))
	end, _ := strconv.Atoi(string(place[2]))
	certificate := bytes.Index(sealed, []byte(hex.EncodeToString(cert.Raw)))
	afterCertificate := certificate + 2*len(cert.Raw)
	version := afterCertificate + bytes.Index(sealed[afterCertificate:], []byte("020101")) + 4
	padding := start + len(strings.TrimRight(string(sealed[start:end-1]), "0"))
	nobody := func(i int) bool {
		return i > start && i < certificate || i == version || i == version+1 || i >= padding && i < end-1
	}

	// algorithm tells whether the byte is in the name of an algorithm or of a curve.
	algorithm := func(i int) bool {
		return slices.ContainsFunc([]asn1.ObjectIdentifier{
			pkcs7.OIDDigestAlgorithmSHA256, ecdsaWithSHA256, {1, 2, 840, 10045, 2, 1}, p256,
		}, func(id asn1.ObjectIdentifier) bool {
			der, _ := asn1.Marshal(id)
			name := []byte(hex.EncodeToString(der))
			for from := start; ; from += len(name) {
				at := bytes.Index(sealed[from:end], name)
				if at < 0 {
					return false
				}
				if from += at; i >= from && i < from+len(name) {
					return true
				}
			}
		})
	}

	tried := 0
	for i := 0; i < len(sealed); i += 17 {
		if nobody(i) {
			continue
		}
		tried++
		changed := bytes.Clone(sealed)
		if changed[i] != '0' && bytes.IndexByte([]byte("123456789abcdef"), changed[i]) >= 0 {
			changed[i] = '0' // with ^ 1 a hex letter can stay the same digit
		} else {
			changed[i] ^= 1
		}
		if report, err := Document(t.Context(), changed, o); err == nil && report.Status != StatusModified && report.Status != StatusUnsigned && !(report.Status == StatusUnverified && algorithm(i)) {
			t.Errorf("byte %d changed from %q to %q: %+v", i, sealed[i], changed[i], report)
		}
	}
	if tried < 100 {
		t.Errorf("%d bytes were tried, want at least 100", tried)
	}
}
