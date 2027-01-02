package audit

import (
	"bytes"
	"cmp"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/shurco/firmisto/pkg/pdf/page"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

var noon = time.Date(2026, 12, 30, 15, 5, 9, 0, time.FixedZone("UTC+3", 3*60*60))

func sample(signers int) Input {
	in := Input{
		Title: "Договор аренды", DocumentID: "00c95859-98ef-42cd-a801-2023b75a9431", FormSHA256: strings.Repeat("0123456789abcdef", 4),
		Completed: Event{Seq: 4242, Type: "document.completed", At: noon, Hash: strings.Repeat("0f", 16) + strings.Repeat("a7", 16)},
		VerifyURL: "https://app.example.com/verify?document=00c95859-98ef-42cd-a801-2023b75a9431",
	}
	for i := range signers {
		in.Signers = append(in.Signers, Signer{
			Name: "Ann Lee", Email: fmt.Sprintf("ann%02d@example.com", i), Role: "Tenant", SentAt: noon, OpenedAt: noon, SignedAt: noon,
			IP: "192.0.2.7", Location: "Riga, Latvia", Consent: "Ticked the box, version 1", SignatureID: fmt.Sprintf("SIG-000000%02d", i),
		})
	}
	return in
}

// render joins the sheets as the finished document has them.
func render(t *testing.T, in Input) []byte {
	t.Helper()
	sheets, err := Render(in)
	if err != nil {
		t.Fatal(err)
	}
	pdf, err := page.Append(t.Context(), testpdf.Engine(t), sheets...)
	if err != nil {
		t.Fatal(err)
	}
	return pdf
}

// columnTexts is what stands between two sides of each page, from the top to the bottom and without spaces.
func columnTexts(words []testpdf.Word, from, to float64) []string {
	words = slices.Clone(words)
	slices.SortStableFunc(words, func(a, b testpdf.Word) int {
		return cmp.Or(cmp.Compare(a.Page, b.Page), cmp.Compare(int(a.Y), int(b.Y)), cmp.Compare(a.X, b.X))
	})
	texts := make([]string, words[len(words)-1].Page+1)
	for _, w := range words {
		if w.X >= from-1 && w.X < to-1 {
			texts[w.Page] += w.Text
		}
	}
	return texts
}

func unspaced(text string) string { return strings.Join(strings.Fields(text), "") }

// noise is a picture that does not get smaller when it is compressed.
func noise(t *testing.T, seed uint64) []byte {
	t.Helper()
	random := rand.New(rand.NewPCG(seed, 0))
	img := image.NewRGBA(image.Rect(0, 0, 100, 100))
	for y := range 100 {
		for x := range 100 {
			img.Set(x, y, color.RGBA{R: byte(random.Uint32()), G: byte(random.Uint32()), B: byte(random.Uint32()), A: 255})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestAudit_Rows(t *testing.T) {
	for _, count := range []int{1, 5, 6, 50} {
		t.Run(strconv.Itoa(count), func(t *testing.T) {
			in := sample(count)
			for i := range in.Signers {
				signer := &in.Signers[i]
				signer.Name = fmt.Sprintf("N%02d", i) + strings.Repeat("Wm", 126)
				if i%2 == 1 {
					signer.Name = fmt.Sprintf("Ж%02d ", i) + strings.Repeat("Щю ", 83) + "Й"
				}
				signer.Email = fmt.Sprintf("e%02d", i) + strings.Repeat("a", 239) + "@example.com"
				in.Events = append(in.Events, Event{Seq: i + 1, Type: "signer.signed", Who: signer.Name, IP: "2001:db8:1111:2222:3333:4444:5555:6666", At: noon})
			}
			words := testpdf.Words(t, render(t, in))

			for _, w := range words {
				if w.X < margin-1 || w.X+w.W > margin+width+1 || w.Y < margin-1 || w.Y+w.H > bottom+1 {
					t.Errorf("%+v is outside the margins", w)
				}
			}
			facts := columnTexts(words, margin, margin+width-pictureWidth-gap)
			numbers := columnTexts(words, margin+width-pictureWidth, margin+width)
			who := strings.Join(columnTexts(words, margin+265, margin+420), "")
			for i, signer := range in.Signers {
				name := unspaced(signer.Name)
				at := slices.IndexFunc(facts, func(text string) bool { return strings.Contains(text, name+textEmail) })
				if at < 0 || !strings.Contains(facts[at], "a@example.com"+textRole) || !strings.Contains(numbers[at], signer.SignatureID) {
					t.Errorf("signer %d: the block is not whole on one page", i)
				}
				if !strings.Contains(who, name) {
					t.Errorf("signer %d: the name in the table is cut", i)
				}
			}
			emails := strings.Join(columnTexts(words, margin+labelWidth+gap, margin+width-pictureWidth-gap), "")
			for i, signer := range in.Signers {
				if !strings.Contains(emails, signer.Email) {
					t.Errorf("signer %d: the address is cut", i)
				}
			}
		})
	}
}

func TestAudit_Facts(t *testing.T) {
	in := sample(1)
	in.Title, in.Signers[0].Location = "Lease\x00\u202e 1", ""
	in.Signers = append(in.Signers, Signer{Name: "Bob"})
	text := unspaced(testpdf.Text(t, render(t, in)))
	for _, want := range []string{"Lease1", "2026-12-3012:05:09UTC", "ann00@example.com", "192.0.2.7", "Tickedthebox,version1", "00c95859-98ef-42cd-a801-2023b75a9431"} {
		if !strings.Contains(text, want) {
			t.Errorf("no %q in %s", want, text)
		}
	}
	if got := strings.Count(text, textUnknown); got != 1+7 { // the place of Ann, and everything about Bob
		t.Errorf("%d unknown facts, want 8", got)
	}
	if got := strings.Count(text, textEmail); got != 1 {
		t.Errorf("%d addresses, want only the one of Ann", got)
	}
}

// The system is nobody to name, so the line of its event names nobody. A person without a name is unknown.
func TestAudit_SystemEvent(t *testing.T) {
	for system, want := range map[bool]int{true: 0, false: 1} {
		in := sample(1)
		in.Events = []Event{{Seq: 1, Type: "signer.notified", System: system, At: noon}}
		if got := strings.Count(unspaced(testpdf.Text(t, render(t, in))), textUnknown); got != want {
			t.Errorf("system %v: %d unknown facts, want %d", system, got, want)
		}
	}
}

func TestAudit_ChainHead(t *testing.T) {
	in := sample(1)
	words := testpdf.Words(t, render(t, in))
	after := func(text string) string {
		i := slices.IndexFunc(words, func(w testpdf.Word) bool { return w.Text == text[:32] })
		j := slices.IndexFunc(words, func(w testpdf.Word) bool { return w.Text == text[32:] && w.X == words[max(i, 0)].X })
		if i < 0 || j < 0 || words[j].Y <= words[i].Y {
			return ""
		}
		return words[i].Text + words[j].Text
	}
	if got := after(in.Completed.Hash); got != in.Completed.Hash {
		t.Errorf("hash of the event = %q, want %q", got, in.Completed.Hash)
	}
	if !slices.ContainsFunc(words, func(w testpdf.Word) bool { return w.Text == "4242" }) {
		t.Error("the number of the event is missing")
	}
}

// Anybody can read the paper: the code leads to the page that checks the document, and to nobody's own page.
func TestAudit_NoToken(t *testing.T) {
	in := sample(2)
	pdf := render(t, in)
	if !testpdf.HasQR(t, pdf, in.VerifyURL) || testpdf.HasQR(t, pdf, in.VerifyURL+"0") {
		t.Error("the QR code does not lead to the address")
	}
	if got := len(testpdf.Pictures(t, pdf)); got != 1 {
		t.Errorf("%d pictures, want only the QR code", got)
	}
	if text := unspaced(testpdf.Text(t, pdf)); strings.Contains(text, "/s/") || !strings.Contains(text, in.VerifyURL) {
		t.Errorf("text = %s, want only the address of the check", text)
	}
}

func TestAudit_ManyEvents(t *testing.T) {
	in := sample(1)
	for i := range 300 {
		in.Events = append(in.Events, Event{Seq: i + 1, Type: "signer.reminded", Who: "Ann Lee", IP: "192.0.2.7", At: noon})
	}
	words := testpdf.Words(t, render(t, in))

	headers := map[int]float64{} // where the header is, by the page
	for _, w := range words {
		if w.Text == textNumber {
			headers[w.Page] = w.Y
		}
	}
	var numbers []int
	for _, w := range words {
		number, err := strconv.Atoi(w.Text)
		if err != nil || w.X >= margin+30 {
			continue
		}
		numbers = append(numbers, number)
		if top, found := headers[w.Page]; !found || top >= w.Y {
			t.Errorf("event %d has no header on page %d", number, w.Page+1)
		}
	}
	slices.Sort(numbers)
	if len(headers) < 4 {
		t.Errorf("the table is on %d pages", len(headers))
	}
	for i, number := range numbers {
		if number != i+1 {
			t.Fatalf("line %d has the number %d", i+1, number)
		}
	}
	if len(numbers) != 300 {
		t.Errorf("%d events, want 300", len(numbers))
	}
}

// PDFium copies everything that a file shares into every page of it.
func TestAudit_PicturesOnce(t *testing.T) {
	in, size := sample(20), 0
	for i := range in.Signers {
		in.Signers[i].Signature = noise(t, uint64(i))
		size += len(in.Signers[i].Signature)
	}
	pdf := render(t, in)
	if len(pdf) > 2*size {
		t.Errorf("the file has %d bytes, the pictures %d", len(pdf), size)
	}
	if got := len(testpdf.Pictures(t, pdf)); got != 21 {
		t.Errorf("%d pictures, want 20 signatures and the QR code", got)
	}
}
