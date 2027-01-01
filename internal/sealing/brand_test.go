package sealing

import (
	"bytes"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/shurco/gosign/internal/files"
	"github.com/shurco/gosign/pkg/pdf/testpdf"
)

// The page of signatures has the brand of the moment of completion, whatever it is later.
func TestCertificate_BrandFrozen(t *testing.T) {
	w := newWorkshop(t)
	var picture bytes.Buffer
	w.ok(png.Encode(&picture, image.NewNRGBA(image.Rect(0, 0, 60, 20))))
	logo, err := w.store.Put(w.t.Context(), w.pool, files.In{
		OrgID: owner.OrgID, Kind: files.KindBrand, MIME: "image/png", Data: picture.Bytes(), Width: 60, Height: 20,
	})
	w.ok(err)
	w.exec(`INSERT INTO brand (organization_id, name, color, logo_file_id) VALUES ($1, 'Frozen Studio', '#123456', $2)`, owner.OrgID, logo.ID)
	doc := w.contract()
	w.exec(`UPDATE brand SET name = 'Later Studio', color = '#654321', logo_file_id = NULL WHERE organization_id = $1`, owner.OrgID)

	evidence, err := w.documents.Evidence(t.Context(), doc.id)
	w.ok(err)
	if b := evidence.Brand; b == nil || b.Name != "Frozen Studio" || b.Color != "#123456" || b.LogoFileID != logo.ID || len(b.LogoSHA256) != 64 {
		t.Fatalf("brand of the journal = %+v", b)
	}
	sheet, err := readBrand(t.Context(), w.store, owner.OrgID, evidence.Brand)
	w.ok(err)
	if !bytes.Equal(sheet.Logo, picture.Bytes()) {
		t.Errorf("logo of %d bytes, want the %d of the completion", len(sheet.Logo), picture.Len())
	}

	w.seal(doc.id)
	text := testpdf.Text(t, w.file(doc.id))
	for _, want := range []string{"Frozen Studio", "Signed via goSign"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in %s", want, text)
		}
	}
	if strings.Contains(text, "Later Studio") {
		t.Errorf("a later name in %s", text)
	}
}
