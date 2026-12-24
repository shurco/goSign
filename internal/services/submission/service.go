package submission

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/pkg/notification"
)

// SubmissionState represents submission state
type SubmissionState string

const (
	StateDraft      SubmissionState = "draft"
	StatePending    SubmissionState = "pending"
	StateInProgress SubmissionState = "in_progress"
	StateCompleted  SubmissionState = "completed"
	StateExpired    SubmissionState = "expired"
	StateCancelled  SubmissionState = "cancelled"
)

// Repository is an interface for database operations.
// It gives pgx.ErrNoRows if the organization has no such document, signer or template.
type Repository interface {
	CreateSubmission(ctx context.Context, orgID string, submission *models.Submission) error
	GetSubmission(ctx context.Context, orgID, id string) (*models.Submission, error)
	UpdateSubmissionState(ctx context.Context, orgID, id string, state SubmissionState) error
	CreateSubmitter(ctx context.Context, orgID string, submitter *models.Submitter) error
	GetSubmitters(ctx context.Context, orgID, submissionID string) ([]*models.Submitter, error)
	GetSubmittersByOrder(ctx context.Context, orgID, submissionID string, order int) ([]*models.Submitter, error)
	GetSubmitter(ctx context.Context, orgID, id string) (*models.Submitter, error)
	UpdateSubmitterStatus(ctx context.Context, orgID, id string, status models.SubmitterStatus) error
	CreateEvent(ctx context.Context, orgID string, event *models.Event) error
}

// WebhookSender delivers an event to all subscribed webhooks of the organization.
// Implemented by *services.WebhookNotifier.
type WebhookSender interface {
	SendEvent(ctx context.Context, orgID string, event *models.WebhookEvent)
}

// Service manages submission workflow. Its methods take the organization of the document first.
type Service struct {
	repo            Repository
	notificationSvc *notification.Service
	webhooks        WebhookSender
}

// NewService creates a new service
func NewService(repo Repository, notificationSvc *notification.Service, webhooks WebhookSender) *Service {
	return &Service{
		repo:            repo,
		notificationSvc: notificationSvc,
		webhooks:        webhooks,
	}
}

// CreateSubmissionInput is input data for creating a submission
type CreateSubmissionInput struct {
	TemplateID  string
	CreatedByID string
	SigningMode models.SigningMode
	Submitters  []SubmitterInput
}

// SubmitterInput is submitter data
type SubmitterInput struct {
	Name  string
	Email string
	Phone string
}

