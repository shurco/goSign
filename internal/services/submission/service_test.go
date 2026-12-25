package submission

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/shurco/gosign/internal/models"
)

// inviteNobody is an InvitationSender that always succeeds.
func inviteNobody(context.Context, pgx.Tx, string, string) error { return nil }

// publishNothing is an EventPublisher that always succeeds.
func publishNothing(context.Context, pgx.Tx, string, string, map[string]any) error { return nil }

// Mock repository for testing
type mockRepository struct {
	submissions map[string]*models.Submission
	submitters  map[string]*models.Submitter
	archived    bool
}

func newMockRepository() *mockRepository {
	return &mockRepository{
		submissions: make(map[string]*models.Submission),
		submitters:  make(map[string]*models.Submitter),
	}
}

func (m *mockRepository) InTx(_ context.Context, fn func(Repository, pgx.Tx) error) error {
	return fn(m, nil)
}

func (m *mockRepository) LockSubmission(context.Context, string, string) (bool, error) {
	return m.archived, nil
}

func (m *mockRepository) GetSubmission(ctx context.Context, orgID, id string) (*models.Submission, error) {
	if sub, ok := m.submissions[id]; ok {
		return sub, nil
	}
	return nil, errors.New("submission not found")
}

func (m *mockRepository) GetSubmitters(ctx context.Context, orgID, submissionID string) ([]*models.Submitter, error) {
	var result []*models.Submitter
	for _, sub := range m.submitters {
		if sub.SubmissionID == submissionID {
			result = append(result, sub)
		}
	}
	return result, nil
}

func (m *mockRepository) GetSubmitter(ctx context.Context, orgID, id string) (*models.Submitter, error) {
	if sub, ok := m.submitters[id]; ok {
		return sub, nil
	}
	return nil, errors.New("submitter not found")
}

func (m *mockRepository) CreateSubmitter(ctx context.Context, orgID string, submitter *models.Submitter) error {
	m.submitters[submitter.ID] = submitter
	return nil
}

func (m *mockRepository) UpdateSubmissionState(ctx context.Context, orgID, id string, state SubmissionState) error {
	if sub, ok := m.submissions[id]; ok {
		sub.Status = models.SubmissionStatus(state)
		return nil
	}
	return errors.New("submission not found")
}

func (m *mockRepository) CreateEvent(ctx context.Context, orgID string, event *models.Event) error {
	return nil
}

func (m *mockRepository) CreateSubmission(ctx context.Context, orgID string, submission *models.Submission) error {
	m.submissions[submission.ID] = submission
	return nil
}

