package storage

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"

	"github.com/shurco/gosign/pkg/netguard"
)

const deleteTimeout = 5 * time.Second

// Check writes a small file with a random name, reads it and deletes it. If only the deletion fails,
// the storage works and warning tells why the file has stayed. Both texts are fit for a user: they
// have the code of S3 and nothing else that the server said. The file is deleted also if ctx has ended.
func Check(ctx context.Context, s BlobStorage) (warning string, err error) {
	key, content := "gosign-check-"+rand.Text()+".txt", []byte(rand.Text())
	remove := func() error {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), deleteTimeout)
		defer cancel()
		return s.Delete(ctx, key)
	}
	if err := s.Upload(ctx, key, bytes.NewReader(content), &BlobMetadata{ContentType: "text/plain", Size: int64(len(content))}); err != nil {
		_ = remove() // the answer can be lost after the file was written
		return "", errors.New("write: " + reason(err))
	}

	stored, err := readSmall(ctx, s, key)
	deleted := remove()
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

func readSmall(ctx context.Context, s BlobStorage, key string) ([]byte, error) {
	file, err := s.Download(ctx, key)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	return io.ReadAll(io.LimitReader(file, 1024))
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
