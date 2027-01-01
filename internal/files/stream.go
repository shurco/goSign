package files

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"uuid"
)

// ErrStorage marks a failure of the storage in PutStream, not of what writes the file.
var ErrStorage = errors.New("files: the storage failed")

var errStopped = errors.New("files: the storage takes no more bytes")

// PutStream is Put for a file that is too large for the memory: write gives its bytes once, and they go to
// the storage as they come. There is no row yet: the caller adds it with queries.FileQueries.AddFile, or
// calls Discard. in.Data is not used.
func (s *Store) PutStream(ctx context.Context, in In, write func(io.Writer) error) (File, error) {
	org, err := uuid.Parse(in.OrgID)
	if err != nil {
		return File{}, fmt.Errorf("files: the id of the organization: %w", err)
	}
	name, storage, err := s.backend(ctx, s.pool, "")
	if err != nil {
		return File{}, fmt.Errorf("%w: %w", ErrStorage, err)
	}
	id := uuid.New().String()
	f := File{
		ID: id, OrgID: org.String(), Kind: in.Kind, Backend: name, Key: org.String() + "/" + id[:2] + "/" + id,
		MIME: in.MIME,
	}

	reader, writer := io.Pipe()
	stored := make(chan error, 1)
	go func() {
		err := storage.put(ctx, f.Key, f.MIME, reader, -1)
		reader.CloseWithError(errStopped) // write must not wait for a reader that is gone
		stored <- err
	}()
	// Also after a panic of write the storage must not take what it has got for the whole file.
	defer writer.CloseWithError(errStopped)

	sum, size := sha256.New(), new(counter)
	written := write(io.MultiWriter(writer, sum, size))
	writer.CloseWithError(written) // nil ends the file
	err = <-stored
	if err == nil && written == nil {
		f.SHA256, f.Size = sum.Sum(nil), int64(*size)
		return f, nil
	}
	_ = remove(ctx, storage, f.Key)
	if err != nil && (written == nil || errors.Is(written, errStopped)) {
		return File{}, fmt.Errorf("%w: %w", ErrStorage, err)
	}
	return File{}, errors.Join(written, err)
}

// counter counts the bytes that go through it.
type counter int64

func (c *counter) Write(p []byte) (int, error) {
	*c += counter(len(p))
	return len(p), nil
}

// Reader gives the bytes of a file as they are read, for one that is too large for the memory. Unlike Open
// it does not check them against the row.
func (s *Store) Reader(ctx context.Context, f File) (io.ReadCloser, error) {
	_, storage, err := s.backend(ctx, s.pool, f.Backend)
	if err != nil {
		return nil, err
	}
	r, err := storage.open(ctx, f.Key)
	if err != nil {
		return nil, fmt.Errorf("files: read %s: %w", f.ID, err)
	}
	return r, nil
}
