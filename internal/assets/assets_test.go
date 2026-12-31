package assets

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
)

func TestEmbedded_NoArial(t *testing.T) {
	var files []string
	err := fs.WalkDir(Embedded, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, p)
		}
		return err
	})
	if err != nil {
		t.Fatalf("walk embedded assets: %v", err)
	}

	for _, f := range files {
		if strings.Contains(strings.ToLower(f), "arial") {
			t.Errorf("proprietary font is still embedded: %s", f)
		}
	}
	for _, want := range []string{
		"fonts/LiberationSans-Regular.ttf",
		"fonts/LiberationSans-Bold.ttf",
		"fonts/LiberationSans-Italic.ttf",
		"fonts/LiberationSans-BoldItalic.ttf",
		"fonts/LICENSE-LiberationSans.txt",
		"fonts/GolosText-Regular.ttf",
		"fonts/GolosText-Medium.ttf",
		"fonts/OFL-GolosText.txt",
		"fonts/SofiaSansExtraCondensed-ExtraBold.ttf",
		"fonts/OFL-SofiaSansExtraCondensed.txt",
	} {
		if !slices.Contains(files, want) {
			t.Errorf("missing embedded asset %s, have %v", want, files)
		}
	}
}
