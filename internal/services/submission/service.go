package submission

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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

// ErrNoEmail means that no signer who should get an invitation has an address.
var ErrNoEmail = errors.New("submission: no signer has an email address")

// ErrClosed means that nobody can sign the document any more, or that the signer has finished.
var ErrClosed = errors.New("submission: the document is closed")

// Repository is an interface for database operations.
// It gives pgx.ErrNoRows if the organization has no such document, signer or template.
type Repository interface {
	// InTx runs fn with a repository inside a transaction. An error of fn undoes everything.
	InTx(ctx context.Context, fn func(repo Repository, tx pgx.Tx) error) error
	CreateSubmission(ctx context.Context, orgID string, submission *models.Submission) error
	// LockSubmission keeps the document as it is until the end of the transaction. Only a signer can
	// still decline.
	LockSubmission(ctx context.Context, orgID, id string) (archived bool, err error)
	GetSubmission(ctx context.Context, orgID, id string) (*models.Submission, error)
	UpdateSubmissionState(ctx context.Context, orgID, id string, state SubmissionState) error
	CreateSubmitter(ctx context.Context, orgID string, submitter *models.Submitter) error
	GetSubmitters(ctx context.Context, orgID, submissionID string) ([]*models.Submitter, error)
	GetSubmitter(ctx context.Context, orgID, id string) (*models.Submitter, error)
	CreateEvent(ctx context.Context, orgID string, event *models.Event) error
}

// EventPublisher tells the webhooks of the organization about an event. They get it only if tx is
// committed.
type EventPublisher func(ctx context.Context, tx pgx.Tx, orgID, eventType string, data map[string]any) error

// InvitationSender puts the email with the link of a signer into the queue. The email goes out only
// if tx is committed.
type InvitationSender func(ctx context.Context, tx pgx.Tx, orgID, submitterID string) error

// Service manages submission workflow. Its methods take the organization of the document first.
type Service struct {
	repo    Repository
	invite  InvitationSender
	publish EventPublisher
}

// NewService creates a new service
func NewService(repo Repository, invite InvitationSender, publish EventPublisher) *Service {
	return &Service{
		repo:    repo,
		invite:  invite,
		publish: publish,
	}
}

// CreateSubmissionInput is input data for creating a submission
type CreateSubmissionInput struct {
	TemplateID  string
	CreatedByID string
	Submitter   SubmitterInput
}

// SubmitterInput is submitter data
type SubmitterInput struct {
	Name  string
	Email string
	Phone string
}

// CreateAndSend creates a document for one signer in the organization of the template and invites
// the signer. Both happen or neither. A signer without an address gets no invitation.
func (s *Service) CreateAndSend(ctx context.Context, orgID string, input CreateSubmissionInput) (*models.Submission, error) {
	submission := &models.Submission{
		ID:          uuid.New().String(),
		TemplateID:  input.TemplateID,
		CreatedByID: input.CreatedByID,
		SigningMode: models.SigningModeParallel, // one signer has nobody to wait for
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}
	var sent *models.Submission
	err := s.repo.InTx(ctx, func(repo Repository, tx pgx.Tx) (err error) {
		if err := create(ctx, repo, orgID, submission, input.Submitter); err != nil {
			return err
		}
		sent, err = s.send(ctx, repo, tx, orgID, submission.ID)
		if errors.Is(err, ErrNoEmail) {
			return nil
		}
		return err
	})
	if err != nil {
		return nil, err
	}

	log.Info().Str("submission_id", submission.ID).Bool("sent", sent != nil).Msg("Submission created")
	return submission, nil
}

func create(ctx context.Context, repo Repository, orgID string, submission *models.Submission, signer SubmitterInput) error {
	if err := repo.CreateSubmission(ctx, orgID, submission); err != nil {
		return fmt.Errorf("failed to create submission: %w", err)
	}
	err := repo.CreateSubmitter(ctx, orgID, &models.Submitter{
		ID:           uuid.New().String(),
		Name:         signer.Name,
		Email:        signer.Email,
		Phone:        signer.Phone,
		Slug:         uuid.New().String(), // Generate unique signing link
		Status:       models.SubmitterStatusPending,
		SubmissionID: submission.ID,
		CreatedAt:    time.Now(),
		UpdatedAt:    time.Now(),
	})
	if err != nil {
		return fmt.Errorf("failed to create submitter: %w", err)
	}
	return createEvent(ctx, repo, orgID, models.EventSubmissionCreated, submission.CreatedByID, submission.ID)
}

// Send invites the signers, changes the status to in progress and tells the webhooks. All of it
// happens or nothing. It gives ErrNoEmail if nobody can be invited, and ErrClosed if nobody can sign.
func (s *Service) Send(ctx context.Context, orgID, submissionID string) error {
	var sent *models.Submission
	err := s.repo.InTx(ctx, func(repo Repository, tx pgx.Tx) (err error) {
		sent, err = s.send(ctx, repo, tx, orgID, submissionID)
		return err
	})
	if err != nil {
		return err
	}

	log.Info().Str("submission_id", submissionID).Str("signing_mode", string(sent.SigningMode)).Msg("Submission sent")
	return nil
}

