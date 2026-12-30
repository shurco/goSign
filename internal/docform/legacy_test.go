package docform

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/shurco/gosign/internal/models"
)

// oldTemplate decodes fields as the old editor saves them.
func oldTemplate(t *testing.T, fields string) *models.Template {
	t.Helper()
	var template models.Template
	require.NoError(t, json.Unmarshal(fmt.Appendf(nil, `{
		"name": "Lease", "submitters": [{"id":"r1","name":"First Party"},{"id":"r2","name":"Second Party"}],
		"schema": [{"attachment_id":"p1","name":"page 1"},{"attachment_id":"p2","name":"page 2"}], "fields": [%s]}`, fields), &template))
	return &template
}

func TestFromTemplate_AllTypes(t *testing.T) {
	area := `"areas":[{"x":0.1,"y":0.2,"w":0.3,"h":0.1,"attachment_id":"p1","page":0}]`
	place := Place{PageID: "p1", X: 0.1, Y: 0.2, W: 0.3, H: 0.1}
	one, five, half := 1.0, 5.0, 0.5
	drawn := []string{MethodDrawn, MethodTyped, MethodUpload}

	tests := map[string]struct {
		old  string // without id, type and submitter_id
		want Field  // without ID, Type and RoleID; Places if not the one above
	}{
		TypeText: {
			`"name":"City","required":true,"title":"Where","description":"Your city","default_value":"Bonn",
			 "preferences":{"font_size":14,"font_type":"bold","align":"center","color":"#ff0000"},
			 "validation":{"pattern":"^B","message":"Starts with B"},"translations":{"de":"Stadt"},
			 "condition_groups":[{"logic":"AND","action":"show","conditions":[{"field_id":"f2","operator":"equals","value":"yes"}]},
			                     {"logic":"OR","action":"hide","conditions":[{"field_id":"f2","operator":"is_empty","value":""}]}],` + area,
			Field{
				Name: "City", Required: true, Hint: Hint{Title: "Where", Text: "Your city"}, Default: "Bonn",
				Translations: map[string]string{"de": "Stadt"},
				Check:        Check{Kind: CheckPattern, Pattern: "^B", Message: "Starts with B"},
				Look:         Look{Size: 14, Style: "bold", Align: "center", Color: "#ff0000"},
				Rules: []Rule{
					{Action: ActionShow, Match: MatchAll, When: []Condition{{FieldID: "f2", Op: OpEquals, Value: "yes"}}},
					{Action: ActionHide, Match: MatchAny, When: []Condition{{FieldID: "f2", Op: OpIsEmpty, Value: ""}}},
				},
			},
		},
		TypeNumber: {
			`"name":"","required":true,"readonly":true,"default_value":" 3 ","preferences":{"format":"usd"},"validation":{"min":1,"max":5,"step":"0.5"},` + area,
			Field{Required: true, ReadOnly: true, Default: "3", Look: Look{Format: "usd"}, Check: Check{Kind: CheckNumber, Min: &one, Max: &five, Step: &half}},
		},
		TypeSignature: {
			`"name":"","required":true,"preferences":{"format":"drawn_or_typed","with_signature_id":true,"reasons":["I agree"]},` + area,
			Field{Required: true, Look: Look{Methods: []string{MethodDrawn, MethodTyped}, ShowID: true, Reasons: []string{"I agree"}}},
		},
		TypeInitials: {`"name":"","required":true,"preferences":{},` + area, Field{Required: true, Look: Look{Methods: drawn}}},
		TypeDate: {
			`"name":"","required":true,"readonly":true,"default_value":"{{date}}","preferences":{"format":"DD.MM.YYYY"},` + area,
			Field{Required: true, ReadOnly: true, Default: SigningDate, Look: Look{Format: "DD.MM.YYYY"}},
		},
		TypeImage: {`"name":"","required":true,"preferences":{},` + area, Field{Required: true}},
		// A click on the palette adds a file field without a place.
		TypeFile:     {`"name":"","required":true,"preferences":{},"areas":[]`, Field{Required: true, Places: []Place{}}},
		TypeCheckbox: {`"name":"","required":false,"default_value":true,"preferences":{},` + area, Field{Default: true}},
		TypeRadio: {
			`"name":"","required":true,"default_value":"Yes","options":[{"id":"o1","value":"Yes"},{"id":"o2","value":""}],"preferences":{},
			 "areas":[{"x":0.1,"y":0.2,"w":0.3,"h":0.1,"attachment_id":"p2","page":0,"option_id":"o1"}]`,
			Field{
				Required: true, Default: "Yes", Options: []Option{{ID: "o1", Label: "Yes"}, {ID: "o2", Label: "Option 2"}},
				Places: []Place{{PageID: "p2", X: 0.1, Y: 0.2, W: 0.3, H: 0.1, OptionID: "o1"}},
			},
		},
		TypeSelect: {
			`"name":"","required":true,"options":[{"id":"o1","value":"A"}],"preferences":{"font_size":9},` + area,
			Field{Required: true, Options: []Option{{ID: "o1", Label: "A"}}, Look: Look{Size: 9}},
		},
		TypeMultiple: {
			`"name":"","required":true,"default_value":"A","options":[{"id":"o1","value":"A"}],"preferences":{},` + area,
			Field{Required: true, Default: []any{"A"}, Options: []Option{{ID: "o1", Label: "A"}}},
		},
		TypeCells: {
			`"name":"","required":true,"preferences":{},"validation":{"min":1},
			 "areas":[{"x":0.1,"y":0.2,"w":0.3,"h":0.1,"attachment_id":"p1","page":0,"cell_w":0.05,"cell_count":8}]`,
			Field{
				Required: true, // the limit was one of a number
				Places:   []Place{{PageID: "p1", X: 0.1, Y: 0.2, W: 0.3, H: 0.1, Cells: 8}},
			},
		},
		TypeStamp: {
			`"name":"","required":true,"readonly":false,"preferences":{"with_logo":true,"with_signature_id":true},` + area,
			Field{Required: true, Look: Look{Methods: []string{MethodUpload}, WithLogo: true, ShowID: true}},
		},
		TypePhone: {`"name":"","required":true,"preferences":{},` + area, Field{Required: true}},
	}
	require.Len(t, tests, len(types))

	for kind, tt := range tests {
		t.Run(kind, func(t *testing.T) {
			want := tt.want
			want.ID, want.Type, want.RoleID = "f1", kind, "r1"
			switch {
			case want.Places == nil:
				want.Places = []Place{place}
			case len(want.Places) == 0:
				want.Places = nil
			}
			form := FromTemplate(oldTemplate(t, fmt.Sprintf(`{"id":"f1","type":%q,"submitter_id":"r1",%s}`, kind, tt.old)))

			require.Equal(t, Form{
				Version: 1, Title: "Lease",
				Roles:  []Role{{ID: "r1", Name: "First Party"}, {ID: "r2", Name: "Second Party"}},
				Pages:  []Page{{ID: "p1", FileID: "p1", Name: "page 1"}, {ID: "p2", FileID: "p2", Name: "page 2"}},
				Fields: []Field{want},
			}, form)
			require.Equal(t, form, FromTemplate(ToTemplate(form)), "there and back")
		})
	}
}

