package services

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/assets"
	"github.com/shurco/gosign/internal/docform"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
)

const fixtureTemplate = "00c95859-98ef-42cd-a801-2023b75a9431" // of the administrator, with three pages

// newFinishedDocument returns a builder and a completed document. The template has lost its pages
// after the document was sent.
func newFinishedDocument(t *testing.T) (builder *CompletedDocumentBuilder, document string) {
	t.Helper()

	pool := testutil.NewTestDB(t)
	template, err := (&queries.TemplateQueries{Pool: pool}).Template(t.Context(), testutil.AdminUser.OrganizationID, fixtureTemplate)
	if err != nil {
		t.Fatalf("read the template: %v", err)
	}
	document = uuid.NewString()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO document (id, organization_id, template_id, title, locale, status, snapshot, snapshot_sha256, sent_at, finished_at)
			VALUES ($1, $2, $3, 'Lease', 'en', 'completed', $4, '\x00', now(), now())`,
			[]any{document, testutil.AdminUser.OrganizationID, fixtureTemplate, docform.FromTemplate(template)}},
		{`INSERT INTO signer (document_id, role_id, position, name, delivery, status, "values", invited_at, signed_at)
			VALUES ($1, $2, 1, 'Signer', 'link', 'signed', '{"4a3955e5-72bc-4f54-8670-7f1b751c7faa": "Answer"}', now(), now())`,
			[]any{document, template.Submitters[0].ID}},
		{`UPDATE template SET archived_at = now(), schema = '[]', fields = '[]' WHERE id = $1`, []any{fixtureTemplate}},
	} {
		if _, err := pool.Exec(t.Context(), q.sql, q.args...); err != nil {
			t.Fatalf("prepare: %v", err)
		}
	}
	files, err := assets.EnsureOnDisk(t.TempDir())
	if err != nil {
		t.Fatalf("assets: %v", err)
	}
	pages := t.TempDir()
	for _, item := range template.Schema {
		id := item.AttachmentID
		data, err := os.ReadFile(filepath.Join("../../fixtures/files", testutil.AdminUser.OrganizationID, id[:2], id))
		if err == nil {
			err = errors.Join(os.Mkdir(filepath.Join(pages, id), 0o700), os.WriteFile(filepath.Join(pages, id, "0.pdf"), data, 0o600))
		}
		if err != nil {
			t.Fatalf("copy the page: %v", err)
		}
	}
	return &CompletedDocumentBuilder{Pool: pool, PagesDir: pages, SignedDir: t.TempDir(), AssetsDir: files.Dir}, document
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

// The pages and the fields are the ones that were sent.
func TestCompletedDocument_TemplateChanged(t *testing.T) {
	builder, document := newFinishedDocument(t)
	path, err := builder.EnsureCompletedPDF(t.Context(), document)
	assertPDF(t, path, err)
	if want := filepath.Join(builder.SignedDir, "document_"+document+".pdf"); path != want {
		t.Errorf("path = %s, want %s", path, want)
	}
}

func TestCompletedDocument_NotReady(t *testing.T) {
	builder, document := newFinishedDocument(t)
	if _, err := builder.Pool.Exec(t.Context(), `UPDATE document SET status = 'declined' WHERE id = $1`, document); err != nil {
		t.Fatal(err)
	}
	for name, id := range map[string]string{"declined": document, "unknown": uuid.NewString()} {
		if path, err := builder.EnsureCompletedPDF(t.Context(), id); !errors.Is(err, errFileNotReady) {
			t.Errorf("%s: %q, %v, want errFileNotReady", name, path, err)
		}
	}
	if files, err := os.ReadDir(builder.SignedDir); err != nil || len(files) != 0 {
		t.Errorf("files = %v, %v, want none", files, err)
	}
}

func TestShowSignature(t *testing.T) {
	form := docform.Form{Fields: []docform.Field{
		{ID: "name", Type: docform.TypeText, RoleID: "ann"},
		{ID: "of-bob", Type: docform.TypeSignature, RoleID: "bob"},
		{ID: "empty", Type: docform.TypeSignature, RoleID: "ann"},
		{ID: "stamp", Type: docform.TypeStamp, RoleID: "ann"},
	}}
	signer := completedSigner{roleID: "ann", answers: map[string]any{
		"name": "Ann", "of-bob": "picture of Bob", "empty": "", "stamp": "picture", "stamp_signature_id": "STMP-12AB34CD",
	}}
	signer.showSignature(form)
	if signer.SignatureValue != "picture" || signer.SignatureID != "STMP-12AB34CD" {
		t.Errorf("signature = %v %q, want the stamp of Ann", signer.SignatureValue, signer.SignatureID)
	}
}

// A crash or an older version may have left an empty file.
func TestCompletedDocument_EmptyFile(t *testing.T) {
	builder, document := newFinishedDocument(t)
	if err := os.WriteFile(builder.CompletedPDFPath(document), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	path, err := builder.EnsureCompletedPDF(t.Context(), document)
	assertPDF(t, path, err)
}

// Two people download the document for the first time at the same moment. The file of the faster build
// stays: its bytes may be on the way to a reader, and a finished document does not change.
func TestCompletedDocument_TwoBuilds(t *testing.T) {
	builder, document := newFinishedDocument(t)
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
	slow.Pool = pool

	done := make(chan error)
	go func() {
		_, err := slow.EnsureCompletedPDF(t.Context(), document)
		done <- err
	}()
	<-started // it has seen that there is no file

	path, err := builder.EnsureCompletedPDF(t.Context(), document)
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
}
