package submission

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/models"
)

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

// createEvent stores an event of a document.
func createEvent(ctx context.Context, repo Repository, orgID, eventType, actorID, submissionID string) error {
	return repo.CreateEvent(ctx, orgID, &models.Event{
		ID:           uuid.New().String(),
		Type:         eventType,
		ActorID:      actorID,
		ResourceType: "submission",
		ResourceID:   submissionID,
		CreatedAt:    time.Now(),
	})
}
