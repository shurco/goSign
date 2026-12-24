package server

import (
	"context"
	"fmt"

	"github.com/shurco/gosign/internal/models"
	"github.com/shurco/gosign/internal/services/submission"
)

type simpleSubmissionRepository struct {
	submissionRepo submission.Repository
}

func (r *simpleSubmissionRepository) List(page, pageSize int, filters map[string]string) ([]models.Submission, int, error) {
	return []models.Submission{}, 0, nil
}

func (r *simpleSubmissionRepository) Get(id string) (*models.Submission, error) {
	if r.submissionRepo == nil {
		return nil, fmt.Errorf("submission repository not initialized")
	}
	return r.submissionRepo.GetSubmission(context.Background(), id)
}