func TestFromTemplate_OldForms(t *testing.T) {
	form := FromTemplate(oldTemplate(t, `
		{"id":"twice","type":"text","submitter_id":"r1","areas":[]},
		{"id":"multi","type":"multi_select","submitter_id":"r1","options":["A","B"],"validation":"^A"},
		{"id":"twice","type":"text","submitter_id":"r1","label":"Shown","name":"Hidden","areas":[{"attachment_id":"p1","x":0,"y":0,"w":1,"z":0.5}]},
		{"id":"pay","type":"payment","submitter_id":"r2","preferences":{"price":5}},
		{"id":"pdf","type":"text","name":"form field of an uploaded PDF"},
		{"id":"gone","type":"text","submitter_id":"removed"}`))

	var ids []string
	for _, field := range form.Fields {
		ids = append(ids, field.ID)
	}
	require.Equal(t, []string{"twice", "multi", "pay"}, ids, "one field per id, none without a signer")
	require.Equal(t, "Shown", form.Fields[0].Name)
	require.Equal(t, []Place{{PageID: "p1", W: 1, H: 0.5}}, form.Fields[0].Places)
	require.Equal(t, TypeMultiple, form.Fields[1].Type)
	require.Equal(t, "B", form.Fields[1].Options[1].Label)
	require.Equal(t, "^A", form.Fields[1].Check.Pattern)
	require.Equal(t, "payment", form.Fields[2].Type, "Check has to see it")
}

