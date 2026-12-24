package models

type UserRole int

const (
	UserRoleUser      UserRole = 1 // Regular user with basic permissions
	UserRoleModerator UserRole = 2 // Moderator with extended permissions
	UserRoleAdmin     UserRole = 3 // Administrator with full access
)