func TestResendInvitation(t *testing.T) {
	tests := []struct {
		name        string
		submitterID string
		setupFunc   func(*mockRepository)
		wantErr     bool
	}{
		{
			name:        "submitter with an address",
			submitterID: "submitter1",
			setupFunc: func(repo *mockRepository) {
				repo.submissions["sub1"] = &models.Submission{
					ID:     "sub1",
					Status: models.SubmissionStatus(StateInProgress),
				}
				repo.submitters["submitter1"] = &models.Submitter{
					ID:           "submitter1",
					SubmissionID: "sub1",
					Status:       models.SubmitterStatusPending,
					Email:        "test@example.com",
				}
			},
		},
		{
			name:        "non-existent submitter returns error",
			submitterID: "nonexistent",
			setupFunc:   func(repo *mockRepository) {},
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			repo := newMockRepository()
			tt.setupFunc(repo)

			service := NewService(repo, inviteNobody, publishNothing)

			err := service.ResendInvitation(context.Background(), "org", tt.submitterID)

			if tt.wantErr {
				assert.Error(t, err)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func TestService_Send_SequentialValidation(t *testing.T) {
	tests := []struct {
		name          string
		signingMode   models.SigningMode
		numSubmitters int
		wantErr       bool
		errContains   string
	}{
		{
			name:          "sequential mode with 1 submitter fails",
			signingMode:   models.SigningModeSequential,
			numSubmitters: 1,
			wantErr:       true,
			errContains:   "sequential signing mode requires at least 2 submitters",
		},
		{
			name:          "sequential mode with 2 submitters succeeds",
			signingMode:   models.SigningModeSequential,
			numSubmitters: 2,
			wantErr:       false,
		},
		{
			name:          "parallel mode with 1 submitter succeeds",
			signingMode:   models.SigningModeParallel,
			numSubmitters: 1,
			wantErr:       false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			repo := newMockRepository()

			// Create submission
			submission := &models.Submission{
				ID:          "test-submission",
				TemplateID:  "test-template",
				SigningMode: tt.signingMode,
				Status:      models.SubmissionStatusDraft,
				CreatedAt:   time.Now(),
				UpdatedAt:   time.Now(),
			}
			repo.submissions[submission.ID] = submission

			// Create submitters
			for i := 0; i < tt.numSubmitters; i++ {
				submitter := &models.Submitter{
					ID:           fmt.Sprintf("submitter-%d", i),
					Name:         fmt.Sprintf("Submitter %d", i),
					Email:        fmt.Sprintf("submitter%d@example.com", i),
					SubmissionID: submission.ID,
					Order:        i,
					Status:       models.SubmitterStatusPending,
					CreatedAt:    time.Now(),
					UpdatedAt:    time.Now(),
				}
				repo.submitters[submitter.ID] = submitter
			}

			service := NewService(repo, inviteNobody, publishNothing)
			err := service.Send(context.Background(), "org", submission.ID)

			if tt.wantErr {
				assert.Error(t, err)
				assert.Contains(t, err.Error(), tt.errContains)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// A closed document gets no email, and nobody hears that it was sent.
func TestService_ClosedDocument(t *testing.T) {
	for name, tt := range map[string]struct {
		status   models.SubmissionStatus
		archived bool
		wantErr  error
	}{
		"open":      {models.SubmissionStatusPending, false, nil},
		"completed": {models.SubmissionStatusCompleted, false, ErrClosed},
		"declined":  {models.SubmissionStatusCancelled, false, ErrClosed},
		"archived":  {models.SubmissionStatusInProgress, true, ErrClosed},
	} {
		t.Run(name, func(t *testing.T) {
			repo := newMockRepository()
			repo.archived = tt.archived
			repo.submissions["d"] = &models.Submission{ID: "d", SigningMode: models.SigningModeParallel, Status: tt.status}
			repo.submitters["s"] = &models.Submitter{ID: "s", SubmissionID: "d", Email: "a@example.com", Status: models.SubmitterStatusPending}
			invited, published := 0, 0
			service := NewService(repo,
				func(context.Context, pgx.Tx, string, string) error { invited++; return nil },
				func(context.Context, pgx.Tx, string, string, map[string]any) error { published++; return nil })

			assert.ErrorIs(t, service.Send(t.Context(), "org", "d"), tt.wantErr)
			assert.ErrorIs(t, service.ResendInvitation(t.Context(), "org", "s"), tt.wantErr)
			if tt.wantErr == nil {
				assert.Equal(t, 2, invited)
				assert.Equal(t, 1, published)
				return
			}
			assert.Zero(t, invited)
			assert.Zero(t, published)
			assert.Equal(t, tt.status, repo.submissions["d"].Status)
		})
	}
}

// The last signer can decline while the document is being sent: the lock does not stop that.
func TestService_SendAfterLastDecline(t *testing.T) {
	for _, mode := range []models.SigningMode{models.SigningModeSequential, models.SigningModeParallel} {
		repo := newMockRepository()
		repo.submissions["d"] = &models.Submission{ID: "d", SigningMode: mode, Status: models.SubmissionStatusInProgress}
		repo.submitters["a"] = &models.Submitter{ID: "a", SubmissionID: "d", Email: "a@example.com", Status: models.SubmitterStatusCompleted}
		repo.submitters["b"] = &models.Submitter{ID: "b", SubmissionID: "d", Email: "b@example.com", Status: models.SubmitterStatusDeclined}

		assert.ErrorIs(t, NewService(repo, inviteNobody, publishNothing).Send(t.Context(), "org", "d"), ErrClosed, mode)
	}
}
