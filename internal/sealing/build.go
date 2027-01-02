package sealing

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/pkg/logging"
	"github.com/shurco/firmisto/pkg/pdf/audit"
	"github.com/shurco/firmisto/pkg/pdf/engine"
	"github.com/shurco/firmisto/pkg/pdf/overlay"
	"github.com/shurco/firmisto/pkg/pdf/page"
	"github.com/shurco/firmisto/pkg/pdf/sign"
	"github.com/shurco/firmisto/pkg/pdf/verify"
)

const (
	sealReason = "Sealed by Firmisto after all signers signed"
	// cleanUpTimeout is for what has to be done also after the time of the job is over.
	cleanUpTimeout = 5 * time.Second
)

var (
	errPageChanged = errors.New("sealing: a page is not the one that was sent")
	errLogoChanged = errors.New("sealing: the logo is not the one of the completion")
)

// Sealer makes the finished files of completed documents.
type Sealer struct {
	pool      *pgxpool.Pool
	store     *files.Store
	engine    *engine.Engine
	keys      *Keys
	documents *signing.Service
	settings  *queries.SettingQueries
	appURL    string
}

// New creates the sealer. appURL is the address of the web app, where a reader can check a file.
func New(pool *pgxpool.Pool, store *files.Store, e *engine.Engine, keys *Keys, s *signing.Service, settings *queries.SettingQueries, appURL string) *Sealer {
	return &Sealer{pool: pool, store: store, engine: e, keys: keys, documents: s, settings: settings, appURL: appURL}
}

// Seal makes the finished file of a completed document and publishes it: the pages with the answers, the
// page of signatures and the seal of the organization over both. If the document has a file, it does
// nothing. Only the publication holds a lock, so two calls for one document both do the work, and the
// slower one throws its file away.
func (b *Sealer) Seal(ctx context.Context, docID string) error {
	evidence, err := b.documents.Evidence(ctx, docID)
	if errors.Is(err, signing.ErrHasFile) {
		return nil
	}
	if err != nil {
		return err
	}
	pages, err := readPages(ctx, b.store, evidence.Document.OrganizationID, evidence.Form)
	if err != nil {
		return err
	}
	if evidence.Page.Brand, err = readBrand(ctx, b.store, evidence.Document.OrganizationID, evidence.Brand); err != nil {
		return err
	}
	options, err := b.options(ctx, evidence.Document.OrganizationID) // before the work: the key may have expired
	if err != nil {
		return err
	}
	whole, count, err := b.build(ctx, evidence, pages)
	if err != nil {
		return err
	}
	sealed, err := sign.Seal(ctx, whole, options)
	if err != nil {
		return err
	}
	facts, err := b.check(ctx, sealed, count, options)
	if err != nil {
		return err
	}
	return b.publish(ctx, evidence.Document, sealed, facts)
}

// Document is the pages of the form in their order with these values on them, drawn as in the finished
// file. All of it is in memory.
func Document(ctx context.Context, store *files.Store, e *engine.Engine, orgID string, form docform.Form, values map[string]any) ([]byte, error) {
	pages, err := readPages(ctx, store, orgID, form)
	if err != nil {
		return nil, err
	}
	// Characters that the font does not have are frames here too, Seal reports them.
	pdf, _, err := overlay.Render(ctx, e, overlay.Input{Form: form, Pages: pages, Values: values})
	return pdf, err
}

// readPages reads the files of the pages by the id of the page. The hash in the form decides, because the
// signers have signed the form: a file could have been changed together with its row.
func readPages(ctx context.Context, store *files.Store, orgID string, form docform.Form) (map[string][]byte, error) {
	pages := make(map[string][]byte, len(form.Pages))
	for _, p := range form.Pages {
		data, _, err := store.Open(ctx, orgID, p.FileID)
		if errors.Is(err, files.ErrCorrupted) {
			return nil, fmt.Errorf("%w: %w", errPageChanged, err)
		}
		if err != nil {
			return nil, fmt.Errorf("sealing: read page %q: %w", p.ID, err)
		}
		if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != p.SHA256 {
			return nil, fmt.Errorf("%w: %q", errPageChanged, p.ID)
		}
		pages[p.ID] = data
	}
	return pages, nil
}

