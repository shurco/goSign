package files

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"time"
)

// tempDir is where a file is written before it gets its name.
const tempDir = "tmp"

// localDisk keeps files below a folder that only the server reads. os.Root keeps every key inside.
type localDisk struct{ dir string }

func (d localDisk) root() (*os.Root, error) {
	if err := os.MkdirAll(d.dir, 0o700); err != nil {
		return nil, err
	}
	return os.OpenRoot(d.dir)
}

// put writes a temporary file and renames it: a file is there as a whole or not at all, also after a
// crash.
func (d localDisk) put(_ context.Context, key, _ string, data io.Reader, _ int64) error {
	root, err := d.root()
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	folder := path.Dir(key)
	if err := errors.Join(root.MkdirAll(tempDir, 0o700), root.MkdirAll(folder, 0o700)); err != nil {
		return err
	}
	temp := path.Join(tempDir, rand.Text())
	file, err := root.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = root.Remove(temp) }() // after the rename there is nothing to remove

	_, err = io.Copy(file, data)
	if err := errors.Join(err, file.Sync(), file.Close()); err != nil {
		return err
	}
	if err := root.Rename(temp, key); err != nil {
		return err
	}
	// The name of the file, and those of folders that are new, are in the folders above.
	for ; ; folder = path.Dir(folder) {
		if err := syncDir(root, folder); err != nil || folder == "." {
			return err
		}
	}
}

func syncDir(root *os.Root, name string) error {
	dir, err := root.Open(name)
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}

// open gives the file, which stays open also after the folder is closed.
func (d localDisk) open(_ context.Context, key string) (io.ReadCloser, error) {
	root, err := d.root()
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()

	file, err := root.Open(key)
	if err != nil {
		return nil, err
	}
	return file, nil
}

func (d localDisk) get(ctx context.Context, key string, limit int64) ([]byte, error) {
	file, err := d.open(ctx, key)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	return io.ReadAll(io.LimitReader(file, limit))
}

func (d localDisk) delete(_ context.Context, key string) error {
	root, err := d.root()
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()

	if err := root.Remove(key); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// removeOldTemp removes the temporary files that were written before the time: their writer has died.
// What cannot be removed now is left for the next start.
func removeOldTemp(dir string, before time.Time) {
	entries, _ := os.ReadDir(filepath.Join(dir, tempDir))
	for _, entry := range entries {
		if info, err := entry.Info(); err == nil && info.ModTime().Before(before) {
			_ = os.Remove(filepath.Join(dir, tempDir, entry.Name()))
		}
	}
}
