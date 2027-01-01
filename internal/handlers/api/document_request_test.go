package api

import (
	"strings"
	"testing"
)

// Only the content of the files may take a request over the limit of a form.
func TestCheckDocumentBody(t *testing.T) {
	large := strings.Repeat("A", 5<<20)
	for name, tc := range map[string]struct {
		body string
		fits bool
	}{
		"a large file":      {`{"name":"x","files":[{"content_base64":"` + large + `"}]}`, true},
		"a large name":      {`{"name":"` + large + `"}`, false},
		"the key elsewhere": {`{"metadata":{"content_base64":"` + large + `"}}`, false},
		"many small things": {`{"fields":[` + strings.Repeat(`{},`, 2<<20) + `{}]}`, false},
		"cut short":         {`{"files":[{"content_base64":"` + large, false},
	} {
		if err := checkDocumentBody([]byte(tc.body)); (err == nil) != tc.fits {
			t.Errorf("%s: %v, want fits = %t", name, err, tc.fits)
		}
	}
}
