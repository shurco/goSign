package signing

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/authz"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

var (
	// ErrHasFile means that there is nothing left to seal.
	ErrHasFile = webutil.NewError(fiber.StatusConflict, webutil.CodeCompleted, "The document already has its file")
	// ErrJournalBroken means that somebody has changed the document or its journal past the application.
	ErrJournalBroken = errors.New("signing: the journal of the document is broken")

	errNotCompleted = webutil.NewError(fiber.StatusConflict, webutil.CodeFileNotReady, "The document is not completed yet: the file comes after the last signature")
	errFileInWork   = webutil.NewError(fiber.StatusConflict, webutil.CodeFileNotReady, "The file is being prepared. Try again in a moment")
	errSealFailed   = webutil.NewError(fiber.StatusConflict, webutil.CodeSealFailed, "The file could not be made. The sender finds the reason in the journal and starts the work again with POST /v1/documents/:id/seal")

	errManyDownloads = webutil.NewError(fiber.StatusTooManyRequests, webutil.CodeRateLimited, "The server is busy with other downloads. Try again in a minute")
)

// Sealed is what the journal keeps about the finished file. Both hashes are in hex.
type Sealed struct {
	SHA256      string `json:"sha256"`
	Fingerprint string `json:"fingerprint"` // of the certificate
	Level       string `json:"level"`
}

// Publish stores the file with put and makes it the file of the document, in one transaction.
// published is false if the document has one already: then nothing is stored.
func (s *Service) Publish(ctx context.Context, docID string, f Sealed, put func(ctx context.Context, q queries.Querier) (fileID string, err error)) (published bool, err error) {
	err = s.change(ctx, func(tx pgx.Tx) (*Document, error) {
		fileID, err := put(ctx, tx) // takes its time, so the document is locked after it
		if err != nil {
			return nil, err
		}
		doc, err := lockForJob(ctx, tx, docID)
		if err != nil {
			return nil, err
		}
		if err := checkState(doc.Status, DocumentCompleted); err != nil {
			return doc, err
		}
		first, err := markSealed(ctx, tx, doc.ID, fileID)
		if err != nil {
			return doc, err
		}
		if !first {
			return doc, ErrHasFile
		}
		return doc, doc.record(ctx, tx, s.systemEntry(EventDocumentSealed, f))
	})
	if errors.Is(err, ErrHasFile) {
		return false, nil
	}
	return err == nil, err
}

// SealFailed keeps that nobody tries to make the file any more. The reason is a code without details. If
// the document has got its file meanwhile, nothing happens.
func (s *Service) SealFailed(ctx context.Context, docID, reason string) error {
	return s.change(ctx, func(tx pgx.Tx) (*Document, error) {
		doc, err := lockForJob(ctx, tx, docID)
		if err != nil || doc.FileID != "" {
			return doc, err
		}
		if err := checkState(doc.Status, DocumentCompleted); err != nil {
			return doc, err
		}
		return doc, doc.record(ctx, tx, s.systemEntry(EventDocumentSealFailed, reasonData{Reason: reason}))
	})
}

// MarkLostFiles is SealFailed for every completed document that waits for a file which nobody makes: its
// job is dead, and the worker had no chance to say so. A worker that is killed cannot.
func (s *Service) MarkLostFiles(ctx context.Context, reason string) error {
	ids, err := lostFiles(ctx, s.pool, "")
	for _, id := range ids {
		err = errors.Join(err, s.change(ctx, func(tx pgx.Tx) (*Document, error) {
			doc, err := lockForJob(ctx, tx, id)
			if err != nil {
				return nil, err
			}
			still, err := lostFiles(ctx, tx, id) // another worker may have been faster
			if err != nil || len(still) == 0 {
				return doc, err
			}
			return doc, doc.record(ctx, tx, s.systemEntry(EventDocumentSealFailed, reasonData{Reason: reason}))
		}))
	}
	return err
}

func (s *Service) systemEntry(event string, data any) entry {
	return entry{Type: event, At: s.opts.Now(), Actor: actor{Kind: actorSystem}, Data: data}
}

// Reseal lets the worker try again. A job that waits for its next try runs now, and one that runs goes on. There
// is never a second one: the worker makes one file at a time for all organizations, and many jobs for one
// document would let the others wait.
func (s *Service) Reseal(ctx context.Context, p authz.Principal, docID string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		doc, err := lockDocument(ctx, tx, p.OrgID, docID) // of two requests the second one sees the job of the first
		if err != nil {
			return err
		}
		if doc.FileID != "" {
			return ErrHasFile
		}
		if doc.Status != DocumentCompleted {
			return errNotCompleted
		}
		if hurried, err := hurrySeal(ctx, tx, doc.ID); err != nil || hurried {
			return err
		}
		if open, err := isSealing(ctx, tx, doc.ID); err != nil || open {
			return err
		}
		return enqueueSeal(ctx, tx, doc.ID)
	})
}

func enqueueSeal(ctx context.Context, q queries.Querier, docID string) error {
	return jobs.Enqueue(ctx, q, jobs.KindDocumentSeal, jobs.DocumentSeal{DocumentID: docID}, time.Time{})
}

// Finished is the finished file of a document for a download. Who may have it was checked before.
type Finished struct {
	orgID, fileID, status, title string
	failed                       bool // nobody tries to make it any more
}

// Finished is what a download needs, also if there is no file yet.
func (d *Document) Finished() Finished {
	return Finished{orgID: d.OrganizationID, fileID: d.FileID, status: d.Status, title: d.Title, failed: d.sealFailed}
}

// Tests replace them.
var (
	// downloads has the finished files that are read and checked now. Each has up to 50 MB.
	downloads = make(chan struct{}, 4)
	// downloadWait is far longer than that takes, so that only a flood of requests is refused.
	downloadWait = 10 * time.Second
	// readLimit ends the read from a storage that has stopped, and gives its place back. The way to the client
	// is not in it: the bytes go out after Serve.
	readLimit = time.Minute
)

// Serve answers with the file, or with a 409 until it is there.
func (f Finished) Serve(c fiber.Ctx, store *files.Store) error {
	if f.failed {
		return errSealFailed
	}
	if f.fileID == "" && f.status == DocumentCompleted {
		return errFileInWork
	}
	if f.fileID == "" {
		return errNotCompleted
	}
	select {
	case downloads <- struct{}{}:
		defer func() { <-downloads }()
	case <-time.After(downloadWait):
		c.Set(fiber.HeaderRetryAfter, "60")
		return errManyDownloads
	}
	ctx, cancel := context.WithTimeout(c.Context(), readLimit)
	defer cancel()
	data, _, err := store.Open(ctx, f.orgID, f.fileID)
	if err != nil {
		return err
	}
	return ServePDF(c, data, f.title)
}

// ServePDF answers with a PDF that is a download with the title of the document as its name.
func ServePDF(c fiber.Ctx, data []byte, title string) error {
	// A slash in the name of a file would be a folder.
	name := strings.NewReplacer("/", "_", `\`, "_").Replace(cmp.Or(title, "document"))
	// A PDF is packed already, and packing it again would need its size in memory once more.
	c.Append(fiber.HeaderCacheControl, "no-transform")
	return files.Serve(c, data, files.File{MIME: "application/pdf"}, name+".pdf")
}