func (s *Service) send(ctx context.Context, repo Repository, tx pgx.Tx, orgID, submissionID string) (*models.Submission, error) {
	submission, err := lockOpen(ctx, repo, orgID, submissionID)
	if err != nil {
		return nil, err
	}
	submitters, err := repo.GetSubmitters(ctx, orgID, submissionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get submitters: %w", err)
	}
	invited, err := firstToSign(submission.SigningMode, submitters)
	if err != nil {
		return nil, err
	}
	invited = slices.DeleteFunc(invited, func(signer *models.Submitter) bool { return strings.TrimSpace(signer.Email) == "" })
	if len(invited) == 0 {
		return nil, ErrNoEmail
	}

	for _, submitter := range invited {
		if err := s.invite(ctx, tx, orgID, submitter.ID); err != nil {
			return nil, fmt.Errorf("failed to invite submitter %s: %w", submitter.ID, err)
		}
	}
	if err := repo.UpdateSubmissionState(ctx, orgID, submissionID, StateInProgress); err != nil {
		return nil, fmt.Errorf("failed to update submission state: %w", err)
	}
	err = s.publish(ctx, tx, orgID, models.EventSubmissionCreated, map[string]any{
		"submission_id": submission.ID,
		"template_id":   submission.TemplateID,
		"status":        submission.Status,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to publish the event: %w", err)
	}
	return submission, nil
}

// lockOpen returns the document and locks it until the end of the transaction. It gives ErrClosed
// if the document is completed, declined, expired or cancelled.
func lockOpen(ctx context.Context, repo Repository, orgID, submissionID string) (*models.Submission, error) {
	archived, err := repo.LockSubmission(ctx, orgID, submissionID)
	if err != nil {
		return nil, fmt.Errorf("failed to lock submission: %w", err)
	}
	submission, err := repo.GetSubmission(ctx, orgID, submissionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get submission: %w", err)
	}
	// Somebody has declined: the status is cancelled.
	if archived || submission.Status == models.SubmissionStatusCompleted || submission.Status == models.SubmissionStatusCancelled {
		return nil, ErrClosed
	}
	return submission, nil
}

func hasFinished(signer *models.Submitter) bool {
	return signer.Status == models.SubmitterStatusCompleted || signer.Status == models.SubmitterStatusDeclined
}

// firstToSign returns who gets an invitation when the document is sent: everybody who has not signed
// yet, or only the next one if they sign one after another. It gives ErrClosed if nobody is left.
func firstToSign(mode models.SigningMode, submitters []*models.Submitter) ([]*models.Submitter, error) {
	if len(submitters) == 0 {
		return nil, errors.New("no submitters found for submission")
	}
	waiting := slices.DeleteFunc(slices.Clone(submitters), hasFinished)
	if len(waiting) == 0 {
		return nil, ErrClosed // the last one has declined at this moment
	}
	switch mode {
	case models.SigningModeParallel:
		return waiting, nil
	case models.SigningModeSequential:
		if len(submitters) < 2 {
			return nil, errors.New("sequential signing mode requires at least 2 submitters")
		}
		next := slices.MinFunc(waiting, func(a, b *models.Submitter) int { return cmp.Compare(a.Order, b.Order) })
		return []*models.Submitter{next}, nil
	default:
		return nil, fmt.Errorf("unsupported signing mode: %s", mode)
	}
}

// Expire marks submission as expired
func (s *Service) Expire(ctx context.Context, orgID, submissionID string) error {
	if err := s.repo.UpdateSubmissionState(ctx, orgID, submissionID, StateExpired); err != nil {
		return fmt.Errorf("failed to expire submission: %w", err)
	}

	// The document has already expired, so a failure only goes to the log.
	if err := createEvent(ctx, s.repo, orgID, models.EventSubmissionExpired, "", submissionID); err != nil {
		log.Error().Err(err).Str("submission_id", submissionID).Msg("Failed to store event")
	}

	log.Info().Str("submission_id", submissionID).Msg("Submission expired")
	return nil
}

// ResendInvitation resends invitation to a submitter. It gives ErrNoEmail if there is no address, and
// ErrClosed if the signer cannot sign any more.
func (s *Service) ResendInvitation(ctx context.Context, orgID, submitterID string) error {
	err := s.repo.InTx(ctx, func(repo Repository, tx pgx.Tx) error {
		submitter, err := repo.GetSubmitter(ctx, orgID, submitterID)
		if err != nil {
			return fmt.Errorf("failed to get submitter: %w", err)
		}
		if _, err := lockOpen(ctx, repo, orgID, submitter.SubmissionID); err != nil {
			return err
		}
		if submitter, err = repo.GetSubmitter(ctx, orgID, submitterID); err != nil { // may have signed meanwhile
			return fmt.Errorf("failed to get submitter: %w", err)
		}
		if hasFinished(submitter) {
			return ErrClosed
		}
		if strings.TrimSpace(submitter.Email) == "" {
			return ErrNoEmail
		}
		return s.invite(ctx, tx, orgID, submitter.ID)
	})
	if err != nil {
		return err
	}

	log.Info().Str("submitter_id", submitterID).Msg("Invitation resent")
	return nil
}
