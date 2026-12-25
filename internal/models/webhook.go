package models

import "time"

// Webhook represents webhook endpoint for integrations
type Webhook struct {
	ID              string     `json:"id"`
	OrganizationID  string     `json:"organization_id"`
	URL             string     `json:"url"`
	Events          []string   `json:"events"` // ["submission.created", "submission.completed", etc.]
	Secret          string     `json:"-"`      // signs the deliveries, never goes to a client
	SecretSet       bool       `json:"secret_set"`
	Enabled         bool       `json:"enabled"`
	LastTriggeredAt *time.Time `json:"last_triggered_at,omitempty"`
	FailureCount    int        `json:"failure_count"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}
