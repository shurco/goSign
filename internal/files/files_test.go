package files

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io/fs"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/johannesboyne/gofakes3"
	"github.com/johannesboyne/gofakes3/backend/s3mem"

	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
)

// newStore is a store of a test database on the local disk. Its folder is one below a temporary
// one, so that a test can look for what has left it.
func newStore(t *testing.T) (*Store, *pgxpool.Pool, string) {
	t.Helper()

	pool, dir := testutil.NewTestDB(t), filepath.Join(t.TempDir(), "lc_files")
	return New(pool, queries.NewSettingQueries(pool), dir, time.Now), pool, dir
}

// saveSettings changes the settings of the storage.
func saveSettings(t *testing.T, pool *pgxpool.Pool, patch map[string]any) {
	t.Helper()

	if _, err := queries.NewSettingQueries(pool).PatchGlobalSetting(t.Context(), "storage", patch, "storage"); err != nil {
		t.Fatalf("save the settings: %v", err)
	}
}

// useS3 makes an S3 server with a bucket the storage of new files.
func useS3(t *testing.T, pool *pgxpool.Pool) *s3mem.Backend {
	t.Helper()

	bucket := s3mem.New()
	if err := bucket.CreateBucket("acme"); err != nil {
		t.Fatalf("create the bucket: %v", err)
	}
	server := httptest.NewServer(gofakes3.New(bucket).Server())
	t.Cleanup(server.Close)
	saveSettings(t, pool, map[string]any{
		"provider": "s3", "bucket": "acme", "region": "us-east-1", "endpoint": server.URL,
		"access_key_id": "key", "secret_access_key": "secret",
	})
	return bucket
}

func page(data string) In {
	return In{OrgID: testutil.User1.OrganizationID, Kind: KindPage, MIME: "application/pdf", Data: []byte(data), Width: 595.28, Height: 841.89}
}

func put(t *testing.T, s *Store, pool *pgxpool.Pool, in In) File {
	t.Helper()

	f, err := s.Put(t.Context(), pool, in)
	if err != nil {
		t.Fatalf("put: %v", err)
	}
	return f
}

func assertContent(t *testing.T, s *Store, f File, want string) {
	t.Helper()

	data, got, err := s.Open(t.Context(), f.OrgID, f.ID)
	if err != nil || string(data) != want || got.ID != f.ID {
		t.Errorf("open %s: %q, %s, %v, want %q", f.ID, data, got.ID, err, want)
	}
}

// stored reads the bytes of the file without its row.
func stored(t *testing.T, s *Store, f File) error {
	t.Helper()

	_, storage, err := s.backend(t.Context(), s.pool, f.Backend)
	if err != nil {
		t.Fatalf("storage %s: %v", f.Backend, err)
	}
	_, err = storage.get(t.Context(), f.Key, 1<<20)
	return err
}

// filesBelow are all files of the folder.
func filesBelow(t *testing.T, dir string) []string {
	t.Helper()

	var found []string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			found = append(found, path)
		}
		return err
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("list %s: %v", dir, err)
	}
	return found
}

func TestStore_Contract(t *testing.T) {
	for _, provider := range []string{"local", "s3"} {
		t.Run(provider, func(t *testing.T) {
			s, pool, _ := newStore(t)
			if provider == "s3" {
				useS3(t, pool)
			}
			org := testutil.User1.OrganizationID

			first := put(t, s, pool, page("content"))
			sum := sha256.Sum256([]byte("content"))
			if first.Backend != provider || first.Key != org+"/"+first.ID[:2]+"/"+first.ID || first.Size != 7 ||
				!bytes.Equal(first.SHA256, sum[:]) || first.Width != 595.28 {
				t.Errorf("put: %+v", first)
			}
			assertContent(t, s, first, "content")
			if _, _, err := s.Open(t.Context(), testutil.User2.OrganizationID, first.ID); !errors.Is(err, pgx.ErrNoRows) {
				t.Errorf("open for another organization: %v, want no rows", err)
			}

			second := put(t, s, pool, page("content"))
			if second.ID == first.ID || second.Key == first.Key {
				t.Errorf("equal content: %s and %s, want two files", first.Key, second.Key)
			}

			again := page("other")
			again.ID = first.ID
			if _, err := s.Put(t.Context(), pool, again); err == nil {
				t.Error("a second file with the same id was stored")
			}
			assertContent(t, s, first, "content")

			thumb := page("thumb")
			thumb.Kind, thumb.ParentID, thumb.MIME = KindThumb, first.ID, "image/png"
			child := put(t, s, pool, thumb)

			if err := s.Delete(t.Context(), testutil.User2.OrganizationID, first.ID); !errors.Is(err, pgx.ErrNoRows) {
				t.Errorf("delete for another organization: %v, want no rows", err)
			}
			assertContent(t, s, child, "thumb")
			if err := s.Delete(t.Context(), org, first.ID); err != nil {
				t.Fatalf("delete: %v", err)
			}
			for _, gone := range []File{first, child} {
				if _, _, err := s.Open(t.Context(), org, gone.ID); !errors.Is(err, pgx.ErrNoRows) {
					t.Errorf("open a deleted %s: %v, want no rows", gone.Kind, err)
				}
				if err := stored(t, s, gone); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("bytes of a deleted %s: %v, want none", gone.Kind, err)
				}
			}
			assertContent(t, s, second, "content")

			if err := s.Discard(t.Context(), second); err != nil {
				t.Fatalf("discard: %v", err)
			}
			if _, _, err := s.Open(t.Context(), org, second.ID); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("open without bytes: %v, want not exist", err)
			}
		})
	}
}

