package docform

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// A request chooses the texts of a form and how much is wrong with it. Neither may set the size of the answer.
func TestProblems_Bounded(t *testing.T) {
	huge := strings.Repeat("я", 1<<20)

	named := placed("f", "r1", TypeRadio)
	named.Name, named.Places = huge, make([]Place, 10_000)

	words := placed("f", "r1", huge)
	words.Name = huge
	words.Check.Pattern = "(" + huge
	words.Rules = []Rule{{Action: huge, Match: huge, When: make([]Condition, 10_000)}}
	for i := range words.Rules[0].When {
		words.Rules[0].When[i] = Condition{FieldID: huge, Op: huge}
	}

	many := make([]Field, MaxFields)
	for i := range many {
		many[i] = placed(strconv.Itoa(i), "nobody", "payment")
	}

	role := testForm()
	role.Roles = []Role{{ID: huge, Name: huge}, {ID: huge, Name: huge}}

	for name, form := range map[string]Form{"name": testForm(named), "words": testForm(words), "fields": testForm(many...), "signers": role} {
		for check, problems := range map[string][]Problem{"send": form.Check(nil), "save": form.CheckShape()} {
			require.NotEmpty(t, problems, "%s, %s", name, check)
			require.LessOrEqual(t, len(problems), maxProblems, "%s, %s", name, check)
			for _, problem := range problems {
				require.Less(t, len(problem.Message), 1<<10, "%s, %s: %s", name, check, problem.Code)
			}
			// The id of a signer is in the answer as it came, once for each problem.
			if name != "signers" {
				raw, err := json.Marshal(problems)
				require.NoError(t, err)
				require.Less(t, len(raw), 64<<10, "%s, %s", name, check)
			}
		}
	}
}

// Nobody can choose an option without a text: an empty answer is no answer.
func TestCheck_EmptyOption(t *testing.T) {
	blank := placed("blank", "r1", TypeRadio)
	blank.Options = []Option{{ID: "o1", Label: "  "}}

	form := testForm(blank, placed("s", "r2", TypeSignature))

	require.Equal(t, []found{{ProblemNoOptions, "blank", ""}}, problemsOf(form, nil))
	require.Empty(t, form.CheckShape(), "an author has not finished it")
}
