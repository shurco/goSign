package testutil

import (
	"bytes"
	"crypto/sha256"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

// Every row of a file of the fixtures tells the truth about its bytes.
func TestFixtures_MatchFiles(t *testing.T) {
	pool := NewTestDB(t)
	dir := t.TempDir()
	UseFixtureFiles(t, dir)

	rows, err := pool.Query(t.Context(), `SELECT id::text, kind, backend, storage_key, sha256, size, width, height FROM file`)
	if err != nil {
		t.Fatalf("read the files: %v", err)
	}
	defer rows.Close()

	found := map[string]int{}
	for rows.Next() {
		var (
			id, kind, backend, key string
			sum                    []byte
			size                   int64
			width, height          float64
		)
		if err := rows.Scan(&id, &kind, &backend, &key, &sum, &size, &width, &height); err != nil {
			t.Fatalf("read a file: %v", err)
		}
		found[kind]++
		data, err := os.ReadFile(filepath.Join(dir, "lc_files", filepath.FromSlash(key)))
		if err != nil {
			t.Errorf("%s %s: %v", kind, id, err)
			continue
		}
		if got := sha256.Sum256(data); backend != "local" || int64(len(data)) != size || !bytes.Equal(got[:], sum) {
			t.Errorf("%s %s: %s, %d bytes with the hash %x, the file has %d with %x", kind, id, backend, size, sum, len(data), got)
		}
		switch kind {
		case "page": // points
			if box := []byte("/MediaBox [0 0 595 842]"); !bytes.Contains(data, box) || width != 595 || height != 842 {
				t.Errorf("%s %s: %gx%g, want the page of 595x842", kind, id, width, height)
			}
		default: // pixels
			picture, err := jpeg.DecodeConfig(bytes.NewReader(data))
			if err != nil || float64(picture.Width) != width || float64(picture.Height) != height {
				t.Errorf("%s %s: %gx%g, the picture is %dx%d, %v", kind, id, width, height, picture.Width, picture.Height, err)
			}
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read the files: %v", err)
	}
	if found["page"] != 3 || found["preview"] != 3 || found["thumb"] != 3 {
		t.Errorf("files = %v, want 3 pages with their previews and thumbnails", found)
	}
}
