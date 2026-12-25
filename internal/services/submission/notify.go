package submission

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/shurco/gosign/internal/models"
)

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
