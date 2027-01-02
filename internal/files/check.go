package files

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/minio/minio-go/v7"

	"github.com/shurco/firmisto/pkg/appdir"
	"github.com/shurco/firmisto/pkg/netguard"
)

// Check writes a small file with a random name, reads it and deletes it. If only the deletion fails,
// the storage works and warning tells why the file has stayed. Both texts are fit for a user: they
// have the code of S3 and nothing else that the server said. The file is deleted also if ctx has ended.
func Check(ctx context.Context, cfg Config) (warning string, err error) {
	storage, err := newBackend(cfg, appdir.LcFiles())
	if err != nil {
		return "", err
	}
	return check(ctx, storage)
}

// Check is Check of the storage that new files go to.
func (s *Store) Check(ctx context.Context) (warning string, err error) {
	_, storage, err := s.backend(ctx, s.pool, "")
	if err != nil {
		return "", err
	}
	return check(ctx, storage)
}

func check(ctx context.Context, storage backend) (warning string, err error) {
	key, content := "firmisto-check-"+rand.Text()+".txt", []byte(rand.Text())
	if err := storage.put(ctx, key, "text/plain", bytes.NewReader(content), int64(len(content))); err != nil {
		_ = remove(ctx, storage, key) // the answer can be lost after the file was written
		return "", errors.New("write: " + reason(err))
	}

	stored, err := storage.get(ctx, key, 1024)
	deleted := remove(ctx, storage, key)
	switch {
	case err != nil:
		return "", errors.New("read: " + reason(err))
	case !bytes.Equal(stored, content):
		return "", errors.New("read: the file has another content")
	case deleted != nil:
		return "delete: " + reason(deleted), nil
	}
	return "", nil
}

// reason is the code of S3, the error of the local disk without the path, or what is wrong with the
// connection.
func reason(err error) string {
	if refusal, ok := errors.AsType[minio.ErrorResponse](err); ok {
		return strings.Trim(fmt.Sprintf("%.64q", refusal.Code), `"`) // the server chooses the text
	}
	if failure, ok := errors.AsType[*fs.PathError](err); ok {
		return failure.Err.Error()
	}
	return netguard.Describe(err).Error()
}
