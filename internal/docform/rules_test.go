package docform

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// The browser runs the same file in useConditions.svelte.test.ts.
func TestStates_SharedCases(t *testing.T) {
	raw, err := os.ReadFile("../../fixtures/conditions.json")
	require.NoError(t, err)
	var cases []struct {
		Name     string         `json:"name"`
		Required bool           `json:"required"`
		Rules    []Rule         `json:"rules"`
		Fields   []Field        `json:"fields"` // after the target, so the order of the list does not help
		Values   map[string]any `json:"values"`
		State    struct {
			Visible  bool `json:"visible"`
			Required bool `json:"required"`
			Disabled bool `json:"disabled"`
		} `json:"state"`
	}
	require.NoError(t, json.Unmarshal(raw, &cases))
	require.NotEmpty(t, cases)

	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			target := Field{ID: "target", Required: c.Required, Rules: c.Rules}
			form := Form{Fields: append([]Field{target}, c.Fields...)}
			require.Equal(t, State(c.State), States(form, c.Values)["target"])
		})
	}
}
