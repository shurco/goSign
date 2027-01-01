package queries

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/shurco/firmisto/internal/models"
	"github.com/shurco/firmisto/internal/testutil"
)

// An invitation works only while whoever has sent it may still give its role.
func TestInvitation_InviterLostTheRight(t *testing.T) {
	pool := testutil.NewTestDB(t)
	q := NewOrganizationQueries(pool)
	const address = "second@example.com"

	const inviter = ` WHERE organization_id = $1 AND user_id = $2`
	for name, tt := range map[string]struct {
		role   models.OrganizationRole
		change string
		valid  bool
	}{
		"nothing happens":         {"admin", `SELECT $1::uuid, $2::uuid`, true},
		"removed":                 {"member", `DELETE FROM organization_member` + inviter, false},
		"demoted to member":       {"member", `UPDATE organization_member SET role = 'member'` + inviter, false},
		"administrator, of admin": {"admin", `UPDATE organization_member SET role = 'admin'` + inviter, false},
		"administrator, of lower": {"viewer", `UPDATE organization_member SET role = 'admin'` + inviter, true},
		"account archived":        {"member", `UPDATE "user" SET archived_at = now() WHERE $1::uuid IS NOT NULL AND id = $2`, false},
	} {
		t.Run(name, func(t *testing.T) {
			org := newOrganization(t, pool, testutil.User1.ID)
			invitation := &models.OrganizationInvitation{Email: address, Role: tt.role, ExpiresAt: time.Now().Add(time.Hour), InvitedByID: testutil.User1.ID}
			anyRole := func(models.OrganizationRole) bool { return true }
			if err := q.CreateOrganizationInvitation(t.Context(), org, invitation, anyRole, func(Querier) error { return nil }); err != nil {
				t.Fatalf("invite: %v", err)
			}
			link, err := q.RenewInvitationToken(t.Context(), invitation.ID)
			if err != nil {
				t.Fatalf("link: %v", err)
			}
			if _, err := pool.Exec(t.Context(), tt.change, org, testutil.User1.ID); err != nil {
				t.Fatalf("change: %v", err)
			}
			t.Cleanup(func() {
				if _, err := pool.Exec(context.Background(), `UPDATE "user" SET archived_at = NULL WHERE id = $1`, testutil.User1.ID); err != nil {
					t.Logf("restore: %v", err)
				}
			})

			want := ErrInvitationInvalid
			if tt.valid {
				want = nil
			}
			if err := q.CheckOrganizationInvitation(t.Context(), link.Token, address); !errors.Is(err, want) {
				t.Errorf("check: %v, want %v", err, want)
			}
			if _, err := q.GetOrganizationInvitation(t.Context(), link.Token); !errors.Is(err, want) {
				t.Errorf("preview: %v, want %v", err, want)
			}
			// User2 has another address, so a valid invitation answers with that
			if !tt.valid {
				if _, err := q.AcceptOrganizationInvitation(t.Context(), link.Token, testutil.User2.ID); !errors.Is(err, ErrInvitationInvalid) {
					t.Errorf("accept: %v, want %v", err, ErrInvitationInvalid)
				}
			}
		})
	}
}
