package pdfimport

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/jpeg"
	"math"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/files"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
	"github.com/shurco/gosign/pkg/pdf/testpdf"
)

// pages returns the rows of the pages of the template.
func (b bench) pages(templateID string) []queries.File {
	b.t.Helper()

	var ids []string
	for _, p := range b.template(templateID).Content.Pages {
		ids = append(ids, p.FileID)
	}
	found, err := queries.NewFileQueries(b.pool).Pages(b.t.Context(), org, ids)
	if err != nil {
		b.t.Fatalf("pages: %v", err)
	}
	pages := make([]queries.File, len(ids))
	for i, id := range ids {
		pages[i] = found[id]
	}
	return pages
}

func TestImport_Atomic(t *testing.T) {
	b := newBench(t)
	// The store cannot add the row of a third page.
	b.exec(`CREATE FUNCTION fail_third_page() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN
			IF NEW.kind = 'page' AND (SELECT count(*) FROM file WHERE organization_id = NEW.organization_id AND kind = 'page') = 2 THEN
				RAISE EXCEPTION 'no third page';
			END IF;
			RETURN NEW;
		END $$`)
	b.exec(`CREATE TRIGGER fail_third_page BEFORE INSERT ON file FOR EACH ROW EXECUTE FUNCTION fail_third_page()`)
	templates, rows, onDisk := b.stored()

	_, err := b.importer.Create(t.Context(), org, newTemplate(), upload(testpdf.Build(letter, letter, letter)))
	if err == nil || !strings.Contains(err.Error(), "no third page") {
		t.Fatalf("error = %v, want the one of the third page", err)
	}
	if gotTemplates, gotRows, gotOnDisk := b.stored(); gotTemplates != templates || gotRows != rows || gotOnDisk != onDisk {
		t.Errorf("stored = %d templates, %d rows, %d files, want %d, %d, %d", gotTemplates, gotRows, gotOnDisk, templates, rows, onDisk)
	}
}

func TestImport_XrefStream(t *testing.T) {
	b := newBench(t)
	data := testpdf.File{XrefStream: true, Pages: []testpdf.Page{letter}}.Build()
	if !bytes.HasPrefix(data, []byte("%PDF-1.5")) {
		t.Fatalf("file = %.8q, want PDF 1.5", data)
	}

	template := b.create(data)

	stored, _, err := b.importer.store.Open(t.Context(), org, template.Content.Pages[0].FileID)
	if err != nil {
		t.Fatalf("open the page: %v", err)
	}
	if text := testpdf.Text(t, stored); !strings.Contains(text, "PAGE") {
		t.Errorf("text of the page = %q", text)
	}
}

func TestImport_Sizes(t *testing.T) {
	b := newBench(t)
	landscape := testpdf.Page{W: 792, H: 612}

	template := b.create(testpdf.Build(letter, landscape))

	pages := b.pages(template.ID)
	if len(pages) != 2 || len(template.Documents) != 2 {
		t.Fatalf("pages = %d, documents = %d, want 2", len(pages), len(template.Documents))
	}
	for i, want := range []testpdf.Page{letter, landscape} {
		if pages[i].Width != want.W || pages[i].Height != want.H || template.Content.Pages[i].Name != fmt.Sprintf("page_%d", i+1) {
			t.Errorf("page %d: %g x %g %q, want %g x %g", i+1, pages[i].Width, pages[i].Height, template.Content.Pages[i].Name, want.W, want.H)
		}
		preview := template.Documents[i].PreviewImages[0].Metadata
		if math.Abs(float64(preview.Width)-want.W*150/72) > 2 || math.Abs(float64(preview.Height)-want.H*150/72) > 2 {
			t.Errorf("page %d: preview = %d x %d, want 150 dpi", i+1, preview.Width, preview.Height)
		}
		thumb, err := queries.NewFileQueries(b.pool).Child(t.Context(), org, pages[i].ID, files.KindThumb)
		if err != nil || math.Abs(thumb.Width-200) > 10 || math.Abs(thumb.Width/thumb.Height-want.W/want.H) > 0.02 {
			t.Errorf("page %d: thumbnail = %g x %g, %v, want about 200 pixels wide", i+1, thumb.Width, thumb.Height, err)
		}
	}
}

