package services

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
)

// brokenSave gives the statement that stores a copy, and everything after it, a context of its own.
type brokenSave struct {
	save   context.Context
	saving bool
}

func (b *brokenSave) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.Contains(data.SQL, "copied AS") {
		b.saving = true
		return b.save
	}
	if b.saving { // the read after the statement
		cancelled, cancel := context.WithCancel(ctx)
		cancel()
		return cancelled
	}
	return ctx
}

func (*brokenSave) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// Both the statement and the read after it fail. The files go only if the statement was certainly
// not sent: else the copy can be in the database.
func TestCloneTemplate_SaveAndReadFail(t *testing.T) {
	expired, cancel := context.WithDeadline(t.Context(), time.Now())
	defer cancel()

	for name, tc := range map[string]struct {
		save    func(t *testing.T) context.Context
		folders int
	}{
		"not sent": {func(*testing.T) context.Context { return expired }, 3},
		"no answer": {func(t *testing.T) context.Context {
			soon, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
			t.Cleanup(cancel)
			return soon
		}, 6},
	} {
		t.Run(name, func(t *testing.T) {
			pool := testutil.NewTestDB(t)
			tx, err := pool.Begin(t.Context())
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			defer func() { _ = tx.Rollback(context.Background()) }()
			// The statement is sent and waits, reading goes on.
			if _, err := tx.Exec(t.Context(), `LOCK TABLE storage_blob IN EXCLUSIVE MODE`); err != nil {
				t.Fatalf("lock: %v", err)
			}
			config := pool.Config()
			config.ConnConfig.Tracer = &brokenSave{save: tc.save(t)}
			broken, err := pgxpool.NewWithConfig(t.Context(), config)
			if err != nil {
				t.Fatalf("connect: %v", err)
			}
			defer broken.Close()
			pages := t.TempDir()
			if err := os.CopyFS(pages, os.DirFS("../../fixtures/pages")); err != nil {
				t.Fatalf("copy pages: %v", err)
			}

			cloner := &TemplateCloner{TemplateQueries: &queries.TemplateQueries{Pool: broken}, PagesDir: pages}
			_, err = cloner.CloneTemplate(t.Context(), testutil.AdminUser.AccountID, "00c95859-98ef-42cd-a801-2023b75a9431", "Copy")
			if !errors.Is(err, context.DeadlineExceeded) {
				t.Errorf("error = %v, want that of the statement", err)
			}
			if folders, err := os.ReadDir(pages); err != nil || len(folders) != tc.folders {
				t.Errorf("%d folders, %v, want %d", len(folders), err, tc.folders)
			}
		})
	}
}
