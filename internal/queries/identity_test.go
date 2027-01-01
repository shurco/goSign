package queries

import (
	"errors"
	"testing"
)

// The invitation may be revoked between the check of the sign-in and the creation of the account.
func TestCreateIdentityUser_InvitationGone(t *testing.T) {
	q, _ := emptyUserQueries(t)
	createTestUser(t, q, "admin@example.com")
	person := IdentityUser{Issuer: "https://id.example.com", Subject: "s-1", Email: "new@example.com", NeedsInvitation: true}

	if _, err := q.CreateIdentityUser(t.Context(), person); !errors.Is(err, ErrInvitationInvalid) {
		t.Errorf("CreateIdentityUser = %v, want ErrInvitationInvalid", err)
	}
	if _, err := q.GetUserByEmail(t.Context(), person.Email); err == nil {
		t.Error("the account is there")
	}
}