func TestStore_PathTraversal(t *testing.T) {
	s, pool, dir := newStore(t)
	for _, in := range []In{
		{OrgID: "../..", Kind: KindPage},
		{OrgID: testutil.User1.OrganizationID, Kind: KindPage, ID: "../../etc/passwd"},
		{OrgID: testutil.User1.OrganizationID + "/../..", Kind: KindPage},
	} {
		if _, err := s.Put(t.Context(), pool, in); err == nil {
			t.Errorf("put org %q, id %q: stored", in.OrgID, in.ID)
		}
	}
	if found := filesBelow(t, filepath.Dir(dir)); len(found) != 0 {
		t.Errorf("files after refused requests: %v", found)
	}

	outside := filepath.Join(filepath.Dir(dir), "outside")
	if err := os.WriteFile(outside, []byte("content"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := put(t, s, pool, page("content"))
	for _, key := range []string{"../outside", "../../etc/passwd", outside} {
		if _, err := pool.Exec(t.Context(), `UPDATE file SET storage_key = $1 WHERE id = $2`, key, f.ID); err != nil {
			t.Fatal(err)
		}
		if data, _, err := s.Open(t.Context(), f.OrgID, f.ID); err == nil || data != nil {
			t.Errorf("open the key %q: %q, %v, want an error", key, data, err)
		}
	}
	_ = s.Delete(t.Context(), f.OrgID, f.ID) // the row goes, the file outside stays
	if !slices.Contains(filesBelow(t, filepath.Dir(dir)), outside) {
		t.Error("a file outside of the folder was deleted")
	}
}

func TestStore_ProviderSwitch(t *testing.T) {
	s, pool, _ := newStore(t)
	old := put(t, s, pool, page("on the disk"))

	useS3(t, pool)
	moved := put(t, s, pool, page("in the bucket"))
	if old.Backend != "local" || moved.Backend != "s3" {
		t.Fatalf("backends: %s and %s", old.Backend, moved.Backend)
	}
	assertContent(t, s, old, "on the disk")
	assertContent(t, s, moved, "in the bucket")

	saveSettings(t, pool, map[string]any{"provider": "local"})
	assertContent(t, s, moved, "in the bucket")
	if f := put(t, s, pool, page("again")); f.Backend != "local" {
		t.Errorf("backend after the switch back: %s", f.Backend)
	}
}

func TestStore_CorruptedFile(t *testing.T) {
	s, pool, dir := newStore(t)
	f := put(t, s, pool, page("content"))
	path := filepath.Join(dir, filepath.FromSlash(f.Key))

	for _, content := range []string{"CONTENT", "content and more", "cont", ""} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if data, _, err := s.Open(t.Context(), f.OrgID, f.ID); !errors.Is(err, ErrCorrupted) || data != nil {
			t.Errorf("open %q: %q, %v, want ErrCorrupted", content, data, err)
		}
	}

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Open(t.Context(), f.OrgID, f.ID); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("open a missing file: %v, want not exist", err)
	}
}

