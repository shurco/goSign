package files

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"testing"
)

func TestLocalDisk_Stream(t *testing.T) {
	disk := localDisk{t.TempDir()}
	if err := disk.put(t.Context(), "org/ab/whole", "", bytes.NewReader([]byte("content")), -1); err != nil {
		t.Fatal(err)
	}
	r, err := disk.open(t.Context(), "org/ab/whole")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	if got, err := io.ReadAll(r); err != nil || string(got) != "content" {
		t.Errorf("read %q, %v", got, err)
	}

	// A writer that fails leaves no file.
	broken := errors.New("broken")
	reader, writer := io.Pipe()
	go func() {
		_, _ = writer.Write([]byte("half"))
		writer.CloseWithError(broken)
	}()
	if err := disk.put(t.Context(), "org/ab/half", "", reader, -1); !errors.Is(err, broken) {
		t.Errorf("put = %v, want the error of the writer", err)
	}
	if _, err := disk.open(t.Context(), "org/ab/half"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("open = %v, want no file", err)
	}
}
