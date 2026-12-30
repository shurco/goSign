package docform

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

// Documents keep this JSON for ever: a change here needs a new Version.
func TestForm_JSONShape(t *testing.T) {
	five := 5.0
	form := Form{
		Version: Version, Title: "Lease", Locale: "en", Timezone: "UTC",
		Roles: []Role{{ID: "r1", Name: "Tenant"}},
		Pages: []Page{{ID: "p1", FileID: "file1", Name: "Page", SHA256: "ab"}},
		Fields: []Field{{
			ID: "f1", Type: TypeText, RoleID: "r1", Name: "City",
			Translations: map[string]string{"fr": "Ville", "de": "Stadt"},
			Hint:         Hint{Title: "Where", Text: "Your city"},
			Required:     true, ReadOnly: true, Default: "Bonn",
			Options: []Option{{ID: "o1", Label: "A"}},
			Check:   Check{Kind: CheckLength, Min: &five, Pattern: "^B", Message: "No"},
			Look: Look{
				Format: "x", Size: 11, Color: "#000000", Style: "bold", Align: "left",
				Methods: []string{MethodDrawn}, ShowID: true, WithLogo: true, Reasons: []string{"ok"},
			},
			Rules:  []Rule{{Action: ActionShow, Match: MatchAll, When: []Condition{{FieldID: "f2", Op: OpEquals, Value: 1.0}}}},
			Places: []Place{{PageID: "p1", X: 0.1, Y: 0.2, W: 0.3, H: 0.4, OptionID: "o1", Cells: 6}},
		}, {}},
	}
	want := `{"version":1,"title":"Lease","locale":"en","timezone":"UTC",` +
		`"roles":[{"id":"r1","name":"Tenant"}],` +
		`"pages":[{"id":"p1","file_id":"file1","name":"Page","sha256":"ab"}],` +
		`"fields":[{"id":"f1","type":"text","role_id":"r1","name":"City","translations":{"de":"Stadt","fr":"Ville"},` +
		`"hint":{"title":"Where","text":"Your city"},"required":true,"read_only":true,"default":"Bonn",` +
		`"options":[{"id":"o1","label":"A"}],` +
		`"check":{"kind":"length","min":5,"max":null,"step":null,"pattern":"^B","message":"No"},` +
		`"look":{"format":"x","size":11,"color":"#000000","style":"bold","align":"left","methods":["drawn"],` +
		`"show_id":true,"with_logo":true,"reasons":["ok"]},` +
		`"rules":[{"action":"show","match":"all","when":[{"field_id":"f2","op":"equals","value":1}]}],` +
		`"places":[{"page_id":"p1","x":0.1,"y":0.2,"w":0.3,"h":0.4,"option_id":"o1","cells":6}]},` +
		`{"id":"","type":"","role_id":"","name":"","translations":{},"hint":{"title":"","text":""},` +
		`"required":false,"read_only":false,"default":null,"options":[],` +
		`"check":{"kind":"","min":null,"max":null,"step":null,"pattern":"","message":""},` +
		`"look":{"format":"","size":0,"color":"","style":"","align":"","methods":[],"show_id":false,"with_logo":false,"reasons":[]},` +
		`"rules":[],"places":[]}]}`

	got, err := json.Marshal(form)
	require.NoError(t, err)
	require.Equal(t, want, string(got))

	var back Form
	require.NoError(t, json.Unmarshal(got, &back))
	again, err := json.Marshal(back)
	require.NoError(t, err)
	require.Equal(t, want, string(again))
}
