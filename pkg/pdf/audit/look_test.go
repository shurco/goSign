package audit

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

// word is the first word with this text.
func word(t *testing.T, words []testpdf.Word, text string) testpdf.Word {
	t.Helper()
	i := slices.IndexFunc(words, func(w testpdf.Word) bool { return w.Text == text })
	if i < 0 {
		t.Fatalf("no word %q", text)
	}
	return words[i]
}

func TestSheet_Fonts(t *testing.T) {
	sheets, err := Render(sample(1))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{display.family, plain.family, strong.family} {
		if !bytes.Contains(sheets[0], []byte("/BaseFont /"+name)) {
			t.Errorf("no font %s", name)
		}
	}
	if bytes.Contains(sheets[0], []byte("Liberation")) {
		t.Error("the fallback is in a sheet that does not need it")
	}
}

// A name stays readable also when the fonts of the style have no letters for it.
func TestSheet_Fallback(t *testing.T) {
	in := sample(1)
	in.Signers[0].Name = "Ελένη"
	in.Signers = append(in.Signers, Signer{Name: "Анна Лебедева"})
	text := unspaced(testpdf.Text(t, render(t, in)))
	for _, want := range []string{"Ελένη", "АннаЛебедева"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in %s", want, text)
		}
	}
}

func TestSheet_TwoOnALine(t *testing.T) {
	in := sample(3)
	for i, name := range []string{"Alice", "Bob", "Carol"} {
		in.Signers[i].Name = name
	}
	words := testpdf.Words(t, render(t, in))
	alice, bob, carol := word(t, words, "Alice"), word(t, words, "Bob"), word(t, words, "Carol")
	if bob.Y != alice.Y || alice.X > pageWidth/2 || bob.X < pageWidth/2 {
		t.Errorf("Alice = %+v and Bob = %+v are not side by side", alice, bob)
	}
	if carol.Y <= alice.Y || carol.X != alice.X {
		t.Errorf("Carol = %+v is not on the next line", carol)
	}
}

// A name that does not fit into half of the width gets the whole width.
func TestSheet_LongNameAlone(t *testing.T) {
	in := sample(2)
	in.Signers[0].Name, in.Signers[1].Name = "Alice", "Bob "+strings.Repeat("Wm ", 80)
	words := testpdf.Words(t, render(t, in))
	alice, bob := word(t, words, "Alice"), word(t, words, "Bob")
	// Bob may go to the next page: his block stays whole.
	if (bob.Page == alice.Page && bob.Y <= alice.Y) || bob.Page < alice.Page || bob.X != alice.X {
		t.Errorf("Bob = %+v is not below Alice = %+v", bob, alice)
	}
}

func TestPlace(t *testing.T) {
	for name, tc := range map[string]struct{ w, h, wantW, wantH float64 }{
		"wide": {600, 100, 180, 30},
		"high": {100, 200, 33, 66},
	} {
		if w, h := fit(tc.w, tc.h, 180, 66); w != tc.wantW || h != tc.wantH {
			t.Errorf("%s: %v by %v, want %v by %v", name, w, h, tc.wantW, tc.wantH)
		}
	}
}
