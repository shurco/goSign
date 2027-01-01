package models

import "time"

// SignIn represents user login request
type SignIn struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,max=128"`
}

// SignUp represents user registration request
type SignUp struct {
	Email     string `json:"email" validate:"required,email,min=5,max=255"`
	Password  string `json:"password" validate:"required,min=8,bcrypt"`
	FirstName string `json:"first_name" validate:"required,min=1,max=100,plain_name"`
	LastName  string `json:"last_name" validate:"required,min=1,max=100,plain_name"`

	// InvitationToken is from the link of an invitation. A bad one does not stop the sign-up.
	InvitationToken string `json:"invitation_token,omitempty"`
}

// Setup creates the administrator of a new server.
type Setup struct {
	Token string `json:"token" validate:"required,max=128"` // from the setup link in the log of the server
	SignUp
}

// ForgotPassword represents password reset request
type ForgotPassword struct {
	Email string `json:"email" validate:"required,email,max=255"`
}

// ResetPassword represents password reset confirmation
type ResetPassword struct {
	Token       string `json:"token" validate:"required,min=32,max=255"`
	NewPassword string `json:"new_password" validate:"required,min=8,bcrypt"`
}

// ChangePassword represents a change of the own password
type ChangePassword struct {
	CurrentPassword string `json:"current_password" validate:"required,max=128"`
	NewPassword     string `json:"new_password" validate:"required,min=8,bcrypt"`
}

// ChangeEmail represents a request for another email address
type ChangeEmail struct {
	Password string `json:"password" validate:"required,max=128"`
	NewEmail string `json:"new_email" validate:"required,email,min=5,max=255"`
}

// EmailLink represents the token from a link in an email
type EmailLink struct {
	Token string `json:"token" validate:"required,min=32,max=255"`
}

// SetupTwoFactor asks for a new secret for an authenticator app. An account without a password
// confirms through the sign-in provider instead.
type SetupTwoFactor struct {
	Password     string `json:"password,omitempty" validate:"required_without=Confirmation,max=128"`
	Confirmation string `json:"confirmation,omitempty" validate:"max=64"`
}

// TwoFactorProof is both factors: turning 2FA on or off and new recovery codes need them. The code is
// one of the app; a recovery code also does, except for turning 2FA on. An account without a password
// confirms through the sign-in provider instead.
type TwoFactorProof struct {
	Password     string `json:"password,omitempty" validate:"required_without=Confirmation,max=128"`
	Confirmation string `json:"confirmation,omitempty" validate:"max=64"`
	Code         string `json:"code" validate:"required,max=32"`
}

// TwoFactorChallenge is the second step of a sign-in. The code is one of the app or a recovery code.
type TwoFactorChallenge struct {
	Challenge string `json:"challenge" validate:"required,max=64"`
	Code      string `json:"code" validate:"required,max=32"`
}

// TwoFactorSetupResponse represents 2FA setup response
type TwoFactorSetupResponse struct {
	Secret string `json:"secret"`
	QRCode string `json:"qr_code"` // Base64 encoded QR code image
}

// RecoveryCodes are shown once: the database keeps only their hashes.
type RecoveryCodes struct {
	RecoveryCodes []string `json:"recovery_codes"`
}

// AuthMethods are the ways to sign in on this server.
type AuthMethods struct {
	Password bool          `json:"password"`       // false: only the administrator of the server
	OIDC     *AuthProvider `json:"oidc,omitempty"` // absent without a provider
	// Registration is true while anybody can sign up; absent while it takes an invitation.
	Registration bool `json:"registration,omitempty"`
}

// AuthProvider is the provider of the sign-in, as the sign-in page names it.
type AuthProvider struct {
	Label string `json:"label"`
}

// OIDCExchange takes the sign-in that the way back from the provider has prepared.
type OIDCExchange struct {
	Code string `json:"code" validate:"required,max=64"`
}

// Session is one sign-in of the own account, as the list of sessions shows it.
type Session struct {
	ID         string    `json:"id"`
	UserAgent  string    `json:"user_agent"`
	IP         string    `json:"ip"`
	City       string    `json:"city,omitempty"` // of the IP, absent while geolocation does not know it
	Method     string    `json:"method"`         // "password" or "oidc"
	CreatedAt  time.Time `json:"created_at"`
	LastSeenAt time.Time `json:"last_seen_at"`
	ExpiresAt  time.Time `json:"expires_at"`
	Current    bool      `json:"current"` // the one that asks
}
