package pdfimport

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
	"uuid"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
	"github.com/shurco/firmisto/pkg/pdf/testpdf"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

var (
	org    = testutil.User1.OrganizationID
	letter = testpdf.Page{W: 612, H: 792, Content: testpdf.Line(72, 700, "PAGE")}
)

// bench is an importer with its own database and folder.
type bench struct {
	t         *testing.T
	pool      *pgxpool.Pool
	dir       string // of the files
	importer  *Importer
	templates *queries.TemplateQueries
}

func newBench(t *testing.T) bench {
	t.Helper()

	pool, dir := testutil.NewTestDB(t), t.TempDir()
	store := files.New(pool, queries.NewSettingQueries(pool), dir, time.Now)
	return bench{t, pool, dir, New(pool, store, testpdf.Engine(t), make(chan struct{}, 1)), &queries.TemplateQueries{Pool: pool}}
}

func newTemplate() *models.Template {
	id := uuid.NewV4().String()
	return &models.Template{
		ID: id, Slug: id, Name: "Contract", Source: "pdf", Settings: &models.TemplateSettings{},
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
}

func upload(data []byte) Upload { return func() ([]byte, error) { return data, nil } }

// create imports the file into a new template and returns it.
func (b bench) create(data []byte) *queries.StoredTemplate {
	b.t.Helper()

	t := newTemplate()
	if _, err := b.importer.Create(b.t.Context(), org, t, upload(data)); err != nil {
		b.t.Fatalf("create: %v", err)
	}
	return b.template(t.ID)
}

func (b bench) template(id string) *queries.StoredTemplate {
	b.t.Helper()

	t, err := b.templates.Template(b.t.Context(), org, id)
	if err != nil {
		b.t.Fatalf("template: %v", err)
	}
	return t
}

func (b bench) exec(statement string, args ...any) {
	b.t.Helper()

	if _, err := b.pool.Exec(b.t.Context(), statement, args...); err != nil {
		b.t.Fatalf("exec: %v", err)
	}
}

// stored is the number of rows of templates and files, and of the files on the disk.
func (b bench) stored() (templates, rows, onDisk int) {
	b.t.Helper()

	err := b.pool.QueryRow(b.t.Context(), `SELECT (SELECT count(*) FROM template), (SELECT count(*) FROM file)`).Scan(&templates, &rows)
	if err != nil {
		b.t.Fatalf("count: %v", err)
	}
	err = filepath.WalkDir(b.dir, func(_ string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			onDisk++
		}
		return err
	})
	if err != nil {
		b.t.Fatalf("walk: %v", err)
	}
	return templates, rows, onDisk
}

// answerOf is what the server answers for the error: the status, the code and the data.
func answerOf(t *testing.T, err error) (int, string, map[string]any) {
	t.Helper()

	app := fiber.New(fiber.Config{ErrorHandler: webutil.ErrorHandler})
	app.Get("/", func(fiber.Ctx) error { return err })
	resp, testErr := app.Test(httptest.NewRequest(http.MethodGet, "/", nil))
	if testErr != nil {
		t.Fatalf("app.Test: %v", testErr)
	}
	var body struct {
		Code string         `json:"code"`
		Data map[string]any `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return resp.StatusCode, body.Code, body.Data
}

// hold locks the row of the template, so that an import stops in its write. blocked waits until that
// many statements wait for a lock, and release ends the lock of the test.
func (b bench) hold(templateID string) (blocked func(statements int), release func()) {
	b.t.Helper()

	tx, err := b.pool.Begin(b.t.Context())
	if err != nil {
		b.t.Fatal(err)
	}
	b.t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	if _, err := tx.Exec(b.t.Context(), `SELECT 1 FROM template WHERE id = $1 FOR UPDATE`, templateID); err != nil {
		b.t.Fatal(err)
	}
	blocked = func(statements int) {
		b.t.Helper()

		found := 0
		for deadline := time.Now().Add(time.Minute); found < statements && time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
			err := b.pool.QueryRow(b.t.Context(), `
				SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'
			`).Scan(&found)
			if err != nil {
				b.t.Fatal(err)
			}
		}
		if found < statements {
			b.t.Errorf("%d statements wait for the lock, want %d", found, statements)
		}
	}
	release = func() {
		b.t.Helper()

		if err := tx.Commit(b.t.Context()); err != nil {
			b.t.Fatal(err)
		}
	}
	return blocked, release
}
