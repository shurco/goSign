package docform

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/shurco/firmisto/pkg/pdf/testpdf"
)

type answers = map[string]any

var signedAt = time.Date(2026, 12, 31, 22, 30, 0, 0, time.UTC)

// accepted validates the answers of r1 and expects no errors.
func accepted(t *testing.T, form Form, own, others answers) answers {
	t.Helper()
	clean, errs := Validate(form, "r1", own, others, signedAt)
	require.Empty(t, errs)
	return clean
}

func required(field Field) Field {
	field.Required = true
	return field
}

func hideIf(id string) Rule {
	rule := showIf(id)
	rule.Action = ActionHide
	return rule
}

func TestValidate_RequiredHidden(t *testing.T) {
	form := testForm(placed("a", "r1", TypeText), required(placed("b", "r1", TypeText, hideIf("a"))))

	require.Equal(t, answers{"a": "yes"}, accepted(t, form, answers{"a": "yes"}, nil))
	require.Equal(t, answers{"a": "yes"}, accepted(t, form, answers{"a": "yes", "b": "written anyway"}, nil))

	_, errs := Validate(form, "r1", answers{"a": "no"}, nil, signedAt)
	require.Equal(t, map[string]string{"b": msgRequired}, errs, "visible again")
}

func TestValidate_Disabled(t *testing.T) {
	disable := showIf("a")
	disable.Action = ActionDisable
	form := testForm(placed("a", "r1", TypeText), required(placed("b", "r1", TypeText, disable)))

	require.Equal(t, answers{"a": "yes"}, accepted(t, form, answers{"a": "yes", "b": "written anyway"}, nil))
}

// A value written into a field that the signer cannot use must not hide a required one.
func TestValidate_DroppedAnswerRulesNothing(t *testing.T) {
	disable := showIf("lock")
	disable.Action = ActionDisable
	form := testForm(
		required(placed("need", "r1", TypeText, hideIf("flag"))),
		placed("flag", "r1", TypeText, disable),
		placed("lock", "r1", TypeText),
	)

	_, errs := Validate(form, "r1", answers{"lock": "yes", "flag": "yes"}, nil, signedAt)
	require.Equal(t, map[string]string{"need": msgRequired}, errs)
	require.Equal(t, answers{"lock": "", "flag": "yes"}, accepted(t, form, answers{"flag": "yes"}, nil), "flag can be used")
}

func TestValidate_RulesSeeStoredAnswer(t *testing.T) {
	ifEmpty := Rule{Action: ActionRequire, Match: MatchAll, When: []Condition{{FieldID: "a", Op: OpIsEmpty}}}
	form := testForm(placed("a", "r1", TypeText), placed("b", "r1", TypeText, ifEmpty))

	_, errs := Validate(form, "r1", answers{"a": " \n "}, nil, signedAt)
	require.Equal(t, map[string]string{"b": msgRequired}, errs)
}

func TestValidate_ForeignField(t *testing.T) {
	form := testForm(placed("mine", "r1", TypeText), placed("theirs", "r2", TypeText))

	clean := accepted(t, form, answers{"mine": "x", "theirs": "y", "unknown": "z", "theirs_signature_id": "SIG-0000AAAA"}, nil)
	require.Equal(t, answers{"mine": "x"}, clean)
}

func TestValidate_RulesSeeEarlierAnswers(t *testing.T) {
	form := testForm(placed("first", "r2", TypeText), required(placed("mine", "r1", TypeText, showIf("first"))))

	_, errs := Validate(form, "r1", nil, answers{"first": "yes"}, signedAt)
	require.Contains(t, errs, "mine")
	require.Empty(t, accepted(t, form, answers{"first": "yes"}, answers{"first": "no"}), "nobody changes the answer of another signer")
}

func TestValidate_ReadOnly(t *testing.T) {
	company := placed("company", "r1", TypeText)
	company.ReadOnly, company.Default = true, "Acme"
	date := placed("date", "r1", TypeDate)
	date.ReadOnly, date.Default = true, SigningDate
	empty := required(placed("empty", "r1", TypeText))
	empty.ReadOnly = true
	cells := placed("cells", "r1", TypeCells)
	cells.ReadOnly, cells.Default, cells.Places[0].Cells = true, "A1", 3
	form := testForm(company, date, empty, cells)

	for zone, day := range map[string]string{
		"": "2026-12-31", "Asia/Tokyo": "2027-01-01", "America/New_York": "2026-12-31", "No/Such": "2026-12-31",
	} {
		form.Timezone = zone
		clean := accepted(t, form, answers{"company": "Other", "date": "2000-01-01", "empty": "x"}, nil)
		require.Equal(t, answers{"company": "Acme", "date": day, "empty": "", "cells": "A1"}, clean, zone)
	}
}

