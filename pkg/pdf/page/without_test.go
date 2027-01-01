package page_test

import (
	"bytes"
	"testing"

	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/page"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// Nothing of a widget that is left out is drawn, and the others stay.
func TestNormalize_Without(t *testing.T) {
	e := testpdf.Engine(t)
	text := testpdf.Field{Entries: "/FT /Tx /T (a) /V (JOHN)", Appearance: "BT /F1 12 Tf 2 5 Td (JOHN) Tj ET"}
	shown := func(file []byte, without ...engine.Annot) []byte {
		t.Helper()
		clean, err := page.Normalize(t.Context(), e, file, without...)
		if err != nil {
			t.Fatalf("normalize: %v", err)
		}
		pictures, err := testpdf.Shown(t.Context(), e, clean)
		if err != nil {
			t.Fatalf("render: %v", err)
		}
		return pictures[0]
	}

	one, two := testpdf.Form(text).Build(), testpdf.Form(text, text).Build()
	if !bytes.Equal(shown(one, engine.Annot{Page: 0, Index: 0}), shown(testpdf.Form().Build())) {
		t.Error("the page still shows the widget")
	}
	if !bytes.Equal(shown(two, engine.Annot{Page: 0, Index: 1}), shown(one)) {
		t.Error("the page does not show the other widget alone")
	}
}
