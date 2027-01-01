package export

import (
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxNameBytes keeps a folder with its id under the 255 bytes of a file name, and the whole path short
// enough for Windows in most folders.
const maxNameBytes = 100

// reserved are the names of devices in Windows, which no file can have, also with an extension.
var reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|conin\$|conout\$|(com|lpt)[0-9¹²³]) *$`)

// safeName makes one part of a path from a text of a person: without a separator, without what Windows
// refuses, and without characters that hide or turn the rest. It can be empty.
func safeName(text string) string {
	text = strings.Map(func(r rune) rune {
		switch {
		case r == utf8.RuneError, unicode.IsControl(r), unicode.Is(unicode.Cf, r), unicode.Is(unicode.Zl, r), unicode.Is(unicode.Zp, r):
			return -1
		case strings.ContainsRune(`<>:"/\|?*`, r):
			return '_'
		}
		return r
	}, text)
	for len(text) > maxNameBytes {
		_, size := utf8.DecodeLastRuneInString(text)
		text = text[:len(text)-size]
	}
	return strings.Trim(text, " .") // Windows drops them at the end, and ".." leaves the folder
}

// entryName is the name in the archive of what has the text and the id. The id tells equal texts apart.
func entryName(text, id, ext string) string {
	stem := safeName(text)
	if stem == "" {
		stem = "file"
	}
	name := stem + "_" + id + ext
	if device, _, _ := strings.Cut(name, "."); reserved.MatchString(device) {
		name = "_" + name
	}
	return name
}

// splitName takes the extension off a name that a signer gave to a file. An extension that is long or has
// strange characters is a part of the name.
func splitName(name string) (stem, ext string) {
	ext = path.Ext(name)
	if !extension.MatchString(ext) {
		return name, ""
	}
	return strings.TrimSuffix(name, ext), ext
}

var extension = regexp.MustCompile(`^\.[A-Za-z0-9]{1,10}$`)
