package pdfimport

import (
	"errors"
	"testing"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/docform"
	"github.com/shurco/gosign/internal/files"
	"github.com/shurco/gosign/pkg/pdf/testpdf"
)

// An attempt after a crash has the same key: it writes over the bytes that the first one has left, and
// whoever finds the document made stores nothing.
func TestImport_PagesOfOneKey(t *testing.T) {
	b := newBench(t)
	key, data := uuid.NewV4().String(), onePage("", testpdf.File{})
	free := func(pgx.Tx) (bool, error) { return false, nil }
	run := func(lock func(pgx.Tx) (bool, error), use func(pgx.Tx, []docform.Page, []docform.Field) error) error {
		_, err := b.importer.Pages(t.Context(), org, key, []Upload{upload(data), upload(data)}, 0, lock, use)
		return err
	}
	var ids []string
	keep := func(_ pgx.Tx, pages []docform.Page, _ []docform.Field) error {
		for _, page := range pages {
			ids = append(ids, page.FileID)
		}
		return nil
	}

	b.exec(`DELETE FROM file`) // the counts below are of this import, without the rows of the fixtures
	if err := run(free, keep); err != nil {
		t.Fatal(err)
	}
	_, rows, onDisk := b.stored()
	b.exec(`DELETE FROM file`) // bytes without rows are what a crash leaves
	if err := run(free, keep); err != nil {
		t.Fatal(err)
	}
	if _, again, disk := b.stored(); again != rows || disk != onDisk || len(ids) != 4 || ids[0] != ids[2] || ids[1] != ids[3] || ids[0] == ids[1] {
		t.Errorf("rows %d, files %d, ids %v, want %d and %d and the ids of the first attempt", again, disk, ids, rows, onDisk)
	}

	made := func(pgx.Tx) (bool, error) { return true, nil }
	if err := run(made, func(pgx.Tx, []docform.Page, []docform.Field) error { t.Error("use of a made document"); return nil }); err != nil {
		t.Fatal(err)
	}
	b.exec(`DELETE FROM file`)
	if err := run(free, func(pgx.Tx, []docform.Page, []docform.Field) error { return errors.New("refused") }); err == nil {
		t.Fatal("the refusal of use is lost")
	}
	if _, again, disk := b.stored(); again != 0 || disk != 0 {
		t.Errorf("after a refusal: %d rows, %d files, want none", again, disk)
	}
}

// The pages of the files of one document have the limits of one file.
func TestDocument_AddLimits(t *testing.T) {
	d := document{pages: make([]picturedPage, files.MaxPages), warnings: []string{"links_removed"}}
	if err := d.add(document{warnings: []string{"links_removed"}}); err != nil || len(d.warnings) != 1 {
		t.Fatalf("add nothing: %v, warnings %q", err, d.warnings)
	}
	if err := d.add(document{pages: make([]picturedPage, 1)}); !errors.Is(err, errTooManyPages) {
		t.Errorf("one page more: %v", err)
	}
	large := document{size: files.MaxPagesSize}
	if err := large.add(document{size: 1}); !errors.Is(err, errTooLarge) {
		t.Errorf("one byte more: %v", err)
	}
}