func TestStore_LocalModes(t *testing.T) {
	s, pool, dir := newStore(t)
	f := put(t, s, pool, page("content"))

	path := filepath.Join(dir, filepath.FromSlash(f.Key))
	for name, want := range map[string]os.FileMode{path: 0o600, filepath.Dir(path): 0o700, dir: 0o700} {
		info, err := os.Stat(name)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	if found := filesBelow(t, dir); len(found) != 1 {
		t.Errorf("files = %v, want the stored one only", found)
	}
}

func TestStore_CleansTemp(t *testing.T) {
	dir, now := t.TempDir(), time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	for name, age := range map[string]time.Duration{"old": 61 * time.Minute, "new": 59 * time.Minute} {
		path := filepath.Join(dir, tempDir, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, nil, 0o600),
			os.Chtimes(path, now.Add(-age), now.Add(-age))); err != nil {
			t.Fatal(err)
		}
	}

	New(nil, nil, dir, func() time.Time { return now })

	if found := filesBelow(t, dir); len(found) != 1 || filepath.Base(found[0]) != "new" {
		t.Errorf("files = %v, want only the new one", found)
	}
}

func TestStore_RollbackLeavesNothing(t *testing.T) {
	s, pool, dir := newStore(t)
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	f, err := s.Put(t.Context(), tx, page("content"))
	if err != nil {
		t.Fatalf("put: %v", err)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Open(t.Context(), f.OrgID, f.ID); !errors.Is(err, pgx.ErrNoRows) {
		t.Errorf("open after the rollback: %v, want no rows", err)
	}
	if err := s.Discard(t.Context(), f); err != nil {
		t.Fatalf("discard: %v", err)
	}

	orphan := page("content")
	orphan.Kind, orphan.ParentID = KindThumb, "00000000-0000-4000-8000-000000000000"
	if _, err := s.Put(t.Context(), pool, orphan); err == nil {
		t.Error("a picture of a missing page was stored")
	}

	if found := filesBelow(t, dir); len(found) != 0 {
		t.Errorf("files = %v, want none", found)
	}
}

// A caller that holds a transaction holds a connection of the pool. Put must not wait for another
// one: with as many such callers as the pool has connections, all of them would wait for ever. A
// pool with one connection shows it.
func TestStore_PutInTransaction(t *testing.T) {
	for _, provider := range []string{"local", "s3"} {
		t.Run(provider, func(t *testing.T) {
			_, pool, dir := newStore(t)
			// stored are the files that the storage holds.
			stored := func() int { return len(filesBelow(t, dir)) }
			if provider == "s3" {
				bucket := useS3(t, pool)
				stored = func() int {
					list, err := bucket.ListBucket("acme", nil, gofakes3.ListBucketPage{})
					if err != nil {
						t.Fatalf("list the bucket: %v", err)
					}
					return len(list.Contents)
				}
			}
			config := pool.Config()
			config.MaxConns, config.MinConns = 1, 0
			one, err := pgxpool.NewWithConfig(t.Context(), config)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(one.Close)
			s := New(one, queries.NewSettingQueries(one), dir, time.Now)

			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second) // ends a wait that has no other end
			defer cancel()
			tx, err := one.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(context.Background()) }()

			f, err := s.Put(ctx, tx, page("content"))
			if err != nil {
				t.Fatalf("put: %v", err)
			}
			// The database refuses the row, and the transaction cannot be used after that.
			orphan := page("content")
			orphan.Kind, orphan.ParentID = KindThumb, "00000000-0000-4000-8000-000000000000"
			if _, err := s.Put(ctx, tx, orphan); err == nil {
				t.Error("a picture of a missing page was stored")
			}
			if n := stored(); n != 1 {
				t.Errorf("%d files after the refused row, want the first one only", n)
			}

			if err := tx.Rollback(ctx); err != nil {
				t.Fatal(err)
			}
			if err := s.Discard(ctx, f); err != nil {
				t.Fatalf("discard: %v", err)
			}
			if n := stored(); n != 0 {
				t.Errorf("%d files after the rollback, want none", n)
			}
		})
	}
}

// What waits on the disk leaves nothing there.
func TestTemp(t *testing.T) {
	s := Store{dir: filepath.Join(t.TempDir(), "lc_files")}
	file, remove, err := s.Temp()
	if err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 4)
	if _, err := file.WriteString("a picture"); err != nil {
		t.Fatal(err)
	}
	if _, err := file.ReadAt(data, 2); err != nil || string(data) != "pict" {
		t.Errorf("read %q, %v, want the bytes of the place", data, err)
	}
	remove()
	if left, err := os.ReadDir(filepath.Join(s.dir, tempDir)); err != nil || len(left) != 0 {
		t.Errorf("left: %v, %v, want nothing", left, err)
	}
}
