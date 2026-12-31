package docform

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFixed(t *testing.T) {
	fixed := func(id, roleID string, value any, rules ...Rule) Field {
		field := placed(id, roleID, TypeText, rules...)
		field.ReadOnly, field.Default = true, value
		return field
	}
	disabled := showIf("switch")
	disabled.Action = ActionDisable
	date := fixed("date", "r1", SigningDate)
	date.Type = TypeDate
	form := testForm(
		placed("switch", "r1", TypeText),
		placed("answer", "r1", TypeText),
		fixed("price", "r1", "100"),
		fixed("later", "r2", "of the second"),
		fixed("shown", "r1", "note", showIf("switch")),
		fixed("off", "r1", "note", disabled),
		date,
	)
	with := func(more answers) answers {
		all := answers{"price": "100", "later": "of the second"}
		for id, value := range more {
			all[id] = value
		}
		return all
	}

	require.Equal(t, with(answers{"off": "note"}), Fixed(form, "r1", nil, nil, signedAt),
		"no answer, no signing date, and a hidden field has no value")
	require.Equal(t, with(answers{"shown": "note"}),
		Fixed(form, "r1", answers{"switch": "yes", "answer": "typed", "price": "1"}, nil, signedAt),
		"a draft shows and disables fields, its values are never taken")
	require.Equal(t, with(answers{"off": "note"}), Fixed(form, "r2", answers{"switch": "yes"}, nil, signedAt),
		"the draft decides only about the fields of its role")
	require.Equal(t, with(answers{"shown": "note"}), Fixed(form, "r2", nil, answers{"switch": "yes"}, signedAt),
		"rules see the answers of those who have signed")
}

// A rule of another role that looks at a value of the author of that role counts as at its signing.
func TestFixed_OtherRole(t *testing.T) {
	fixed := func(id string, value any, rules ...Rule) Field {
		field := placed(id, "r2", TypeText, rules...)
		field.ReadOnly, field.Default = true, value
		return field
	}
	hidden := showIf("flag")
	hidden.Action = ActionHide
	form := testForm(
		placed("own", "r1", TypeText),
		placed("chosen", "r2", TypeText),
		fixed("flag", "yes"),
		fixed("shown", "note", showIf("flag")),
		fixed("gone", "note", hidden),
		fixed("asked", "note", showIf("chosen")),
	)

	require.Equal(t, answers{"flag": "yes", "shown": "note"}, Fixed(form, "r1", nil, nil, signedAt))
	require.Equal(t, answers{"flag": "yes", "shown": "note", "asked": "note"},
		Fixed(form, "r1", nil, answers{"chosen": "yes"}, signedAt), "the other one has signed")
}
