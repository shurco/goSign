package services

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/testutil"
)

// saveLimit limits the time that the client waits for the statement that stores a copy.
type saveLimit struct {
	time.Duration
	cancel context.CancelFunc
}

func (l *saveLimit) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if strings.Contains(data.SQL, "copied AS") {
		ctx, l.cancel = context.WithTimeout(ctx, l.Duration)
	}
	return ctx
}

func (l *saveLimit) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {
	if l.cancel != nil {
		l.cancel()
	}
}

// The files of a copy go only if it is certain that the copy is not stored.
func TestCloneTemplate_SaveFails(t *testing.T) {
	for name, tc := range map[string]struct {
		limit   time.Duration
		trigger string // runs in the server before the copy is stored
		stored  int
	}{
		"not sent":  {0, "", 0},
		"refused":   {time.Minute, `RAISE EXCEPTION 'no';`, 0},
		"no answer": {300 * time.Millisecond, `PERFORM pg_sleep(5); EXCEPTION WHEN query_canceled THEN PERFORM pg_sleep(1);`, 1},
	} {
		t.Run(name, func(t *testing.T) {
			pool := testutil.NewTestDB(t)
			_, err := pool.Exec(t.Context(), `
				CREATE FUNCTION hinder() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN BEGIN `+tc.trigger+` END; RETURN NEW; END $$;
				CREATE TRIGGER hinder BEFORE INSERT ON template FOR EACH ROW EXECUTE FUNCTION hinder();
			`)
			if err != nil {
				t.Fatalf("create trigger: %v", err)
			}
			config := pool.Config()
			config.ConnConfig.Tracer = &saveLimit{Duration: tc.limit}
			limited, err := pgxpool.NewWithConfig(t.Context(), config)
			if err != nil {
				t.Fatalf("connect: %v", err)
			}
			defer limited.Close()
			pages := t.TempDir()
			if err := os.CopyFS(pages, os.DirFS("../../fixtures/pages")); err != nil {
				t.Fatalf("copy pages: %v", err)
			}

			cloner := &TemplateCloner{TemplateQueries: &queries.TemplateQueries{Pool: limited}, PagesDir: pages}
			if _, err := cloner.CloneTemplate(t.Context(), testutil.AdminUser.OrganizationID, "00c95859-98ef-42cd-a801-2023b75a9431", "Copy"); err == nil {
				t.Error("no error, want that of the statement")
			}

			stored := 0
			for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
				if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM template WHERE name = 'Copy'`).Scan(&stored); err != nil {
					t.Fatalf("count copies: %v", err)
				}
				if stored == tc.stored {
					break
				}
			}
			folders, err := os.ReadDir(pages)
			if err != nil || stored != tc.stored || len(folders) != 3*(1+tc.stored) {
				t.Errorf("%d copies with %d folders in all, %v, want %d with 3 each", stored, len(folders), err, tc.stored)
			}
		})
	}
}