// A large page has no large picture, and all pictures of a file have a limit together.
func TestImport_PictureLimits(t *testing.T) {
	b := newBench(t)

	// The largest page that the engine takes, and one that is narrow and as high.
	template := b.create(testpdf.Build(testpdf.Page{W: 14_400, H: 14_400}, testpdf.Page{W: 10, H: 14_400}))

	for n, page := range b.pages(template.ID) {
		for _, kind := range []string{files.KindPreview, files.KindThumb} {
			picture, err := queries.NewFileQueries(b.pool).Child(t.Context(), org, page.ID, kind)
			if err != nil || max(picture.Width, picture.Height) > pictureSide {
				t.Errorf("page %d, %s = %g x %g, %v, want at most %d a side", n+1, kind, picture.Width, picture.Height, err, pictureSide)
			}
		}
	}

	for _, page := range b.pages(template.ID) {
		child, err := queries.NewFileQueries(b.pool).Child(t.Context(), org, page.ID, files.KindPreview)
		if err != nil {
			t.Fatal(err)
		}
		stored, _, err := b.importer.store.Open(t.Context(), org, child.ID)
		if err != nil {
			t.Fatal(err)
		}
		// Every page got its own picture back from the disk.
		if size, err := jpeg.DecodeConfig(bytes.NewReader(stored)); err != nil || float64(size.Width) != child.Width || float64(size.Height) != child.Height {
			t.Errorf("picture = %+v, %v, want %g x %g", size, err, child.Width, child.Height)
		}
	}

	b.importer.picturesLimit = 1
	templates, rows, onDisk := b.stored()
	if _, err := b.importer.Create(t.Context(), org, newTemplate(), upload(testpdf.Build(letter))); !errors.Is(err, errTooLarge) {
		t.Errorf("error = %v, want %v", err, errTooLarge)
	}
	if gotTemplates, gotRows, gotOnDisk := b.stored(); gotTemplates != templates || gotRows != rows || gotOnDisk != onDisk {
		t.Errorf("stored = %d templates, %d rows, %d files, want nothing new", gotTemplates, gotRows, gotOnDisk)
	}
}

// Two people add pages at the same time through two servers, and both keep theirs.
func TestImport_AppendAtOnce(t *testing.T) {
	b := newBench(t)
	template := b.create(testpdf.Build(letter))
	second := *b.importer
	second.slot = make(chan struct{}, 1) // one server alone would not let both in

	// The lock holds both until they have done the work on their files.
	blocked, release := b.hold(template.ID)
	var wg sync.WaitGroup
	for _, importer := range []*Importer{b.importer, &second} {
		wg.Go(func() {
			if _, err := importer.Import(t.Context(), org, template.ID, upload(testpdf.Build(letter)), true); err != nil {
				t.Error(err)
			}
		})
	}
	blocked(2)
	release()
	wg.Wait()

	if got := b.template(template.ID).Content.Pages; len(got) != 3 || got[0] != template.Content.Pages[0] {
		t.Errorf("schema = %+v, want the first page and two more", got)
	}
}

// An import that ends in its transaction leaves no rows, no files and no pictures that waited.
func TestImport_Cancelled(t *testing.T) {
	b := newBench(t)
	template := b.create(testpdf.Build(letter))
	templates, rows, onDisk := b.stored()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	blocked, release := b.hold(template.ID)
	result := make(chan error, 1)
	go func() {
		_, err := b.importer.Import(ctx, org, template.ID, upload(testpdf.Build(letter, letter)), true)
		result <- err
	}()
	blocked(1)
	cancel()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want %v", err, context.Canceled)
	}
	release()
	if gotTemplates, gotRows, gotOnDisk := b.stored(); gotTemplates != templates || gotRows != rows || gotOnDisk != onDisk {
		t.Errorf("stored = %d templates, %d rows, %d files, want %d, %d, %d", gotTemplates, gotRows, gotOnDisk, templates, rows, onDisk)
	}
}

// The file and the pages of an import are in memory until its commit, so it keeps its turn until then.
func TestImport_KeepsItsTurn(t *testing.T) {
	b := newBench(t)
	template := b.create(testpdf.Build(letter))

	blocked, release := b.hold(template.ID)
	var wg sync.WaitGroup
	wg.Go(func() {
		if _, err := b.importer.Import(t.Context(), org, template.ID, upload(testpdf.Build(letter)), true); err != nil {
			t.Error(err)
		}
	})
	blocked(1) // in its transaction, after all work on the file
	if len(b.importer.slot) != 1 {
		t.Error("the import has given up its turn before its commit")
	}
	release()
	wg.Wait()

	if len(b.importer.slot) != 0 {
		t.Error("the import has ended and keeps its turn")
	}
}

