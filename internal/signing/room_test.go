package signing

import (
	"strings"
	"testing"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

func TestComplete_TooLongAnswer(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.sent("ann")
	ok(t, d.service.Open(t.Context(), d.token(doc, "ann"), Meta{}))
	before := d.rows(doc.ID)

	fields := wantRefusal(t, d.complete(doc, "ann", strings.Repeat("a long answer ", 100)), 422, webutil.CodeFieldsInvalid)
	if len(fields) != 1 || !strings.Contains(fields["field-ann"], "too long") {
		t.Errorf("fields = %q, want a text for the field", fields)
	}
	if d.rows(doc.ID) != before {
		t.Error("the refusal has changed something")
	}
	if got := d.load(doc.ID).Signers[0].Status; got != SignerOpened {
		t.Errorf("signer = %q, want opened", got)
	}

	ok(t, d.complete(doc, "ann", "a short answer"))
	ok(t, d.complete(doc, "ann", "a short answer")) // the same check when it comes again
	d.wantIntact(doc.ID)
}

// Without its page the document could never be finished.
func TestComplete_PageMissing(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.sent("ann")
	d.givePage(user2.OrgID)
	before := d.rows(doc.ID)

	if err := d.complete(doc, "ann", "Ann"); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Errorf("error = %v, want the missing page", err)
	}
	if d.rows(doc.ID) != before {
		t.Error("the error has changed something")
	}
}

// The signer could not repair a text of the author.
func TestSend_TooLongDefault(t *testing.T) {
	long := strings.Repeat("a long text ", 100)
	number := func(v float64) *float64 { return &v }
	cells := func(second int) func(*docform.Field) {
		return func(f *docform.Field) {
			f.Type, f.Places[0].Cells = docform.TypeCells, 6
			another := f.Places[0]
			another.Cells = second
			f.Places = append(f.Places, another)
		}
	}
	for name, tc := range map[string]struct {
		change  func(*docform.Field)
		refused bool
	}{
		"value":       {func(f *docform.Field) { f.ReadOnly, f.Default = true, long }, true},
		"short value": {func(f *docform.Field) { f.ReadOnly, f.Default = true, "short" }, false},
		"proposal":    {func(f *docform.Field) { f.Default = long }, false}, // the signer can change it
		"option": {func(f *docform.Field) {
			f.Type, f.Options = docform.TypeSelect, []docform.Option{{ID: "a", Label: "A"}, {ID: "b", Label: long}}
		}, true},
		"option of a mark": {func(f *docform.Field) {
			f.Type, f.Options, f.Places[0].OptionID = docform.TypeRadio, []docform.Option{{ID: "a", Label: long}}, "a"
		}, false},
		"date": {func(f *docform.Field) {
			f.Type, f.Look.Format, f.Places[0].W, f.Places[0].H = docform.TypeDate, "MMMM D, YYYY", 0.05, 0.01
		}, true},
		"date of signing":                 {func(f *docform.Field) { f.Type, f.ReadOnly, f.Default = docform.TypeDate, true, docform.SigningDate }, false},
		"no room at all":                  {func(f *docform.Field) { f.Places[0].H = 0.001 }, true},
		"fewer cells in the second place": {cells(4), true},
		"more cells in the second place":  {cells(8), false},
		"long minimum":                    {func(f *docform.Field) { f.Check.Min = number(1000) }, true},
		"short minimum":                   {func(f *docform.Field) { f.Check.Min = number(10) }, false},
		"endless minimum":                 {func(f *docform.Field) { f.Check.Min = number(1e300) }, true},
		"format of a number": {func(f *docform.Field) {
			f.Type, f.Look.Format, f.Places[0].W, f.Places[0].H = docform.TypeNumber, "usd", 0.025, 0.01 // room for a 0, not for $0.00
		}, true},
		"large number": {func(f *docform.Field) {
			f.Type, f.Check.Min, f.Places[0].W, f.Places[0].H = docform.TypeNumber, number(1e9), 0.05, 0.01
		}, true},
		"negative numbers": {func(f *docform.Field) {
			f.Type, f.Check.Min, f.Places[0].W, f.Places[0].H = docform.TypeNumber, number(-1e9), 0.05, 0.01
		}, false},
		"small signature": {func(f *docform.Field) { f.Type, f.Places[0].H = docform.TypeSignature, 0.001 }, false},
	} {
		t.Run(name, func(t *testing.T) {
			d := newDesk(t)
			form := d.ownForm(d.page)
			tc.change(&form.Fields[0])
			doc := d.create(CreateInput{Form: form, Signers: d.input("ann").Signers})
			err := d.service.Send(t.Context(), user1, doc.ID, Meta{})
			if !tc.refused {
				ok(t, err)
				return
			}
			fields := wantRefusal(t, err, 422, webutil.CodeFieldsInvalid)
			if len(fields) != 1 || !strings.Contains(fields["name"], "too small") {
				t.Errorf("fields = %q, want one text for the field", fields)
			}
			d.wantStatus(doc.ID, DocumentDraft)
		})
	}
}

// Nothing in the document would show that the signer has chosen the second option.
func TestSend_UnplacedOption(t *testing.T) {
	d := newDesk(t)
	form := d.ownForm(d.page)
	field := &form.Fields[0]
	field.Type, field.Options, field.Places[0].OptionID = docform.TypeRadio, []docform.Option{{ID: "a", Label: "A"}, {ID: "b", Label: "Blue"}}, "a"
	doc := d.create(CreateInput{Form: form, Signers: d.input("ann").Signers})

	fields := wantRefusal(t, d.service.Send(t.Context(), user1, doc.ID, Meta{}), 422, webutil.CodeFieldsInvalid)
	if !strings.Contains(fields["name"], `"Blue"`) {
		t.Errorf("fields = %q, want the option without a place", fields)
	}
}
