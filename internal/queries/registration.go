package queries

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// RegistrationSetting is the global setting that tells who may sign up without an invitation.
const RegistrationSetting = "registration"

// The values of the field "mode" of RegistrationSetting.
const (
	RegistrationInvite = "invite" // nobody, which is also so without the setting
	RegistrationOpen   = "open"   // anybody
)

// Registration returns RegistrationInvite or RegistrationOpen.
func (q *SettingQueries) Registration(ctx context.Context) (string, error) {
	value, err := q.GetGlobalSetting(ctx, RegistrationSetting)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if value["mode"] == RegistrationOpen {
		return RegistrationOpen, nil
	}
	return RegistrationInvite, nil
}
