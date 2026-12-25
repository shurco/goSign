package services

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/assets"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
)

// newFinishedDocument returns a builder and a document that everybody has signed. It is an old one:
// it belongs to another organization than its template, which is archived.
func newFinishedDocument(t *testing.T) (builder *CompletedDocumentBuilder, document string) {
	t.Helper()

	const template = "00c95859-98ef-42cd-a801-2023b75a9431" // of the administrator
	pool := testutil.NewTestDB(t)
	document = uuid.NewString()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO submission (id, template_id, organization_id, slug, source, submitters_order, preferences)
			VALUES ($1, $2, $3, gen_random_uuid(), 'api', '0', '{"public_base_url":"https://example.com"}')`,
			[]any{document, template, testutil.User1.OrganizationID}},
		{`INSERT INTO submitter (submission_id, name, slug, status, completed_at)
			VALUES ($1, 'Signer', gen_random_uuid(), 'completed', now())`, []any{document}},
		{`UPDATE template SET archived_at = now() WHERE id = $1`, []any{template}},
	} {
		if _, err := pool.Exec(t.Context(), q.sql, q.args...); err != nil {
			t.Fatalf("prepare: %v", err)
		}
	}
	files, err := assets.EnsureOnDisk(t.TempDir())
	if err != nil {
		t.Fatalf("assets: %v", err)
	}
	return &CompletedDocumentBuilder{
		Pool: pool, TemplateQueries: &queries.TemplateQueries{Pool: pool},
		PagesDir: "../../fixtures/pages", SignedDir: t.TempDir(), AssetsDir: files.Dir,
	}, document
}

// finishedFiles are the files that the builder makes of a document.
var finishedFiles = map[string]func(b *CompletedDocumentBuilder, ctx context.Context, document string) (string, error){
	"document":    (*CompletedDocumentBuilder).EnsureCompletedPDF,
	"certificate": (*CompletedDocumentBuilder).EnsureCertificatePDF,
}

func assertPDF(t *testing.T, path string, err error) {
	t.Helper()

	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if data, err := os.ReadFile(path); err != nil || !bytes.HasPrefix(data, []byte("%PDF")) {
		t.Fatalf("%d bytes, %v, want a PDF", len(data), err)
	}
}

// An old document still has to give its files.
func TestCompletedDocument_ForeignTemplate(t *testing.T) {
	builder, document := newFinishedDocument(t)
	for name, build := range finishedFiles {
		t.Run(name, func(t *testing.T) {
			path, err := build(builder, t.Context(), document)
			assertPDF(t, path, err)
		})
	}
}

// A crash or an older version may have left an empty file.
func TestCompletedDocument_EmptyFile(t *testing.T) {
	builder, document := newFinishedDocument(t)
	for name, build := range finishedFiles {
		t.Run(name, func(t *testing.T) {
			path := map[string]string{"document": builder.CompletedPDFPath(document), "certificate": builder.CertificatePDFPath(document)}[name]
			if err := os.WriteFile(path, nil, 0o644); err != nil {
				t.Fatal(err)
			}
			path, err := build(builder, t.Context(), document)
			assertPDF(t, path, err)
		})
	}
}

// The last signature builds the file in the background, while the signer already downloads it.
// The file of the faster build stays: its bytes may be on the way to a reader, and a finished
// document does not change.
func TestCompletedDocument_TwoBuilds(t *testing.T) {
	builder, document := newFinishedDocument(t)
	for name, build := range finishedFiles {
		t.Run(name, func(t *testing.T) {
			started, release := make(chan struct{}, 100), make(chan struct{})
			config := builder.Pool.Config()
			config.PrepareConn = func(context.Context, *pgx.Conn) (bool, error) {
				started <- struct{}{}
				<-release
				return true, nil
			}
			pool, err := pgxpool.NewWithConfig(t.Context(), config)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			slow := *builder
			slow.Pool, slow.TemplateQueries = pool, &queries.TemplateQueries{Pool: pool}

			done := make(chan error)
			go func() {
				_, err := build(&slow, t.Context(), document)
				done <- err
			}()
			<-started // it has seen that there is no file

			path, err := build(builder, t.Context(), document)
			assertPDF(t, path, err)
			read, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			close(release)
			if err := <-done; err != nil {
				t.Fatalf("slow build: %v", err)
			}

			assertPDF(t, path, nil)
			now, err := os.Stat(path)
			if err != nil || !os.SameFile(read, now) || !now.ModTime().Equal(read.ModTime()) {
				t.Errorf("the second build changed the finished file, %v", err)
			}
			if left, err := filepath.Glob(filepath.Join(builder.SignedDir, ".*")); err != nil || len(left) != 0 {
				t.Errorf("temporary files = %v, %v, want none", left, err)
			}
		})
	}
}

func TestResolveReadonlyDefaults(t *testing.T) {
	completedAt := time.Date(2026, 7, 28, 12, 0, 0, 0, time.UTC)

	fields := []models.Field{
		{ID: "f-date", Type: models.FieldTypeDate, Readonly: true, DefaultValue: "{{date}}"},
		{ID: "f-text", Type: models.FieldTypeText, Readonly: true, DefaultValue: "Company Inc."},
		{ID: "f-editable", Type: models.FieldTypeText, Readonly: false, DefaultValue: "ignored"},
		{ID: "f-filled", Type: models.FieldTypeText, Readonly: true, DefaultValue: "default"},
		{ID: "f-no-default", Type: models.FieldTypeText, Readonly: true},
	}
	values := map[string]any{
		"f-filled": "user value",
	}

	resolveReadonlyDefaults(fields, values, &completedAt)

	if got := values["f-date"]; got != "2026-07-28" {
		t.Errorf("expected {{date}} resolved to 2026-07-28, got %v", got)
	}
	if got := values["f-text"]; got != "Company Inc." {
		t.Errorf("expected readonly text default, got %v", got)
	}
	if _, ok := values["f-editable"]; ok {
		t.Error("non-readonly field must not be auto-filled")
	}
	if got := values["f-filled"]; got != "user value" {
		t.Errorf("existing value must not be overwritten, got %v", got)
	}
	if _, ok := values["f-no-default"]; ok {
		t.Error("readonly field without default must stay empty")
	}
}
