package export_test

import (
	"crypto/rand"
	"runtime"
	"runtime/debug"
	"testing"
	"time"
	"uuid"

	"github.com/shurco/firmisto/internal/export"
	"github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/signing"
	"github.com/shurco/firmisto/internal/testutil"
)

// The archive of 2,000 documents is far larger than what the build may hold in memory.
func TestExport_MemoryBounded(t *testing.T) {
	const documents, fileSize, limit = 2000, 128 << 10, 64 << 20

	pool, org := testutil.NewTestDB(t), testutil.User1.OrganizationID
	store := files.New(pool, queries.NewSettingQueries(pool), t.TempDir(), time.Now)
	data := make([]byte, fileSize) // random, so that compression does not hide a copy
	_, _ = rand.Read(data)
	signed, err := store.Put(t.Context(), pool, files.In{OrgID: org, Kind: files.KindSigned, MIME: "application/pdf", Data: data})
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(t.Context(), `
		INSERT INTO document (organization_id, title, locale, status, snapshot, snapshot_sha256, sent_at, finished_at, file_id)
		SELECT $1, 'Bulk ' || n, 'en', 'completed', '{"version":1}', '\x00', now(), now(), $2 FROM generate_series(1, $3) n
	`, org, signed.ID, documents)
	if err != nil {
		t.Fatal(err)
	}

	service := export.New(pool, store, signing.New(pool, signing.Options{}))
	job := jobs.Export{OrgID: org, ExportID: uuid.New().String()}
	if _, err := service.Request(t.Context(), org, job.ExportID, "", queries.ExportFilter{States: []string{"completed"}}); err != nil {
		t.Fatal(err)
	}

	defer debug.SetGCPercent(debug.SetGCPercent(20))
	var memory runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&memory)
	start, peak := memory.HeapAlloc, memory.HeapAlloc
	stop, sampled := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(sampled)
		for {
			select {
			case <-stop:
				return
			case <-time.After(20 * time.Millisecond):
				var now runtime.MemStats
				runtime.ReadMemStats(&now)
				peak = max(peak, now.HeapAlloc)
			}
		}
	}()
	err = service.Run(t.Context(), jobs.Job{Attempt: 1}, job)
	close(stop)
	<-sampled
	if err != nil {
		t.Fatal(err)
	}

	e, err := queries.NewExportQueries(pool).Get(t.Context(), org, job.ExportID)
	if err != nil || e.State != "ready" || e.Done != documents || e.Size < documents*fileSize {
		t.Fatalf("export = %+v, %v, want %d documents", e, err, documents)
	}
	if grown := peak - start; grown > limit {
		t.Errorf("the heap grew by %d MB for an archive of %d MB, want at most %d", grown>>20, e.Size>>20, limit>>20)
	}
}
