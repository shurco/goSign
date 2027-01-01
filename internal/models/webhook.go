package models

import "time"

// Webhook represents webhook endpoint for integrations
type Webhook struct {
	ID              string     `json:"id"`
	OrganizationID  string     `json:"organization_id"`
	URL             string     `json:"url"`
	Events          []string   `json:"events"` // ["document.created", "document.completed", etc.]
	Secret          string     `json:"-"`      // signs the deliveries, never goes to a client
	PreviousSecret  string     `json:"-"`      // signs too for a day after a rotation
	SecretSet       bool       `json:"secret_set"`
	Enabled         bool       `json:"enabled"`
	DisabledReason  string     `json:"disabled_reason,omitempty"` // "gone" or "failing" if the server has switched it off
	LastTriggeredAt *time.Time `json:"last_triggered_at,omitempty"`
	FailureCount    int        `json:"failure_count"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// States of a webhook delivery.
const (
	DeliveryPending   = "pending" // a try waits in the queue
	DeliveryDelivered = "delivered"
	DeliveryFailed    = "failed"
)

// WebhookDelivery is one event on its way to one webhook.
type WebhookDelivery struct {
	ID             string            `json:"id"`
	OrganizationID string            `json:"organization_id"`
	WebhookID      string            `json:"webhook_id"`
	EventID        string            `json:"event_id"`
	EventType      string            `json:"event_type"`
	Payload        string            `json:"payload"` // the body, as it is sent
	State          string            `json:"state"`
	Tries          int               `json:"tries"`    // in this round
	Attempts       []DeliveryAttempt `json:"attempts"` // the last ones, the newest at the end
	NextAttemptAt  *time.Time        `json:"next_attempt_at,omitempty"`
	CreatedAt      time.Time         `json:"created_at"`
	DeliveredAt    *time.Time        `json:"delivered_at,omitempty"`
}

// DeliveryAttempt is what one try has done.
type DeliveryAttempt struct {
	At         time.Time `json:"at"`
	Status     int       `json:"status,omitempty"` // the code of the answer, 0 without one
	Error      string    `json:"error,omitempty"`
	DurationMS int64     `json:"duration_ms"`
	Response   string    `json:"response,omitempty"` // the start of the answer
	Manual     bool      `json:"manual,omitempty"`   // asked for by hand while the delivery waited
	// ResponseNotKept is true if the receiver answered and the log does not keep what it said, because
	// the server may send webhooks into its internal network.
	ResponseNotKept bool `json:"response_not_kept,omitempty"`
}

// DeliverySummary is a line of the log of a webhook: a delivery without its body and its tries.
type DeliverySummary struct {
	ID            string     `json:"id"`
	EventID       string     `json:"event_id"`
	EventType     string     `json:"event_type"`
	DocumentID    string     `json:"document_id,omitempty"`
	State         string     `json:"state"`
	Tries         int        `json:"tries"`  // in this round
	Tried         bool       `json:"tried"`  // the log has a try, of this round or of one before
	Status        int        `json:"status"` // the code of the last answer, 0 without one
	CreatedAt     time.Time  `json:"created_at"`
	NextAttemptAt *time.Time `json:"next_attempt_at,omitempty"`
}
