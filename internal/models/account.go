package models

import "time"

// BrandingSettings extended configuration
type BrandingSettings struct {
	// Basic
	LogoURL     string `json:"logo_url,omitempty"`
	FaviconURL  string `json:"favicon_url,omitempty"`
	CompanyName string `json:"company_name,omitempty"`

	// Colors
	PrimaryColor    string `json:"primary_color,omitempty"`    // #4F46E5
	SecondaryColor  string `json:"secondary_color,omitempty"`  // #6366F1
	AccentColor     string `json:"accent_color,omitempty"`     // #10B981
	BackgroundColor string `json:"background_color,omitempty"` // #FFFFFF
	TextColor       string `json:"text_color,omitempty"`       // #111827

	// Typography
	FontFamily string `json:"font_family,omitempty"` // 'Inter', 'Roboto', etc.
	FontURL    string `json:"font_url,omitempty"`    // Google Fonts URL

	// Signing Page
	SigningPageTheme string `json:"signing_page_theme,omitempty"` // 'default', 'minimal', 'corporate'
	ShowPoweredBy    bool   `json:"show_powered_by"`              // default: true
	CustomCSS        string `json:"custom_css,omitempty"`         // Advanced customization

	// Email Templates
	EmailHeaderURL  string `json:"email_header_url,omitempty"`
	EmailFooterText string `json:"email_footer_text,omitempty"`
	EmailTheme      string `json:"email_theme,omitempty"` // 'default', 'minimal', 'corporate'

	// Custom Domain
	CustomDomain string `json:"custom_domain,omitempty"`

	// Legal
	TermsURL   string `json:"terms_url,omitempty"`
	PrivacyURL string `json:"privacy_url,omitempty"`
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
	Name        string `json:"name" validate:"required,max=100"`
	Description string `json:"description" validate:"max=500"`
}

// UpdateOrganization represents a change of an organization: a missing field stays as it is
type UpdateOrganization struct {
	Name        *string `json:"name" validate:"omitempty,min=1,max=100"`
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
	Token          string           `json:"-"` // set only for a new invitation, the database keeps its hash
	ExpiresAt      time.Time        `json:"expires_at"`
	InvitedByID    string           `json:"invited_by_id"`
	CreatedAt      time.Time        `json:"created_at"`
	AcceptedAt     *time.Time       `json:"accepted_at,omitempty"`
}
