package verify

import (
	"bytes"
	"cmp"
	"crypto"
	"crypto/sha256"
	"encoding/asn1"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/digitorus/pdf"
	"github.com/digitorus/pkcs7"
	"github.com/digitorus/timestamp"

	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// signer makes the content of a signature for the signed bytes.
type signer struct {
	subFilter string
	sign      func(t *testing.T, signed []byte) []byte
}

func person(cert *testutil.Cert) signer {
	return signer{"ETSI.CAdES.detached", func(t *testing.T, signed []byte) []byte {
		data, err := pkcs7.NewSignedData(signed)
		if err != nil {
			t.Fatal(err)
		}
		data.SetDigestAlgorithm(pkcs7.OIDDigestAlgorithmSHA256)
		if err := data.AddSigner(cert.Certificate, cert.Key, pkcs7.SignerInfoConfig{}); err != nil {
			t.Fatal(err)
		}
		data.Detach()
		message, err := data.Finish()
		if err != nil {
			t.Fatal(err)
		}
		return message
	}}
}

func timeService(cert *testutil.Cert) signer {
	return signer{timestampFilter, func(t *testing.T, signed []byte) []byte {
		hash := sha256.Sum256(signed)
		stamp := timestamp.Timestamp{
			HashAlgorithm: crypto.SHA256, HashedMessage: hash[:], Time: time.Now(), Policy: asn1.ObjectIdentifier{1, 2, 3, 4, 1}, AddTSACertificate: true,
		}
		response, err := stamp.CreateResponseWithOpts(cert.Certificate, cert.Key, crypto.SHA256)
		if err != nil {
			t.Fatal(err)
		}
		token, err := timestamp.ParseResponse(response)
		if err != nil {
			t.Fatal(err)
		}
		return token.RawToken
	}}
}

// field is a new field with a signature, as somebody who writes the bytes himself can make it. pdfsign
// makes only correct ones.
type field struct {
	rect  string // the whole page without it; ZERO, WIDTH and HEIGHT are the numbers of objects with these values
	pages int    // that show the field, 1 without it
	form  string // further entries of /AcroForm
	more  string // further entries of the signature dictionary
	room  int    // for /Contents, in hex digits; 12,000 without it
}

// signWith adds the field and its signature in one update. The field shows a red page.
func signWith(t *testing.T, file []byte, by signer, f field) []byte {
	t.Helper()

	reader, err := pdf.NewReader(bytes.NewReader(file), int64(len(file)))
	if err != nil {
		t.Fatal(err)
	}
	if f.rect == "" {
		f.rect = "[0 0 612 792]"
	}
	first := uint32(reader.Trailer().Key("Size").Int64())
	number, look, signature := first, first+1, first+2
	zero, width, height := first+3, first+4, first+5
	f.rect = strings.NewReplacer("ZERO", fmt.Sprint(zero), "WIDTH", fmt.Sprint(width), "HEIGHT", fmt.Sprint(height)).Replace(f.rect)
	root := reader.Trailer().Key("Root")
	fields := fmt.Sprintf("%d 0 R", number)
	if old := root.Key("AcroForm").Key("Fields").Index(0).GetPtr().GetID(); old != 0 { // none in a file without a signature
		fields = fmt.Sprintf("%d 0 R %s", old, fields)
	}
	room := cmp.Or(f.room, 12_000)
	objects := map[uint32]string{
		number: fmt.Sprintf("<< /Type /Annot /Subtype /Widget /FT /Sig /T (Cover) /F 4 /Rect %s /AP << /N %d 0 R >> /V %d 0 R >>", f.rect, look, signature),
		look:   testpdf.Stream("/Type /XObject /Subtype /Form /BBox [0 0 612 792]", "1 0 0 rg 0 0 612 792 re f"),
		signature: fmt.Sprintf("<< /Type /Sig /Filter /Adobe.PPKLite /SubFilter /%s /ByteRange [0 1111111111 2222222222 3333333333] /Contents <%s> %s >>",
			by.subFilter, strings.Repeat("0", room), f.more),
		zero: "0", width: "612", height: "792",
		root.GetPtr().GetID(): strings.TrimSuffix(testpdf.Dictionary(root, "AcroForm"), ">>") +
			fmt.Sprintf("/AcroForm << /SigFlags 3 /Fields [%s] %s >> >>", fields, f.form),
	}
	kids := root.Key("Pages").Key("Kids")
	for i := range max(f.pages, 1) {
		page := kids.Index(i)
		objects[page.GetPtr().GetID()] = strings.TrimSuffix(testpdf.Dictionary(page), ">>") + fmt.Sprintf("/Annots [%d 0 R] >>", number)
	}

	out := testpdf.Update(t, file, objects, "")
	gap := bytes.LastIndex(out, []byte("/Contents <")) + len("/Contents ")
	after := gap + room + 2
	for old, now := range map[string]int{"1111111111": gap, "2222222222": after, "3333333333": len(out) - after} {
		out = bytes.Replace(out, []byte(old), fmt.Appendf(nil, "%010d", now), 1)
	}
	message := by.sign(t, append(bytes.Clone(out[:gap]), out[after:]...))
	if len(message) > room/2 {
		t.Fatalf("the signature has %d bytes", len(message))
	}
	hex.Encode(out[gap+1:], message)
	return out
}