// The old editor keeps the settings of the type that a field had before.
func TestFromTemplate_StaleSettings(t *testing.T) {
	form := FromTemplate(oldTemplate(t, `
		{"id":"text","type":"text","submitter_id":"r1","validation":{"min":5,"max":9,"pattern":"^A"}},
		{"id":"sign","type":"signature","submitter_id":"r1","preferences":{"format":"DD/MM/YYYY"}}`))

	require.Equal(t, Check{Kind: CheckPattern, Pattern: "^A"}, form.Fields[0].Check)
	require.Equal(t, []string{MethodDrawn, MethodTyped, MethodUpload}, form.Fields[1].Look.Methods)
}

// The answer is the label as the author has typed it, and so is the default.
func TestFromTemplate_SpacesInLabels(t *testing.T) {
	for _, kind := range []string{TypeRadio, TypeSelect} {
		field := FromTemplate(oldTemplate(t, fmt.Sprintf(
			`{"id":"f","type":%q,"submitter_id":"r1","default_value":"Yes ","options":[{"id":"o1","value":"Yes "}]}`, kind))).Fields[0]
		require.Equal(t, "Yes ", field.Default)
		require.Equal(t, "Yes ", field.Options[0].Label)
	}
}

func TestFromTemplate_CellCount(t *testing.T) {
	for want, area := range map[int]string{
		8: `"w":0.4,"cell_w":0.05,"cell_count":8`,
		7: `"w":0.4,"cell_w":0.05`, // 7 cells and a quarter fit, 8 do not
		1: `"w":0.01,"cell_w":0.05`,
		6: `"w":0.4`,
	} {
		form := FromTemplate(oldTemplate(t, `{"id":"c","type":"cells","submitter_id":"r1","areas":[{"attachment_id":"p1",`+area+`}]}`))
		require.Equal(t, want, form.Fields[0].Places[0].Cells, area)
	}
}

// The old editor draws cells of cell_w and the PDF prints at that pitch.
func TestFromTemplate_CellPitch(t *testing.T) {
	for want, area := range map[float64]string{
		0.35: `"w":0.4,"cell_w":0.05`, // 7 cells and a rest without borders
		0.15: `"w":0.17,"cell_w":0.05,"cell_count":3`,
		0.1:  `"w":0.1,"cell_w":0.05,"cell_count":3`, // never wider than the area
		0.4:  `"w":0.4,"cell_count":3`,
	} {
		form := FromTemplate(oldTemplate(t, `{"id":"c","type":"cells","submitter_id":"r1","areas":[{"attachment_id":"p1",`+area+`}]}`))
		require.InDelta(t, want, form.Fields[0].Places[0].W, 1e-9, area)
		require.Equal(t, form, FromTemplate(ToTemplate(form)), area)
	}
}

func TestToTemplate(t *testing.T) {
	form := testForm(placed("s", "r2", TypeSignature))
	form.Pages = []Page{{ID: "p1", FileID: "file1", Name: "page 1"}}
	template := ToTemplate(form)

	require.Equal(t, []models.Schema{{AttachmentID: "file1", Name: "page 1"}}, template.Schema)
	require.Equal(t, "file1", template.Fields[0].Areas[0].AttachmentID)
	require.Equal(t, "r2", template.Fields[0].SubmitterID)
	require.Equal(t, 1, template.Submitters[1].Order)

	// The page replaces its own empty lists by those of the answer: null breaks it.
	empty, err := json.Marshal(ToTemplate(Form{}))
	require.NoError(t, err)
	for _, key := range []string{"submitters", "fields", "schema", "documents"} {
		require.Contains(t, string(empty), `"`+key+`":[]`)
	}
}
