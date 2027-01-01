package export

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/utils"
)

//go:embed README.txt
var readme []byte

// progressEvery is how often the row of the export tells how far the build is.
const progressEvery = time.Second

var indexHeader = []string{
	"id", "title", "status", "created_at", "sent_at", "finished_at", "external_id", "signers", "folder", "pdf", "pdf_sha256",
}

// write writes the whole archive. Only one document is in memory at a time.
func (s *Service) write(ctx context.Context, w io.Writer, p jobs.Export, documents []queries.ExportDocument) error {
	a := newArchive(w)
	var index bytes.Buffer
	index.WriteString("\ufeff") // else Excel reads the letters of other languages wrong
	table := csv.NewWriter(&index)
	if err := table.Write(indexHeader); err != nil {
		return err
	}

	var told time.Time
	for done, d := range documents {
		if time.Since(told) >= progressEvery {
			if err := s.exports.Progress(ctx, p.OrgID, p.ExportID, done); err != nil {
				return gone(err)
			}
			told = time.Now()
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		line, err := s.document(ctx, a, p.OrgID, d)
		if err != nil {
			return fmt.Errorf("export: document %s: %w", d.ID, err)
		}
		if err := table.Write(line); err != nil {
			return err
		}
	}
	if err := s.templates(ctx, a, p.OrgID); err != nil {
		return err
	}

	table.Flush()
	if err := table.Error(); err != nil {
		return err
	}
	if err := a.add("index.csv", index.Bytes()); err != nil {
		return err
	}
	if err := a.add("README.txt", readme); err != nil {
		return err
	}
	return a.close()
}

// document writes the folder of one document and returns its line of the index.
func (s *Service) document(ctx context.Context, a *archive, orgID string, d queries.ExportDocument) ([]string, error) {
	record, err := s.documents.Archive(ctx, orgID, d.ID)
	if err != nil {
		return nil, err
	}
	doc := record.Document
	folder := d.Month + "/" + entryName(doc.Title, doc.ID, "")

	var pdf, sum string
	if doc.FileID == "" { // without a finished file the pages are what shows the document
		if err := s.documentPages(ctx, a, folder, doc); err != nil {
			return nil, err
		}
	} else {
		data, _, err := s.store.Open(ctx, orgID, doc.FileID)
		if err != nil {
			return nil, err
		}
		pdf, sum = folder+"/signed.pdf", fmt.Sprintf("%x", sha256.Sum256(data))
		if err := a.add(pdf, data); err != nil {
			return nil, err
		}
	}
	if err := a.addJSON(folder+"/events.json", journalOf(record)); err != nil {
		return nil, err
	}
	if err := a.addJSON(folder+"/fields.json", fieldsOf(record)); err != nil {
		return nil, err
	}

	attached, err := queries.NewFileQueries(s.pool).DocumentAttachments(ctx, orgID, doc.ID)
	if err != nil {
		return nil, err
	}
	for _, f := range attached {
		data, _, err := s.store.Open(ctx, orgID, f.ID)
		if err != nil {
			return nil, err
		}
		stem, ext := splitName(f.Name)
		if err := a.add(folder+"/attachments/"+entryName(stem, f.ID, ext), data); err != nil {
			return nil, err
		}
	}

	signers := make([]string, len(doc.Signers))
	for i, signer := range doc.Signers {
		signers[i] = strings.TrimSpace(fmt.Sprintf("%s <%s> %s", signer.Name, signer.Email, signer.Status))
	}
	line := []string{
		doc.ID, doc.Title, doc.Status, moment(&doc.CreatedAt), moment(doc.SentAt), moment(doc.FinishedAt), doc.ExternalID,
		strings.Join(signers, "; "), folder, pdf, sum,
	}
	for i := range line {
		line[i] = utils.SpreadsheetCell(line[i])
	}
	return line, nil
}

func moment(at *time.Time) string {
	if at == nil {
		return ""
	}
	return at.UTC().Format(time.RFC3339)
}

// templates writes the form of every template with its pages.
func (s *Service) templates(ctx context.Context, a *archive, orgID string) error {
	templates, err := s.exports.Templates(ctx, orgID)
	if err != nil {
		return err
	}
	for _, t := range templates {
		var form docform.Form
		if err := json.Unmarshal(t.Content, &form); err != nil {
			return fmt.Errorf("export: template %s: %w", t.ID, err)
		}
		folder := "templates/" + entryName(t.Name, t.ID, "")
		err := a.addJSON(folder+"/template.json", map[string]any{"id": t.ID, "name": t.Name, "form": json.RawMessage(t.Content)})
		if err != nil {
			return err
		}
		if err := s.pages(ctx, a, orgID, folder, form.Pages); err != nil {
			return fmt.Errorf("export: template %s: %w", t.ID, err)
		}
	}
	return nil
}

// documentPages writes the pages of a document: those of its own form, or, for a draft that has none
// before it is sent, those of its template as it is now.
func (s *Service) documentPages(ctx context.Context, a *archive, folder string, doc *signing.Document) error {
	form := doc.Form
	if form == nil {
		if doc.TemplateID == "" {
			return nil
		}
		content, err := s.exports.Form(ctx, doc.OrganizationID, doc.TemplateID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := json.Unmarshal(content, &form); err != nil {
			return fmt.Errorf("export: template %s: %w", doc.TemplateID, err)
		}
	}
	return s.pages(ctx, a, doc.OrganizationID, folder, form.Pages)
}

// pages writes one PDF for each page into the folder.
func (s *Service) pages(ctx context.Context, a *archive, orgID, folder string, pages []docform.Page) error {
	for n, page := range pages {
		data, _, err := s.store.Open(ctx, orgID, page.FileID)
		if errors.Is(err, pgx.ErrNoRows) {
			logging.Log.Warn().Str("folder", folder).Str("file_id", page.FileID).Msg("A page has no file")
			continue
		}
		if err != nil {
			return fmt.Errorf("export: page %d: %w", n+1, err)
		}
		if err := a.add(fmt.Sprintf("%s/page-%03d.pdf", folder, n+1), data); err != nil {
			return err
		}
	}
	return nil
}
