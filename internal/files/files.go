// Package files keeps the bytes of the files of organizations on the local disk or in S3, and their
// rows in the database.
package files

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/firmisto/internal/docform"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/pkg/utils"
)

// File is a stored file.
type File = queries.File

// The kinds of files.
const (
	KindSource  = "source"
	KindPage    = "page"
	KindPreview = "preview"
	KindThumb   = "thumb"
	KindSigned  = "signed"
	KindBrand   = "brand"
	// KindAttachment is a file that a signer has attached. It is always a download.
	KindAttachment = "attachment"
	// KindExport is the archive of an export, see internal/export. It is written with PutStream.
	KindExport = "export"
)

const (
	providerLocal = "local"
	providerS3    = "s3"
)

// The limits of a template. The finished file has the pages of signatures on top, so the engine takes
// more pages than MaxPages, and it has to stay under the 50 MB that the verification accepts.
const (
	MaxPages     = docform.MaxPages
	MaxPagesSize = 40 << 20 // of the files of all pages together
)

const deleteTimeout = 5 * time.Second

// ErrCorrupted means that the storage gives other bytes than those that were stored.
var ErrCorrupted = errors.New("files: the content is not the one that was stored")

// Config is the storage of the settings.
type Config struct {
	Provider        string // local or s3
	Bucket          string
	Region          string
	Endpoint        string // the URL of MinIO or another S3-compatible storage, empty for AWS
	AccessKeyID     string
	SecretAccessKey string
}

// In is a new file. An empty ID gets a new one.
type In struct {
	OrgID, Kind, ParentID, ID, MIME string
	Data                            []byte
	Width, Height                   float64
	SignerID, FieldID, Name         string // of an attachment
}

// backend keeps bytes under a key.
type backend interface {
	// put reads data to its end. size is -1 if nobody knows it before.
	put(ctx context.Context, key, mime string, data io.Reader, size int64) error
	// open gives the bytes as they are read. A missing key is fs.ErrNotExist.
	open(ctx context.Context, key string) (io.ReadCloser, error)
	// get reads at most limit bytes. A missing key is fs.ErrNotExist.
	get(ctx context.Context, key string, limit int64) ([]byte, error)
	delete(ctx context.Context, key string) error
}

func newBackend(cfg Config, dir string) (backend, error) {
	switch cfg.Provider {
	case providerLocal:
		return localDisk{dir}, nil
	case providerS3:
		return newS3(cfg)
	}
	return nil, fmt.Errorf("files: unsupported storage provider %q", cfg.Provider)
}

// Store keeps files. New files go to the storage of the settings, old ones stay where they are.
type Store struct {
	pool     *pgxpool.Pool
	settings *queries.SettingQueries
	dir      string // of the local disk
	now      func() time.Time
}

// New creates a store and removes what writes that never ended have left in dir.
func New(pool *pgxpool.Pool, settings *queries.SettingQueries, dir string, now func() time.Time) *Store {
	removeOldTemp(dir, now().Add(-time.Hour))
	return &Store{pool: pool, settings: settings, dir: dir, now: now}
}

// backend returns the storage with the name and the current settings, which are read every time, so
// that a change needs no restart. An empty name gives the storage of new files. db reads the
// settings: the transaction of the caller, if there is one.
func (s *Store) backend(ctx context.Context, db queries.Querier, name string) (string, backend, error) {
	if name == providerLocal {
		return name, localDisk{s.dir}, nil
	}
	saved, err := s.settings.GetGlobalSettingFrom(ctx, db, "storage")
	if err != nil && !errors.Is(err, pgx.ErrNoRows) && !errors.Is(err, queries.ErrSecretUnreadable) {
		return "", nil, fmt.Errorf("files: read the settings: %w", err)
	}
	name = cmp.Or(name, utils.GetStringFromMap(saved, "provider", ""), providerLocal)
	// Without settings the local disk is used. An unreadable secret does not matter to it.
	if name != providerLocal && errors.Is(err, queries.ErrSecretUnreadable) {
		return "", nil, fmt.Errorf("files: read the settings: %w", err)
	}
	found, err := newBackend(Config{
		Provider:        name,
		Bucket:          utils.GetStringFromMap(saved, "bucket", ""),
		Region:          utils.GetStringFromMap(saved, "region", ""),
		Endpoint:        utils.GetStringFromMap(saved, "endpoint", ""),
		AccessKeyID:     utils.GetStringFromMap(saved, "access_key_id", ""),
		SecretAccessKey: utils.GetStringFromMap(saved, "secret_access_key", ""),
	}, s.dir)
	return name, found, err
}

