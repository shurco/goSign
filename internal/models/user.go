package models

type UserRole int

const (
	UserRoleUser      UserRole = 1 // Regular user with basic permissions
	UserRoleModerator UserRole = 2 // Moderator with extended permissions
	UserRoleAdmin     UserRole = 3 // Administrator with full access
)

// Profile is what a signed in user knows about themselves
type Profile struct {
	User         ProfileUser         `json:"user"`
	Organization ProfileOrganization `json:"organization"`
	ServerAdmin  bool                `json:"server_admin"`
	// Permissions are the actions of the user in this organization, and server.manage of a server administrator.
	Permissions []string `json:"permissions"`
	// MailReady is false while the server cannot send emails: the sender passes the links on.
	MailReady bool `json:"mail_ready"`
}

// ProfileUser is the person of a profile
type ProfileUser struct {
	ID        string `json:"id"`
	FirstName string `json:"first_name"`
	LastName  string `json:"last_name"`
	Email     string `json:"email"`
	Locale    string `json:"locale"`     // empty until the user chooses one
	TwoFactor bool   `json:"two_factor"` // a code is asked at sign-in
	// RecoveryCodesLeft counts the recovery codes that still work, 0 while 2FA is off.
	RecoveryCodesLeft int `json:"recovery_codes_left"`
	// HasPassword is false for an account that only the sign-in provider opens.
	HasPassword bool `json:"has_password"`
	// OIDC is the link to the sign-in provider of the server, absent without one.
	OIDC *ProfileOIDC `json:"oidc,omitempty"`
}

// ProfileOIDC is the link of the user to the sign-in provider.
type ProfileOIDC struct {
	Label string `json:"label"` // the name of the provider
	Email string `json:"email"` // under which the provider knows the user
}

// ProfileOrganization is the organization the user works in now
type ProfileOrganization struct {
	ID       string           `json:"id"`
	Name     string           `json:"name"`
	Role     OrganizationRole `json:"role"`     // of the user
	Personal bool             `json:"personal"` // the personal one of the user
	Timezone string           `json:"timezone"` // a deadline ends with the day there
}

// UpdateProfile represents a change of the own profile: a missing field stays as it is
type UpdateProfile struct {
	FirstName *string `json:"first_name" validate:"omitempty,min=1,max=100,plain_name"`
	LastName  *string `json:"last_name" validate:"omitempty,min=1,max=100,plain_name"`
	Locale    *string `json:"locale" validate:"omitempty,oneof=en ru es fr de it pt"`
}
