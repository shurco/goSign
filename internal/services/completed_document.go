package services

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/docform"
	"github.com/shurco/gosign/pkg/pdf"
	"github.com/shurco/gosign/pkg/utils/webutil"
)

var errFileNotReady = webutil.NewError(fiber.StatusConflict, webutil.CodeFileNotReady, "The document is not completed yet: the file comes after the last signature")

// CompletedDocumentBuilder builds the PDF of a completed document and keeps it as a file:
//   - the pages are in PagesDir: lc_pages/{file_id}/0.pdf
//   - the finished PDF goes to SignedDir: lc_signed/document_{document_id}.pdf
type CompletedDocumentBuilder struct {
	Pool      *pgxpool.Pool
	PagesDir  string
	SignedDir string
	AssetsDir string
}

// CompletedPDFPath is where the finished PDF is. The id must have the form that the database gives it.
func (b *CompletedDocumentBuilder) CompletedPDFPath(documentID string) string {
	return filepath.Join(b.SignedDir, "document_"+documentID+".pdf")
}

// completedDocument is what the PDF shows. The form is the one that was sent, so a later change of
// the template changes nothing.
type completedDocument struct {
	title      string
	finishedAt time.Time
	form       docform.Form
	signers    []completedSigner
}

type completedSigner struct {
	pdf.SignatureCertificateSigner
	roleID  string
	answers map[string]any
}

// load gives errFileNotReady if there is no completed document with this id.
func (b *CompletedDocumentBuilder) load(ctx context.Context, documentID string) (*completedDocument, error) {
	var d completedDocument
	err := b.Pool.QueryRow(ctx, `SELECT title, finished_at, snapshot FROM document WHERE id = $1 AND status = 'completed'`, documentID).
		Scan(&d.title, &d.finishedAt, &d.form)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errFileNotReady
	}
	if err != nil {
		return nil, fmt.Errorf("load the document: %w", err)
	}

	rows, err := b.Pool.Query(ctx, `
		SELECT role_id, "values", name, email, ip, location,
			invited_at AT TIME ZONE 'UTC', opened_at AT TIME ZONE 'UTC', signed_at AT TIME ZONE 'UTC'
		FROM signer WHERE document_id = $1 ORDER BY position, role_id
	`, documentID)
	if err != nil {
		return nil, fmt.Errorf("load the signers: %w", err)
	}
	d.signers, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (s completedSigner, err error) {
		err = row.Scan(&s.roleID, &s.answers, &s.Name, &s.Email, &s.IP, &s.Location, &s.SentAt, &s.OpenedAt, &s.CompletedAt)
		return s, err
	})
	if err != nil {
		return nil, fmt.Errorf("load the signers: %w", err)
	}
	return &d, nil
}

// showSignature puts the first picture that the signer has given on the page of signatures.
func (s *completedSigner) showSignature(form docform.Form) {
	for _, field := range form.Fields {
		switch field.Type {
		case docform.TypeSignature, docform.TypeInitials, docform.TypeStamp, docform.TypeImage:
			if picture, _ := s.answers[field.ID].(string); picture != "" && field.RoleID == s.roleID {
				s.SignatureValue = picture
				s.SignatureID, _ = s.answers[field.ID+"_signature_id"].(string)
				return
			}
		}
	}
}

// isBuilt reports whether the file is there. An empty one is left from an interrupted build.
func isBuilt(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Size() > 0
}

// writeWhole puts a complete file in its place at once. Two downloads can build the same file at
// the same moment: nobody may see it half written, and the first finished file stays, because its
// bytes may be on the way to a reader.
func writeWhole(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".build-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(file.Name()) }()

	_, err = file.Write(data)
	if err := errors.Join(err, file.Chmod(0o644), file.Close()); err != nil {
		return err
	}
	if err := os.Link(file.Name(), path); err == nil || isBuilt(path) {
		return nil
	}
	// An empty file is in the way, or the file system has no hard links.
	return os.Rename(file.Name(), path)
}

// EnsureCompletedPDF returns the path of the PDF of a completed document and builds it if it is not
// there yet. Of any other document the error is a 409. The caller checks who may have it.
func (b *CompletedDocumentBuilder) EnsureCompletedPDF(ctx context.Context, documentID string) (string, error) {
	outPath := b.CompletedPDFPath(documentID)
	if isBuilt(outPath) {
		return outPath, nil
	}
	document, err := b.load(ctx, documentID)
	if err != nil {
		return "", err
	}

	answers := map[string]any{}
	signers := make([]pdf.SignatureCertificateSigner, len(document.signers))
	for i, signer := range document.signers {
		maps.Copy(answers, signer.answers)
		signer.showSignature(document.form)
		signers[i] = signer.SignatureCertificateSigner
	}
	template := docform.ToTemplate(document.form)
	pages, err := pdf.RenderCompletedTemplatePDF(pdf.RenderCompletedTemplatePDFInput{
		PagesDir: b.PagesDir, Schema: template.Schema, Fields: template.Fields, Values: answers,
	})
	if err != nil {
		return "", fmt.Errorf("render the pages: %w", err)
	}

	finishedAt := document.finishedAt.UTC()
	certificate, err := pdf.GenerateSignatureCertificatePDF(pdf.SignatureCertificateInput{
		DocumentName: document.title,
		Reference:    documentID,
		CompletedAt:  &finishedAt,
		AssetsDir:    b.AssetsDir,
		QRURL:        config.Data().AppLink("/verify?document=" + documentID), // never a link of a signer: anybody can read the paper
		Signers:      signers,
	})
	if err != nil {
		return "", fmt.Errorf("make the page of signatures: %w", err)
	}
	whole, err := pdf.AppendSignatureCertificate(pages, certificate)
	if err != nil {
		return "", fmt.Errorf("append the page of signatures: %w", err)
	}
	if err := writeWhole(outPath, whole); err != nil {
		return "", fmt.Errorf("write the completed PDF: %w", err)
	}
	return outPath, nil
}