// Put writes the bytes and then adds the row with q. If the transaction of q is rolled back, the
// caller calls Discard after that. A crash in between leaves bytes without a row, which does no harm.
// Put uses no connection besides q: the pool may have none left while q holds one.
func (s *Store) Put(ctx context.Context, q queries.Querier, in In) (File, error) {
	org, err := uuid.Parse(in.OrgID)
	if err != nil {
		return File{}, fmt.Errorf("files: the id of the organization: %w", err)
	}
	rows := queries.NewFileQueries(q)
	id := uuid.New()
	if in.ID != "" {
		if id, err = uuid.Parse(in.ID); err != nil {
			return File{}, fmt.Errorf("files: the id of the file: %w", err)
		}
		// The bytes of a second file with this id would take the place of those of the first one.
		if _, err := rows.File(ctx, org.String(), id.String()); !errors.Is(err, pgx.ErrNoRows) {
			return File{}, cmp.Or(err, fmt.Errorf("files: the file %s exists", id))
		}
	}

	name, storage, err := s.backend(ctx, q, "")
	if err != nil {
		return File{}, err
	}
	sum := sha256.Sum256(in.Data)
	f := File{
		ID: id.String(), OrgID: org.String(), Kind: in.Kind, ParentID: in.ParentID, Backend: name,
		Key:    org.String() + "/" + id.String()[:2] + "/" + id.String(), // nothing that a user has named
		SHA256: sum[:], Size: int64(len(in.Data)), MIME: in.MIME, Width: in.Width, Height: in.Height,
		SignerID: in.SignerID, FieldID: in.FieldID, Name: in.Name,
	}
	if err := storage.put(ctx, f.Key, f.MIME, bytes.NewReader(in.Data), f.Size); err != nil {
		_ = remove(ctx, storage, f.Key) // the answer can be lost after the bytes were written
		return File{}, fmt.Errorf("files: write: %w", err)
	}
	if err := rows.AddFile(ctx, f.OrgID, f); err != nil {
		// Without an answer of the database the row may be there, and then the bytes must stay.
		if _, refused := errors.AsType[*pgconn.PgError](err); refused {
			_ = remove(ctx, storage, f.Key) // not Discard: the transaction of q reads no settings any more
		}
		return File{}, fmt.Errorf("files: add the row: %w", err)
	}
	return f, nil
}

// Open returns a file of the organization. The bytes are checked against the row: ErrCorrupted if
// they differ, fs.ErrNotExist if they are gone, pgx.ErrNoRows if there is no row.
func (s *Store) Open(ctx context.Context, orgID, id string) ([]byte, File, error) {
	f, err := queries.NewFileQueries(s.pool).File(ctx, orgID, id)
	if err != nil {
		return nil, File{}, err
	}
	_, storage, err := s.backend(ctx, s.pool, f.Backend)
	if err != nil {
		return nil, File{}, err
	}
	data, err := storage.get(ctx, f.Key, f.Size+1) // one more byte shows a file that has grown
	if err != nil {
		return nil, File{}, fmt.Errorf("files: read %s: %w", f.ID, err)
	}
	if sum := sha256.Sum256(data); int64(len(data)) != f.Size || !bytes.Equal(sum[:], f.SHA256) {
		return nil, File{}, fmt.Errorf("files: read %s: %w", f.ID, ErrCorrupted)
	}
	return data, f, nil
}

// Temp opens a new file on the local disk for what is too large for the memory. remove closes and deletes it.
func (s *Store) Temp() (file *os.File, remove func(), err error) {
	dir := filepath.Join(s.dir, tempDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, nil, err
	}
	if file, err = os.CreateTemp(dir, "pictures-*"); err != nil {
		return nil, nil, err
	}
	// The name goes at once, so that the bytes go with the process, however it ends. Windows does not allow that
	// for an open file.
	_ = os.Remove(file.Name())
	return file, func() { _, _ = file.Close(), os.Remove(file.Name()) }, nil
}

// Delete deletes a file of the organization, and the preview and the thumbnail of a page with it.
func (s *Store) Delete(ctx context.Context, orgID, id string) error {
	rows := queries.NewFileQueries(s.pool)
	var gone []File
	for _, kind := range []string{KindPreview, KindThumb} { // their rows go with the one of the page
		child, err := rows.Child(ctx, orgID, id, kind)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		gone = append(gone, child)
	}
	f, err := rows.DeleteFile(ctx, orgID, id)
	if err != nil {
		return err
	}
	for _, f := range append(gone, f) {
		err = errors.Join(err, s.Discard(ctx, f))
	}
	return err
}

// Discard deletes the bytes of a file that has no row, also if ctx has ended.
func (s *Store) Discard(ctx context.Context, f File) error {
	return s.DiscardWith(ctx, s.pool, f)
}

// DiscardWith is Discard for a caller that holds a transaction: db reads the settings, as with Put,
// because the pool may have no second connection.
func (s *Store) DiscardWith(ctx context.Context, db queries.Querier, f File) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), deleteTimeout) // also for the settings
	defer cancel()
	_, storage, err := s.backend(ctx, db, f.Backend)
	if err != nil {
		return err
	}
	if err := remove(ctx, storage, f.Key); err != nil {
		return fmt.Errorf("files: delete %s: %w", f.ID, err)
	}
	return nil
}

// remove deletes the bytes under the key, also if ctx has ended.
func remove(ctx context.Context, storage backend, key string) error {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), deleteTimeout)
	defer cancel()
	return storage.delete(ctx, key)
}
