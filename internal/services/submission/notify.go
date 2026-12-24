package submission

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/models"
)

// sendInvitation sends an invitation to a submitter
func (s *Service) sendInvitation(ctx context.Context, submitter *models.Submitter) error {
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

	_ = s.repo.UpdateSubmitterStatus(ctx, submitter.ID, models.SubmitterStatusOpened)
	_ = s.logEvent(ctx, models.EventSubmitterSent, "", "submitter", submitter.ID, nil)

	return nil
}

// sendWebhook delivers a submission event to the account's webhooks
func (s *Service) sendWebhook(ctx context.Context, eventType string, submission *models.Submission) {
	if s.webhooks == nil || submission.AccountID == "" {
		return
	}

	s.webhooks.SendEvent(ctx, submission.AccountID, &models.WebhookEvent{
		Type:      eventType,
		Timestamp: time.Now(),
		Data: map[string]any{
			"submission_id": submission.ID,
			"template_id":   submission.TemplateID,
			"status":        submission.Status,
		},
	})
}

// createNotification creates a notification with common fields
func (s *Service) createNotification(template, subject string, context map[string]any, relatedType, relatedID string) *models.Notification {
	return &models.Notification{
		ID:          uuid.New().String(),
		Type:        models.NotificationTypeEmail,
		Template:    template,
		Subject:     subject,
		Context:     context,
		Status:      models.NotificationStatusPending,
		RelatedType: relatedType,
		RelatedID:   &relatedID,
		CreatedAt:   time.Now(),
	}
}

// logEvent logs an event to the database
func (s *Service) logEvent(ctx context.Context, eventType, actorID, resourceType, resourceID string, metadata map[string]any) error {
	return s.logEventWithIP(ctx, eventType, actorID, resourceType, resourceID, metadata, "")
}

// logEventWithIP logs an event to the database with IP address
func (s *Service) logEventWithIP(ctx context.Context, eventType, actorID, resourceType, resourceID string, metadata map[string]any, ip string) error {
	event := &models.Event{
		ID:           uuid.New().String(),
		Type:         eventType,
		ActorID:      actorID,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		Metadata:     metadata,
		IP:           ip,
		CreatedAt:    time.Now(),
	}

	return s.repo.CreateEvent(ctx, event)
}
