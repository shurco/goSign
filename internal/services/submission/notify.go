package submission

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/models"
)

// sendInvitation sends an invitation to a submitter
func (s *Service) sendInvitation(ctx context.Context, orgID string, submitter *models.Submitter) error {
	now := time.Now()
	notification := &models.Notification{
		ID:        uuid.New().String(),
		Type:      models.NotificationTypeEmail,
		Recipient: submitter.Email,
		Template:  "invitation",
		Subject:   "Document for signing",
		Context: map[string]any{
			"submitter_name": submitter.Name,
			"document_name":  "Document",
			"signing_url":    config.Data().AppLink("/s/" + submitter.Slug),
			"company_name":   "goSign",
		},
		Status:      models.NotificationStatusPending,
		ScheduledAt: &now,
		RelatedType: "submitter",
		RelatedID:   &submitter.ID,
		CreatedAt:   now,
	}

	if s.notificationSvc != nil {
		if err := s.notificationSvc.Send(notification); err != nil {
			return fmt.Errorf("failed to send notification: %w", err)
		}
	}

	s.logEvent(ctx, orgID, models.EventSubmitterSent, "", "submitter", submitter.ID)

	return nil
}

// sendWebhook delivers a submission event to the webhooks of the organization
func (s *Service) sendWebhook(ctx context.Context, orgID, eventType string, submission *models.Submission) {
	if s.webhooks == nil {
		return
	}

	s.webhooks.SendEvent(ctx, orgID, &models.WebhookEvent{
		Type:      eventType,
		Timestamp: time.Now(),
		Data: map[string]any{
			"submission_id": submission.ID,
			"template_id":   submission.TemplateID,
			"status":        submission.Status,
		},
	})
}

// logEvent stores an event. The action has already happened, so a failure only goes to the log.
func (s *Service) logEvent(ctx context.Context, orgID, eventType, actorID, resourceType, resourceID string) {
	err := s.repo.CreateEvent(ctx, orgID, &models.Event{
		ID:           uuid.New().String(),
		Type:         eventType,
		ActorID:      actorID,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		CreatedAt:    time.Now(),
	})
	if err != nil {
		log.Error().Err(err).Str("event", eventType).Str("resource_id", resourceID).Msg("Failed to store event")
	}
}
