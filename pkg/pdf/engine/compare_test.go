package engine_test

import (
	"testing"

	"github.com/shurco/firmisto/pkg/pdf/engine"
)

// A page that was written anew has every letter of the old one but those that were removed.
func TestSameLetters(t *testing.T) {
	for name, tc := range map[string]struct {
		before, after, removed string
		want                   bool
	}{
		"nothing but the tag is gone": {"a 1.5 {{x}}", "a 1.5\r\n", "{{x}}", true},
		"a lost point":                {"a 1.5 {{x}}", "a 15", "{{x}}", false},
		"the tag is still there":      {"a {{x}}", "a {{x}}", "{{x}}", false},
		"a letter more":               {"a {{x}}", "ab", "{{x}}", false},
	} {
		if got := engine.SameLetters(tc.before, tc.after, []rune(tc.removed)); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}
