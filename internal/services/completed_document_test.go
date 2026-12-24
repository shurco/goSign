package services

import (
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/assets"
	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
)

// An old document can belong to another organization than its template, which may be archived.
// It still has to give the finished PDF.
func TestCompletedDocument_ForeignTemplate(t *testing.T) {
	const template = "00c95859-98ef-42cd-a801-2023b75a9431" // of the administrator
	pool := testutil.NewTestDB(t)
	document := uuid.NewString()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO submission (id, template_id, organization_id, slug, source, submitters_order, preferences)
			VALUES ($1, $2, $3, gen_random_uuid(), 'api', '0', '{"public_base_url":"https://example.com"}')`,
			[]any{document, template, testutil.User1.AccountID}},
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
	builder := &CompletedDocumentBuilder{
		Pool: pool, TemplateQueries: &queries.TemplateQueries{Pool: pool},
		PagesDir: "../../fixtures/pages", SignedDir: t.TempDir(), AssetsDir: files.Dir,
	}

	for name, build := range map[string]func() (string, error){
		"document":    func() (string, error) { return builder.EnsureCompletedPDF(t.Context(), document) },
		"certificate": func() (string, error) { return builder.EnsureCertificatePDF(t.Context(), document) },
	} {
		path, err := build()
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if info, err := os.Stat(path); err != nil || info.Size() == 0 {
			t.Errorf("%s: %v, want a file", name, err)
		}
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