// Create creates a new submission in draft status in the organization of the template
func (s *Service) Create(ctx context.Context, orgID string, input CreateSubmissionInput) (*models.Submission, error) {
	// Set default signing mode if not provided
	signingMode := input.SigningMode
	if signingMode == "" {
		signingMode = models.SigningModeSequential
	}

	submission := &models.Submission{
		ID:          uuid.New().String(),
		TemplateID:  input.TemplateID,
		CreatedByID: input.CreatedByID,
		SigningMode: signingMode,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	if err := s.repo.CreateSubmission(ctx, orgID, submission); err != nil {
		return nil, fmt.Errorf("failed to create submission: %w", err)
	}

	// Create submitters with assigned order
	for i, submitterInput := range input.Submitters {
		submitter := &models.Submitter{
			ID:           uuid.New().String(),
			Name:         submitterInput.Name,
			Email:        submitterInput.Email,
			Phone:        submitterInput.Phone,
			Slug:         uuid.New().String(), // Generate unique signing link
			Status:       models.SubmitterStatusPending,
			SubmissionID: submission.ID,
			Order:        i, // Assign sequential order
			CreatedAt:    time.Now(),
			UpdatedAt:    time.Now(),
		}

		if err := s.repo.CreateSubmitter(ctx, orgID, submitter); err != nil {
			return nil, fmt.Errorf("failed to create submitter %d: %w", i, err)
		}
	}

	s.logEvent(ctx, orgID, models.EventSubmissionCreated, submission.CreatedByID, "submission", submission.ID, nil)

	log.Info().Str("submission_id", submission.ID).Str("signing_mode", string(signingMode)).Msg("Submission created")
	return submission, nil
}

// Send sends invitations to submitters and changes status to pending
func (s *Service) Send(ctx context.Context, orgID, submissionID string) error {
	submission, err := s.repo.GetSubmission(ctx, orgID, submissionID)
	if err != nil {
		return fmt.Errorf("failed to get submission: %w", err)
	}

	// Get submitters
	submitters, err := s.repo.GetSubmitters(ctx, orgID, submissionID)
	if err != nil {
		return fmt.Errorf("failed to get submitters: %w", err)
	}

	if len(submitters) == 0 {
		return fmt.Errorf("no submitters found for submission")
	}

	// Validate signing mode requirements
	if submission.SigningMode == models.SigningModeSequential && len(submitters) < 2 {
		return fmt.Errorf("sequential signing mode requires at least 2 submitters")
	}

	// Send invitations based on signing mode
	switch submission.SigningMode {
	case models.SigningModeParallel:
		// Send invitations to all submitters simultaneously
		for _, submitter := range submitters {
			if err := s.sendInvitation(ctx, orgID, submitter); err != nil {
				log.Error().Err(err).Str("submitter_id", submitter.ID).Msg("Failed to send invitation")
				// Continue with other submitters even if one fails
			}
		}
	case models.SigningModeSequential:
		// Send invitation only to the first submitter (order 0)
		firstSubmitter, err := s.getNextSequentialSubmitter(submitters)
		if err != nil {
			return fmt.Errorf("failed to get first sequential submitter: %w", err)
		}
		if err := s.sendInvitation(ctx, orgID, firstSubmitter); err != nil {
			return fmt.Errorf("failed to send invitation: %w", err)
		}
	default:
		return fmt.Errorf("unsupported signing mode: %s", submission.SigningMode)
	}

	// Update submission status
	if err := s.repo.UpdateSubmissionState(ctx, orgID, submissionID, StateInProgress); err != nil {
		return fmt.Errorf("failed to update submission state: %w", err)
	}

	// Send webhook
	s.sendWebhook(ctx, orgID, models.EventSubmissionCreated, submission)

	log.Info().Str("submission_id", submissionID).Str("signing_mode", string(submission.SigningMode)).Msg("Submission sent")
	return nil
}

// Complete finishes signing for a specific submitter
func (s *Service) Complete(ctx context.Context, orgID, submitterID string) error {
	if err := s.repo.UpdateSubmitterStatus(ctx, orgID, submitterID, models.SubmitterStatusCompleted); err != nil {
		return fmt.Errorf("failed to update submitter status: %w", err)
	}

	s.logEvent(ctx, orgID, models.EventSubmitterCompleted, "", "submitter", submitterID, nil)

	// Handle sequential signing - send invitation to next submitter
	if err := s.handleSequentialCompletion(ctx, orgID, submitterID); err != nil {
		log.Error().Err(err).Str("submitter_id", submitterID).Msg("Failed to handle sequential completion")
		// Don't fail the completion, just log the error
	}

	log.Info().Str("submitter_id", submitterID).Msg("Submitter completed")
	return nil
}

// CheckCompletion checks if all submitters completed and finalizes submission
func (s *Service) CheckCompletion(ctx context.Context, orgID, submissionID string) error {
	// Get all submitters
	submitters, err := s.repo.GetSubmitters(ctx, orgID, submissionID)
	if err != nil {
		return fmt.Errorf("failed to get submitters: %w", err)
	}

	// Check if all completed
	for _, submitter := range submitters {
		if submitter.Status != models.SubmitterStatusCompleted {
			return nil
		}
	}

	submission, err := s.repo.GetSubmission(ctx, orgID, submissionID)
	if err != nil {
		return fmt.Errorf("failed to get submission: %w", err)
	}

	if err := s.repo.UpdateSubmissionState(ctx, orgID, submissionID, StateCompleted); err != nil {
		return fmt.Errorf("failed to update submission state: %w", err)
	}

	if submission.CreatedByID != "" && s.notificationSvc != nil {
		n := s.createNotification("completion", "Document completed", map[string]any{
			"document_name": "Document",
			"submission_id": submissionID,
		}, "submission", submissionID)

		_ = s.notificationSvc.Send(n)
	}

	s.sendWebhook(ctx, orgID, models.EventSubmissionCompleted, submission)

	log.Info().Str("submission_id", submissionID).Msg("Submission completed")
	return nil
}

// Decline rejects the signing
func (s *Service) Decline(ctx context.Context, orgID, submitterID, reason string) error {
	if err := s.repo.UpdateSubmitterStatus(ctx, orgID, submitterID, models.SubmitterStatusDeclined); err != nil {
		return fmt.Errorf("failed to update submitter status: %w", err)
	}

	s.logEvent(ctx, orgID, models.EventSubmitterDeclined, "", "submitter", submitterID, map[string]any{"reason": reason})

	log.Info().Str("submitter_id", submitterID).Str("reason", reason).Msg("Submitter declined")
	return nil
}

// HandleDecline handles decline process and notifies creator
func (s *Service) HandleDecline(ctx context.Context, orgID, submissionID, reason string) error {
	submission, err := s.repo.GetSubmission(ctx, orgID, submissionID)
	if err != nil {
		return fmt.Errorf("failed to get submission: %w", err)
	}

	if err := s.repo.UpdateSubmissionState(ctx, orgID, submissionID, StateCancelled); err != nil {
		return fmt.Errorf("failed to update submission state: %w", err)
	}

	if submission.CreatedByID != "" && s.notificationSvc != nil {
		n := s.createNotification("declined", "Document signing declined", map[string]any{
			"document_name": "Document",
			"submission_id": submissionID,
			"reason":        reason,
		}, "submission", submissionID)

		_ = s.notificationSvc.Send(n)
	}

	s.sendWebhook(ctx, orgID, models.EventSubmissionCancelled, submission)

	log.Info().Str("submission_id", submissionID).Str("reason", reason).Msg("Submission declined and cancelled")
	return nil
}

// Expire marks submission as expired
func (s *Service) Expire(ctx context.Context, orgID, submissionID string) error {
	if err := s.repo.UpdateSubmissionState(ctx, orgID, submissionID, StateExpired); err != nil {
		return fmt.Errorf("failed to expire submission: %w", err)
	}

	s.logEvent(ctx, orgID, models.EventSubmissionExpired, "", "submission", submissionID, nil)

	log.Info().Str("submission_id", submissionID).Msg("Submission expired")
	return nil
}

// ResendInvitation resends invitation to a submitter
func (s *Service) ResendInvitation(ctx context.Context, orgID, submitterID string) error {
	submitter, err := s.repo.GetSubmitter(ctx, orgID, submitterID)
	if err != nil {
		return fmt.Errorf("failed to get submitter: %w", err)
	}

	// Ensure the parent submission still exists before resending.
	if _, err := s.repo.GetSubmission(ctx, orgID, submitter.SubmissionID); err != nil {
		return fmt.Errorf("failed to get submission: %w", err)
	}

	if err := s.sendInvitation(ctx, orgID, submitter); err != nil {
		return fmt.Errorf("failed to send invitation: %w", err)
	}

	now := time.Now()
	submitter.SentAt = &now

	log.Info().Str("submitter_id", submitterID).Msg("Invitation resent")
	return nil
}

// getNextSequentialSubmitter returns the next submitter in sequential order
func (s *Service) getNextSequentialSubmitter(submitters []*models.Submitter) (*models.Submitter, error) {
	// Sort submitters by order
	for _, submitter := range submitters {
		if submitter.Order == 0 {
			return submitter, nil
		}
	}
	return nil, fmt.Errorf("no submitter with order 0 found")
}

// handleSequentialCompletion sends invitation to the next submitter in sequential mode
func (s *Service) handleSequentialCompletion(ctx context.Context, orgID, submitterID string) error {
	// Get the completed submitter
	completedSubmitter, err := s.repo.GetSubmitter(ctx, orgID, submitterID)
	if err != nil {
		return fmt.Errorf("failed to get completed submitter: %w", err)
	}

	// Get submission to check signing mode
	submission, err := s.repo.GetSubmission(ctx, orgID, completedSubmitter.SubmissionID)
	if err != nil {
		return fmt.Errorf("failed to get submission: %w", err)
	}

	// Only handle sequential mode
	if submission.SigningMode != models.SigningModeSequential {
		return nil
	}

	// Find the next submitter in order
	nextOrder := completedSubmitter.Order + 1
	nextSubmitters, err := s.repo.GetSubmittersByOrder(ctx, orgID, completedSubmitter.SubmissionID, nextOrder)
	if err != nil {
		return fmt.Errorf("failed to get next submitters: %w", err)
	}

	if len(nextSubmitters) == 0 {
		// No more submitters, check if submission is complete
		return s.CheckCompletion(ctx, orgID, completedSubmitter.SubmissionID)
	}

	// Send invitation to the next submitter
	nextSubmitter := nextSubmitters[0]
	if err := s.sendInvitation(ctx, orgID, nextSubmitter); err != nil {
		return fmt.Errorf("failed to send invitation to next submitter: %w", err)
	}

	log.Info().
		Str("submission_id", submission.ID).
		Str("completed_submitter_id", submitterID).
		Str("next_submitter_id", nextSubmitter.ID).
		Int("next_order", nextOrder).
		Msg("Sequential invitation sent to next submitter")

	return nil
}
