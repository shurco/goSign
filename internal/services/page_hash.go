package services

import (
	"context"
	"crypto/sha256"
	"io"
	"io/fs"
	"os"
	"uuid"
)

// PageHash returns a function that gives the SHA-256 of the PDF of a page in lc_pages. The id can
// come from a client, so only a UUID in its usual form can be the name of a folder. Any other id has
// no file: fs.ErrNotExist.
func PageHash(pagesDir string) func(ctx context.Context, fileID string) ([]byte, error) {
	return func(_ context.Context, fileID string) ([]byte, error) {
		if id, err := uuid.Parse(fileID); err != nil || id.String() != fileID {
			return nil, fs.ErrNotExist
		}
		dir, err := os.OpenRoot(pagesDir)
		if err != nil {
			return nil, err
		}
		defer func() { _ = dir.Close() }()
		file, err := dir.Open(fileID + "/0.pdf")
		if err != nil {
			return nil, err
		}
		defer func() { _ = file.Close() }()

		hash := sha256.New()
		if _, err := io.Copy(hash, file); err != nil {
			return nil, err
		}
		return hash.Sum(nil), nil
	}
}