// readBrand is the brand of the page of signatures, as the journal keeps it. The hash of the logo
// decides, as the one of a page does.
func readBrand(ctx context.Context, store *files.Store, orgID string, brand *signing.Brand) (audit.Brand, error) {
	if brand == nil {
		return audit.Brand{}, nil
	}
	b := audit.Brand{Name: brand.Name, Color: brand.Color}
	if brand.LogoFileID == "" {
		return b, nil
	}
	data, _, err := store.Open(ctx, orgID, brand.LogoFileID)
	if errors.Is(err, files.ErrCorrupted) {
		return b, fmt.Errorf("%w: %w", errLogoChanged, err)
	}
	if err != nil {
		return b, fmt.Errorf("sealing: read the logo: %w", err)
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != brand.LogoSHA256 {
		return b, errLogoChanged
	}
	b.Logo = data
	return b, nil
}

func (b *Sealer) options(ctx context.Context, orgID string) (sign.Options, error) {
	key, err := b.keys.Active(ctx, orgID)
	if err != nil {
		return sign.Options{}, err
	}
	tsa, err := LoadTSA(ctx, b.settings)
	if err != nil {
		return sign.Options{}, err
	}
	org, err := queries.NewOrganizationQueries(b.pool).GetSender(ctx, orgID)
	if err != nil {
		return sign.Options{}, fmt.Errorf("sealing: read the organization: %w", err)
	}
	return sign.Options{Signer: key.Signer, Cert: key.Cert, Chain: key.Chain, Name: org.Name, Reason: sealReason, TSA: tsa}, nil
}

// build returns the file before the seal and the number of its pages.
func (b *Sealer) build(ctx context.Context, e *signing.Evidence, pages map[string][]byte) (whole []byte, count int, err error) {
	answered, missing, err := overlay.Render(ctx, b.engine, overlay.Input{Form: e.Form, Pages: pages, Values: e.Values})
	if err != nil {
		return nil, 0, err
	}
	if missing != "" {
		logging.Log.Warn().Str("document_id", e.Document.ID).Str("characters", missing).
			Msg("The font does not have some characters of the answers: the finished file shows frames for them")
	}
	e.Page.VerifyURL = verifyURL(b.appURL, e.Document.ID)
	sheets, err := audit.Render(e.Page)
	if err != nil {
		return nil, 0, err
	}
	whole, err = page.Append(ctx, b.engine, append([][]byte{answered}, sheets...)...)
	if err != nil {
		return nil, 0, fmt.Errorf("sealing: add the page of signatures: %w", err)
	}
	return whole, len(e.Form.Pages) + len(sheets), nil
}

// verifyURL is where a reader can check the file. It takes only the id of the document and never a link
// of a signer: whoever has the paper can read it.
func verifyURL(appURL, docID string) string { return appURL + "/verify?document=" + docID }

// check reads the sealed file like a stranger who has got it. It asks nobody about the certificate:
// whether others trust it is not a question of the file.
func (b *Sealer) check(ctx context.Context, sealed []byte, pages int, o sign.Options) (signing.Sealed, error) {
	if int64(len(sealed)) > engine.Defaults.MaxBytes { // nobody could check it later
		return signing.Sealed{}, fmt.Errorf("sealing: check the finished file: %w", engine.ErrTooLarge)
	}
	report, err := verify.Document(ctx, sealed, verify.Options{Now: b.keys.now(), Engine: b.engine})
	if err != nil {
		return signing.Sealed{}, fmt.Errorf("sealing: check the finished file: %w", err)
	}
	want := signing.Sealed{SHA256: report.SHA256, Fingerprint: fingerprint(o.Cert), Level: sign.Level(o)}
	if report.Status == verify.StatusUnsigned || report.Status == verify.StatusModified ||
		report.Status == verify.StatusUnverified || report.Pages != pages || len(report.Signatures) != 1 {
		return signing.Sealed{}, fmt.Errorf("sealing: the finished file is %s and has %d pages and %d signatures, want %d pages and one signature",
			report.Status, report.Pages, len(report.Signatures), pages)
	}
	if seal := report.Signatures[0]; seal.Fingerprint != want.Fingerprint || seal.Level != want.Level {
		return signing.Sealed{}, fmt.Errorf("sealing: the finished file has the level %q and the certificate %s, want %q and %s",
			seal.Level, seal.Fingerprint, want.Level, want.Fingerprint)
	}
	return want, nil
}

// publish stores the file and gives it to the document. If another job was faster, it deletes the file.
func (b *Sealer) publish(ctx context.Context, doc *signing.Document, data []byte, facts signing.Sealed) error {
	var stored files.File
	published, err := b.documents.Publish(ctx, doc.ID, facts, func(ctx context.Context, q queries.Querier) (id string, err error) {
		stored, err = b.store.Put(ctx, q, files.In{OrgID: doc.OrganizationID, Kind: files.KindSigned, MIME: "application/pdf", Data: data})
		return stored.ID, err
	})
	if published || stored.ID == "" {
		return err
	}
	return errors.Join(err, b.discardUnused(ctx, doc.ID, stored))
}

// discardUnused deletes the bytes of a file, but only if its row is not there. The answer to the commit can be
// lost, and the commit itself can still run after the time of the job is over. It holds the lock on the document,
// so the row is looked for after that lock was free.
func (b *Sealer) discardUnused(ctx context.Context, docID string, stored files.File) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanUpTimeout)
	defer cancel()
	err := pgx.BeginFunc(ctx, b.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT 1 FROM document WHERE id = $1 FOR UPDATE`, docID); err != nil {
			return err
		}
		_, err := queries.NewFileQueries(tx).File(ctx, stored.OrgID, stored.ID)
		return err
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return b.store.Discard(ctx, stored)
	}
	return err // without an answer the bytes stay
}
