package queries

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/services/submission"
	"github.com/shurco/gosign/internal/testutil"
)

func TestSubmissionQueries_ForeignOrg(t *testing.T) {
	pool := testutil.NewTestDB(t)
	repo := NewSubmissionRepository(pool)
	ctx, own, foreign := t.Context(), testutil.User1.AccountID, testutil.User2.AccountID
	document, signer := uuid.NewString(), uuid.NewString()

	newSigner := func(id string) *models.Submitter {
		return &models.Submitter{ID: id, SubmissionID: document, Name: "Signer", Slug: uuid.NewString(), CreatedAt: time.Now(), UpdatedAt: time.Now()}
	}
	newEvent := func(resource, id string) *models.Event {
		return &models.Event{ID: uuid.NewString(), Type: "test", ResourceType: resource, ResourceID: id, CreatedAt: time.Now()}
	}
	err := repo.CreateSubmission(ctx, own, &models.Submission{
		ID: document, TemplateID: newTemplate(t, &TemplateQueries{Pool: pool}, own, ""), CreatedAt: time.Now(), UpdatedAt: time.Now(),
	})
	if err != nil {
		t.Fatalf("create submission: %v", err)
	}
	if err := repo.CreateSubmitter(ctx, own, newSigner(signer)); err != nil {
		t.Fatalf("create submitter: %v", err)
	}

	for _, orgID := range []string{foreign, own} { // the foreign one first, before the state changes
		for name, call := range map[string]func() error{
			"get submission":  func() error { _, err := repo.GetSubmission(ctx, orgID, document); return err },
			"update state":    func() error { return repo.UpdateSubmissionState(ctx, orgID, document, submission.StateExpired) },
			"add submitter":   func() error { return repo.CreateSubmitter(ctx, orgID, newSigner(uuid.NewString())) },
			"get submitter":   func() error { _, err := repo.GetSubmitter(ctx, orgID, signer); return err },
			"update status":   func() error { return repo.UpdateSubmitterStatus(ctx, orgID, signer, models.SubmitterStatusDeclined) },
			"update metadata": func() error { return repo.UpdateSubmitterMetadata(ctx, orgID, signer, map[string]any{"a": "b"}) },
			"document event":  func() error { return repo.CreateEvent(ctx, orgID, newEvent("submission", document)) },
			"signer event":    func() error { return repo.CreateEvent(ctx, orgID, newEvent("submitter", signer)) },
		} {
			var want error
			if orgID == foreign {
				want = pgx.ErrNoRows
			}
			if err := call(); !errors.Is(err, want) {
				t.Errorf("%s in %s: %v, want %v", name, orgID, err, want)
			}
		}
	}

	for _, tt := range []struct {
		orgID string
		all   int
	}{{foreign, 0}, {own, 2}} {
		all, err := repo.GetSubmitters(ctx, tt.orgID, document)
		if err != nil || len(all) != tt.all {
			t.Errorf("submitters in %s: %d, %v, want %d", tt.orgID, len(all), err, tt.all)
		}
		ordered, err := repo.GetSubmittersByOrder(ctx, tt.orgID, document, 0)
		if err != nil || len(ordered) != tt.all {
			t.Errorf("submitters by order in %s: %d, %v, want %d", tt.orgID, len(ordered), err, tt.all)
		}
	}
}

func TestCreateEvent_Stored(t *testing.T) {
	pool := testutil.NewTestDB(t)
	repo := NewSubmissionRepository(pool)
	org, document := testutil.User1.AccountID, uuid.NewString()
	err := repo.CreateSubmission(t.Context(), org, &models.Submission{
		ID: document, TemplateID: newTemplate(t, &TemplateQueries{Pool: pool}, org, ""), CreatedAt: time.Now(), UpdatedAt: time.Now(),
	})
	if err != nil {
		t.Fatalf("create submission: %v", err)
	}

	for _, want := range []models.Event{
		{ID: uuid.NewString(), ActorID: testutil.User1.ID, IP: "192.0.2.1", Metadata: map[string]any{"reason": "late"}},
		{ID: uuid.NewString()}, // of a key: no actor
	} {
		want.Type, want.ResourceType, want.ResourceID, want.CreatedAt = "submission.expired", "submission", document, time.Now()
		if err := repo.CreateEvent(t.Context(), org, &want); err != nil {
			t.Fatalf("create event: %v", err)
		}
		var got models.Event
		err := pool.QueryRow(t.Context(), `
			SELECT type, COALESCE(actor_id::text, ''), resource_type, resource_id, metadata_json, COALESCE(host(ip), '') FROM event WHERE id = $1
		`, want.ID).Scan(&got.Type, &got.ActorID, &got.ResourceType, &got.ResourceID, &got.Metadata, &got.IP)
		if err != nil {
			t.Fatalf("read event: %v", err)
		}
		if got.Type != want.Type || got.ActorID != want.ActorID || got.ResourceType != want.ResourceType ||
			got.ResourceID != want.ResourceID || got.Metadata["reason"] != want.Metadata["reason"] || got.IP != want.IP {
			t.Errorf("event = %+v, want %+v", got, want)
		}
	}
}
