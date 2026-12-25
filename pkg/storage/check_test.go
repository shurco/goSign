package storage

import (
	"context"
	"errors"
	"io"
	"testing"
)

func TestCheckAddress(t *testing.T) {
	for _, tt := range []struct {
		region, endpoint string
		ok               bool
	}{
		{"", "", true},
		{"eu-west-1", "", true},
		{"us-east-1", "https://minio.example.com:9000", true},
		{"garage", "http://minio/", true},
		{"evil.example/", "", false}, // it becomes a part of the host
		{"evil.example", "", false},
		{"a b", "", false},
		{"us-east-1", "minio:9000", false},
		{"us-east-1", "ftp://minio", false},
		{"us-east-1", "https://minio.example.com/files", false},
		{"us-east-1", "https://minio.example.com?a=b", false},
		{"us-east-1", "https://minio.example.com#a", false},
		{"us-east-1", "https://user:hidden@minio.example.com", false},
	} {
		if err := CheckAddress(tt.region, tt.endpoint); (err == nil) != tt.ok {
			t.Errorf("%q, %q: %v, want ok = %t", tt.region, tt.endpoint, err, tt.ok)
		}
		if _, err := NewS3Storage(t.Context(), S3Config{Region: tt.region, Endpoint: tt.endpoint}); (err == nil) != tt.ok {
			t.Errorf("NewS3Storage with %q, %q: %v, want ok = %t", tt.region, tt.endpoint, err, tt.ok)
		}
	}
}

// lateStorage stores the file, but its answer comes after the person has stopped waiting.
type lateStorage struct {
	BlobStorage
	giveUp    context.CancelFunc
	uploadErr error
	files     map[string]bool
}

func (s lateStorage) Upload(_ context.Context, key string, _ io.Reader, _ *BlobMetadata) error {
	s.files[key] = true
	s.giveUp()
	return s.uploadErr
}

func (s lateStorage) Download(ctx context.Context, _ string) (io.ReadCloser, error) {
	return nil, ctx.Err()
}

func (s lateStorage) Delete(ctx context.Context, key string) error {
	if ctx.Err() == nil {
		delete(s.files, key)
	}
	return ctx.Err()
}

func TestCheck_DeletesAfterTimeout(t *testing.T) {
	for name, uploadErr := range map[string]error{"during the upload": errors.New("timeout"), "before the download": nil} {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		late := lateStorage{giveUp: cancel, uploadErr: uploadErr, files: map[string]bool{}}
		if _, err := Check(ctx, late); err == nil || len(late.files) != 0 {
			t.Errorf("%s: %v, files = %v, want an error and nothing left", name, err, late.files)
		}
	}
}