// While an import runs, the next one does not start its work, and it gives up when its context ends.
func TestImport_WaitsForItsTurn(t *testing.T) {
	b := newBench(t)
	file := testpdf.Build(letter)

	// In a bubble of synctest, Wait returns when the goroutine can go on no more, without a sleep.
	synctest.Test(t, func(t *testing.T) {
		importer := *b.importer
		importer.slot, importer.line = make(chan struct{}, 1), make(chan struct{}, maxWaiting) // of the bubble
		done, err := importer.turn(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		defer done()
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()

		result := make(chan error, 1)
		go func() {
			_, err := importer.Create(ctx, org, newTemplate(), upload(file))
			result <- err
		}()
		synctest.Wait()
		select {
		case err := <-result:
			t.Fatalf("create = %v while another import runs, want it to wait", err)
		default:
		}

		cancel()
		if err := <-result; !errors.Is(err, context.Canceled) {
			t.Errorf("create = %v, want %v", err, context.Canceled)
		}
	})
}

// Only a few uploads wait, and not for ever. None of them has its file in memory.
func TestImport_Busy(t *testing.T) {
	b := newBench(t)
	unread := func() ([]byte, error) {
		t.Error("the file was read before its turn")
		return nil, nil
	}

	synctest.Test(t, func(t *testing.T) {
		importer := *b.importer
		importer.slot, importer.line = make(chan struct{}, 1), make(chan struct{}, maxWaiting) // of the bubble
		importer.slot <- struct{}{}
		create := func() error {
			_, err := importer.Create(t.Context(), org, newTemplate(), unread)
			return err
		}

		start, waiting := time.Now(), make(chan error, maxWaiting)
		for range maxWaiting {
			go func() { waiting <- create() }()
		}
		synctest.Wait()
		if err := create(); !errors.Is(err, ErrBusy) || time.Since(start) != 0 {
			t.Errorf("one more = %v after %v, want %v at once", err, time.Since(start), ErrBusy)
		}
		for range maxWaiting {
			if err := <-waiting; !errors.Is(err, ErrBusy) || time.Since(start) != maxWait {
				t.Errorf("waiting = %v after %v, want %v after %v", err, time.Since(start), ErrBusy, maxWait)
			}
		}
		if len(importer.line) != 0 {
			t.Error("a wait has ended and keeps its place")
		}
	})
}

func TestImport_TemplateLimit(t *testing.T) {
	b := newBench(t)
	template := b.create(testpdf.Build(letter))
	more := func(add bool) error {
		_, err := b.importer.Import(t.Context(), org, template.ID, upload(testpdf.Build(letter)), add)
		return err
	}
	refused := func(name, code string) {
		t.Helper()
		_, rows, onDisk := b.stored()
		if _, got, _ := answerOf(t, more(true)); got != code {
			t.Errorf("%s: code = %q, want %s", name, got, code)
		}
		if _, gotRows, gotOnDisk := b.stored(); gotRows != rows || gotOnDisk != onDisk {
			t.Errorf("%s: %d rows and %d files, want %d and %d", name, gotRows, gotOnDisk, rows, onDisk)
		}
	}

	// The pages of the template are already as large as all may be together.
	b.exec(`UPDATE file SET size = $2 WHERE id = $1`, template.Content.Pages[0].FileID, files.MaxPagesSize)
	refused("size", "pdf_too_large")

	full := template.Content
	full.Pages = slices.Repeat(full.Pages, files.MaxPages)
	if err := b.templates.SaveTemplateContent(t.Context(), org, b.pool, template.ID, full); err != nil {
		t.Fatal(err)
	}
	refused("pages", "pdf_too_many_pages")

	// New pages in the place of the old ones count alone.
	if err := more(false); err != nil {
		t.Fatalf("replace: %v", err)
	}
	if got := b.template(template.ID).Content.Pages; len(got) != 1 {
		t.Errorf("schema = %+v, want only the new page", got)
	}
}

func TestImport_ForeignTemplate(t *testing.T) {
	b := newBench(t)
	template := b.create(testpdf.Build(letter))

	// The file is not even read: a broken one gets the same answer.
	_, err := b.importer.Import(t.Context(), testutil.User2.OrganizationID, template.ID, upload([]byte("no PDF")), true)
	if !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("error = %v, want pgx.ErrNoRows", err)
	}
}