func TestValidate_NoAnswer(t *testing.T) {
	form := testForm(placed("text", "r1", TypeText), placed("box", "r1", TypeCheckbox), placed("list", "r1", TypeMultiple))
	require.Equal(t, answers{"text": "", "box": false, "list": []any{}}, accepted(t, form, answers{"text": "  "}, nil))

	for i := range form.Fields {
		form.Fields[i].Required = true
	}
	_, errs := Validate(form, "r1", answers{"text": "  ", "box": false, "list": []any{}}, nil, signedAt)
	require.Equal(t, map[string]string{"text": msgRequired, "box": msgRequired, "list": msgRequired}, errs)
}

func TestValidate_Values(t *testing.T) {
	two, five := 2.0, 5.0
	field := func(kind string, change func(*Field)) Field {
		f := placed("f", "r1", kind)
		if change != nil {
			change(&f)
		}
		return f
	}
	number := field(TypeNumber, func(f *Field) { f.Check = Check{Min: &two, Max: &five} })
	length := field(TypeText, func(f *Field) { f.Check = Check{Min: &two, Max: &five} })
	pattern := field(TypeText, func(f *Field) { f.Check = Check{Pattern: "^[0-9]+$", Message: "Digits only"} })
	cells := field(TypeCells, func(f *Field) { f.Places[0].Cells = 3 })
	options := func(f *Field) { f.Options = []Option{{ID: "o1", Label: "A"}, {ID: "o2", Label: "B"}} }

	for name, tt := range map[string]struct {
		field Field
		value any
		ok    bool
	}{
		"number":               {number, "2.5", true},
		"number, lower limit":  {number, 2.0, true},
		"number too small":     {number, "1.9", false},
		"number too big":       {number, 5.1, false},
		"number of letters":    {number, "abc", false},
		"number NaN":           {number, "NaN", false},
		"number without end":   {field(TypeNumber, nil), "1e999", false},
		"number as a list":     {number, []any{"3"}, false},
		"number true":          {field(TypeNumber, nil), true, false},
		"text":                 {field(TypeText, nil), "anything", true},
		"text as a number":     {field(TypeText, nil), 5.0, false},
		"text as an object":    {field(TypeText, nil), answers{"a": "b"}, false},
		"length":               {length, "Köln!", true},
		"too short":            {length, "K", false},
		"too long":             {length, "Dresden", false},
		"pattern":              {pattern, "123", true},
		"pattern does not fit": {pattern, "12a", false},
		"phone":                {field(TypePhone, nil), "+49 30 1", true},
		"cells":                {cells, "A1Ü", true},
		"cells, two units":     {cells, "A😀", true}, // as the page counts them
		"cells not full":       {cells, "A1", false},
		"cells over":           {cells, "A123", false},
		"date":                 {field(TypeDate, nil), "2028-02-29", true},
		"no such date":         {field(TypeDate, nil), "2027-02-29", false},
		"date in other form":   {field(TypeDate, nil), "31.12.2026", false},
		"box":                  {field(TypeCheckbox, nil), true, true},
		"box with text":        {field(TypeCheckbox, nil), "yes", false},
		"radio":                {field(TypeRadio, options), "B", true},
		"radio, no such":       {field(TypeRadio, options), "C", false},
		"radio by id":          {field(TypeRadio, options), "o1", false},
		"select, no such":      {field(TypeSelect, options), "C", false},
		"multiple":             {field(TypeMultiple, options), []any{"A", "B"}, true},
		"multiple, no such":    {field(TypeMultiple, options), []any{"A", "C"}, false},
		"multiple as text":     {field(TypeMultiple, options), "A", false},
		"file":                 {field(TypeFile, nil), answers{"file_id": "f1", "name": "scan.pdf"}, true},
		"file by name only":    {field(TypeFile, nil), "scan.pdf", false}, // the file itself was lost
		"file without an id":   {field(TypeFile, nil), answers{"name": "scan.pdf"}, false},
		"unknown type":         {field("payment", nil), "x", false},
	} {
		t.Run(name, func(t *testing.T) {
			clean, errs := Validate(testForm(tt.field), "r1", answers{"f": tt.value}, nil, signedAt)
			if tt.ok {
				require.Empty(t, errs)
				require.Equal(t, answers{"f": tt.value}, clean)
				return
			}
			require.NotEmpty(t, errs["f"])
			require.Empty(t, clean)
		})
	}

	_, errs := Validate(testForm(pattern), "r1", answers{"f": "x"}, nil, signedAt)
	require.Equal(t, "Digits only", errs["f"], "the text of the author")
}

