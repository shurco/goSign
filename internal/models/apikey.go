package models

import "time"

// APIKey represents an API key for authentication
type APIKey struct {
	ID             string     `json:"id" db:"id"`
	OrganizationID string     `json:"organization_id" db:"organization_id"`
	Name           string     `json:"name" db:"name"`
	KeyHash        string     `json:"-" db:"key_hash"` // not exported to JSON
	Enabled        bool       `json:"enabled" db:"enabled"`
	LastUsedAt     *time.Time `json:"last_used_at,omitempty" db:"last_used_at"`
	ExpiresAt      *time.Time `json:"expires_at,omitempty" db:"expires_at"`
	CreatedAt      time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at" db:"updated_at"`
	// Role is what the key may do: viewer, member or admin.
	Role OrganizationRole `json:"role" db:"role"`
	// Hint is the last four characters of the key, empty for a key from before it was kept.
	Hint string `json:"hint" db:"hint"`
}
