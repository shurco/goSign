package password

import (
	_ "embed"
	"strings"
)

// commonList are the passwords of 8 characters and more that are tried first, in lower case, one on a
// line. It comes from SecLists, see common.LICENSE.
//
//go:embed common.txt
var commonList string

var common = func() map[string]bool {
	set := map[string]bool{}
	for line := range strings.Lines(commonList) {
		set[strings.TrimRight(line, "\r\n")] = true
	}
	return set
}()

// IsCommon reports whether p is one of the passwords that everybody tries first, in any case.
func IsCommon(p string) bool {
	return common[strings.ToLower(p)]
}
