package submission

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/models"
)

// SubmissionState represents submission state
type SubmissionState string

const (
	StateDraft      SubmissionState = "draft"
	StatePending    SubmissionState = "pending"
	StateInProgress SubmissionState = "in_progress"
	StateExpired    SubmissionState = "expired"
)

// Repository is an interface for database operations.
// It gives pgx.ErrNoRows if the organization has no such document, signer or template.
type Repository interface {
	CreateSubmission(ctx context.Context, orgID string, submission *models.Submission) error
	GetSubmission(ctx context.Context, orgID, id string) (*models.Submission, error)
	UpdateSubmissionState(ctx context.Context, orgID, id string, state SubmissionState) error
	CreateSubmitter(ctx context.Context, orgID string, submitter *models.Submitter) error
	GetSubmitters(ctx context.Context, orgID, submissionID string) ([]*models.Submitter, error)
	GetSubmitter(ctx context.Context, orgID, id string) (*models.Submitter, error)
	CreateEvent(ctx context.Context, orgID string, event *models.Event) error
}

// WebhookSender delivers an event to all subscribed webhooks of the organization.
// Implemented by *services.WebhookNotifier.
type WebhookSender interface {
	SendEvent(ctx context.Context, orgID string, event *models.WebhookEvent)
}

// InvitationSender emails a signer the link to a document. The locale can be empty, data is for the
// variables of the email.
type InvitationSender func(ctx context.Context, orgID, locale, to string, data map[string]any) error

// Service manages submission workflow. Its methods take the organization of the document first.
type Service struct {
	repo            Repository
	emailInvitation InvitationSender
	webhooks        WebhookSender
}

// NewService creates a new service
func NewService(repo Repository, emailInvitation InvitationSender, webhooks WebhookSender) *Service {
	return &Service{
		repo:            repo,
		emailInvitation: emailInvitation,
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

	s.logEvent(ctx, orgID, models.EventSubmissionCreated, submission.CreatedByID, "submission", submission.ID)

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
			if err := s.sendInvitation(ctx, orgID, submission, submitter); err != nil {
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
		if err := s.sendInvitation(ctx, orgID, submission, firstSubmitter); err != nil {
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

// Expire marks submission as expired
func (s *Service) Expire(ctx context.Context, orgID, submissionID string) error {
	if err := s.repo.UpdateSubmissionState(ctx, orgID, submissionID, StateExpired); err != nil {
		return fmt.Errorf("failed to expire submission: %w", err)
	}

	s.logEvent(ctx, orgID, models.EventSubmissionExpired, "", "submission", submissionID)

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
	submission, err := s.repo.GetSubmission(ctx, orgID, submitter.SubmissionID)
	if err != nil {
		return fmt.Errorf("failed to get submission: %w", err)
	}

	if err := s.sendInvitation(ctx, orgID, submission, submitter); err != nil {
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
