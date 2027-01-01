package models

import "time"

// BrandSettings is what an organization has set for its brand. An empty text is not set.
type BrandSettings struct {
	Name        string `json:"name" validate:"max=100"`
	Color       string `json:"color" validate:"omitempty,len=7,hexcolor"` // #rrggbb
	SenderName  string `json:"sender_name" validate:"max=100"`
	ReplyTo     string `json:"reply_to" validate:"omitempty,max=254,email"`
	EmailFooter string `json:"email_footer" validate:"max=1000"`
}

// OrganizationRole represents the role of a user in an organization
type OrganizationRole string

const (
	OrganizationRoleOwner  OrganizationRole = "owner"
	OrganizationRoleAdmin  OrganizationRole = "admin"
	OrganizationRoleMember OrganizationRole = "member"
	OrganizationRoleViewer OrganizationRole = "viewer"
)

// Organization represents an organization
type Organization struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Locale      string    `json:"locale"`
	Personal    bool      `json:"personal"` // made for one user, who always stays its owner
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// UserOrganization is an organization in the list of a user
type UserOrganization struct {
	ID           string           `json:"id"`
	Name         string           `json:"name"`
	Description  string           `json:"description"`
	Role         OrganizationRole `json:"role"`     // of the user
	Personal     bool             `json:"personal"` // the personal one of the user
	MembersCount int              `json:"members_count"`
	Current      bool             `json:"current"` // the user works in it now
	CreatedAt    time.Time        `json:"created_at"`
}

// CreateOrganization represents a new organization
type CreateOrganization struct {
	Name        string `json:"name" validate:"required,max=100,plain_name"`
	Description string `json:"description" validate:"max=500"`
}

// UpdateOrganization represents a change of an organization: a missing field stays as it is
type UpdateOrganization struct {
	Name        *string `json:"name" validate:"omitempty,min=1,max=100,plain_name"`
	Description *string `json:"description" validate:"omitempty,max=500"`
	Locale      *string `json:"locale" validate:"omitempty,oneof=en ru es fr de it pt"`
}

// OrganizationMember represents a member of an organization
type OrganizationMember struct {
	ID             string           `json:"id"`
	OrganizationID string           `json:"organization_id"`
	UserID         string           `json:"user_id"`
	Role           OrganizationRole `json:"role"`
	JoinedAt       time.Time        `json:"joined_at"`
	UpdatedAt      time.Time        `json:"updated_at"`
	// Extended fields (not in DB, populated from joins)
	Email     string `json:"email,omitempty"`
	FirstName string `json:"first_name,omitempty"`
	LastName  string `json:"last_name,omitempty"`
	UserName  string `json:"user_name,omitempty"`
}

// InvitationDetails is what the holder of the link sees before they accept. It has no ids and only
// the address that the link was sent to.
type InvitationDetails struct {
	Email            string           `json:"email"`
	Role             OrganizationRole `json:"role"`
	OrganizationName string           `json:"organization_name"`
	InvitedBy        string           `json:"invited_by"` // the name, empty if the person has none
	ExpiresAt        time.Time        `json:"expires_at"`
}

// OrganizationInvitation represents an invitation to join an organization
type OrganizationInvitation struct {
	ID             string           `json:"id"`
	OrganizationID string           `json:"organization_id"`
	Email          string           `json:"email"`
	Role           OrganizationRole `json:"role"`
	ExpiresAt      time.Time        `json:"expires_at"`
	InvitedByID    string           `json:"invited_by_id"`
	CreatedAt      time.Time        `json:"created_at"`
	AcceptedAt     *time.Time       `json:"accepted_at,omitempty"`
}