func dataURL(mime string, raw []byte) string {
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(raw)
}

func TestValidate_Images(t *testing.T) {
	picture := image.NewGray(image.Rect(0, 0, 4, 4))
	var pngFile, jpegFile, hugeFile bytes.Buffer
	require.NoError(t, png.Encode(&pngFile, picture))
	require.NoError(t, jpeg.Encode(&jpegFile, picture, nil))
	// 25 million pixels of one colour in a file of some kilobytes.
	require.NoError(t, png.Encode(&hugeFile, image.NewPaletted(image.Rect(0, 0, 5000, 5000), color.Palette{color.Black})))
	require.Less(t, hugeFile.Len(), maxImage)
	// Bytes after the end of the picture are not read by the decoder.
	atLimit := append(bytes.Clone(pngFile.Bytes()), make([]byte, maxImage-pngFile.Len())...)

	for name, tt := range map[string]struct {
		value any
		ok    bool
	}{
		"png":                {dataURL("image/png", pngFile.Bytes()), true},
		"jpeg":               {dataURL("image/jpeg", jpegFile.Bytes()), true},
		"1 MB":               {dataURL("image/png", atLimit), true},
		"over 1 MB":          {dataURL("image/png", append(atLimit, 0)), false},
		"too many pixels":    {dataURL("image/png", hugeFile.Bytes()), false},
		"cut off":            {dataURL("image/png", pngFile.Bytes()[:pngFile.Len()/2]), false},
		"jpeg named png":     {dataURL("image/png", jpegFile.Bytes()), false},
		"jpeg of many scans": {dataURL("image/jpeg", testpdf.ScannedJPEG(t, 1000)), false},
		"svg":                {dataURL("image/svg+xml", []byte("<svg/>")), false},
		"not base64":         {"data:image/png;base64,%%%", false},
		"without a data URL": {base64.StdEncoding.EncodeToString(pngFile.Bytes()), false},
		"address":            {"https://example.com/a.png", false},
		"number":             {5.0, false},
	} {
		t.Run(name, func(t *testing.T) {
			for _, kind := range []string{TypeSignature, TypeInitials, TypeStamp, TypeImage} {
				_, errs := Validate(testForm(placed("f", "r1", kind)), "r1", answers{"f": tt.value}, nil, signedAt)
				require.Equal(t, tt.ok, len(errs) == 0, "%s: %v", kind, errs)
			}
		})
	}
}

// Each picture is small enough, and all together keep the server busy.
func TestValidate_AllPixels(t *testing.T) {
	var file bytes.Buffer
	require.NoError(t, png.Encode(&file, image.NewPaletted(image.Rect(0, 0, 4096, 4096), color.Palette{color.Black})))
	var fields []Field
	own := answers{}
	for _, id := range []string{"1", "2", "3", "4", "5"} {
		fields = append(fields, placed(id, "r1", TypeImage))
		own[id] = dataURL("image/png", file.Bytes())
	}

	clean, errs := Validate(testForm(fields...), "r1", own, nil, signedAt)
	require.Len(t, clean, 4)
	require.Contains(t, errs, "5")
}

func TestValidate_SignatureID(t *testing.T) {
	var file bytes.Buffer
	require.NoError(t, png.Encode(&file, image.NewGray(image.Rect(0, 0, 1, 1))))
	picture := dataURL("image/png", file.Bytes())
	form := testForm(placed("s", "r1", TypeSignature), placed("t", "r1", TypeText))

	own := answers{"s": picture, "s_signature_id": "SIG-12AB34CD", "t": "x", "t_signature_id": "SIG-12AB34CD"}
	require.Equal(t, answers{"s": picture, "s_signature_id": "SIG-12AB34CD", "t": "x"}, accepted(t, form, own, nil))

	own["s_signature_id"] = "Signed by the director"
	require.NotContains(t, accepted(t, form, own, nil), "s_signature_id", "only a number is printed")
	require.NotContains(t, accepted(t, form, answers{"s_signature_id": "SIG-12AB34CD"}, nil), "s_signature_id", "no signature, no number")
}

func TestValidate_TotalSize(t *testing.T) {
	form := testForm(placed("t", "r1", TypeText))
	fits := strings.Repeat("a", maxAnswers-len(`{"t":""}`))

	accepted(t, form, answers{"t": fits}, nil)
	clean, errs := Validate(form, "r1", answers{"t": fits + "a"}, nil, signedAt)
	require.Empty(t, clean)
	require.Contains(t, errs, AllFields)
}
