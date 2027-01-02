package signing

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/shurco/firmisto/internal/queries"
)

// Defaults are the deadline and the reminders of a new document, as an organization has set them.
// They are in organization.settings under the key documents.
type Defaults struct {
	ExpireDays   int   `json:"expire_days"`   // from the creation to the deadline, 0 for no deadline
	ReminderDays []int `json:"reminder_days"` // days after the invitation, empty for no reminders
}

// BuiltInDefaults are those of an organization that has set nothing.
func BuiltInDefaults() Defaults { return Defaults{ExpireDays: 30, ReminderDays: []int{3, 7}} }

const (
	maxDays      = 365
	maxReminders = 10
)

// checkReminderDays returns the days sorted, each once, and never nil.
func checkReminderDays(days []int) ([]int, error) {
	sorted := append([]int{}, days...)
	slices.Sort(sorted)
	sorted = slices.Compact(sorted)
	if len(sorted) > maxReminders || len(sorted) > 0 && (sorted[0] < 1 || sorted[len(sorted)-1] > maxDays) {
		return nil, fieldsInvalid("The reminders are wrong", map[string]string{"reminder_days": "Give at most 10 days, each from 1 to 365"})
	}
	return sorted, nil
}

// Defaults reads those of the organization.
func (s *Service) Defaults(ctx context.Context, orgID string) (Defaults, error) {
	return readDefaults(ctx, s.pool, orgID)
}

func readDefaults(ctx context.Context, q queries.Querier, orgID string) (Defaults, error) {
	// Bytes: a scan into the struct would clear the built-in values before it reads the stored ones.
	var stored []byte
	err := q.QueryRow(ctx, `SELECT coalesce(settings->'documents', '{}') FROM organization WHERE id = $1`, orgID).Scan(&stored)
	if err != nil {
		return Defaults{}, notFound(err)
	}
	d := BuiltInDefaults() // what is not stored stays
	return d, json.Unmarshal(stored, &d)
}

// SetDefaults stores those of the organization. Documents that exist keep what they have.
func (s *Service) SetDefaults(ctx context.Context, orgID string, d Defaults) (err error) {
	if d.ExpireDays < 0 || d.ExpireDays > maxDays {
		return fieldsInvalid("The deadline is wrong", map[string]string{"expire_days": "Give 0 for no deadline, or at most 365 days"})
	}
	if d.ReminderDays, err = checkReminderDays(d.ReminderDays); err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `UPDATE organization SET settings = jsonb_set(settings, '{documents}', $2) WHERE id = $1`, orgID, d)
	return err
}

// applyDefaults gives a new document the deadline and the reminders that the request leaves out. An
// explicit value wins, and so does an explicit "no deadline".
func (s *Service) applyDefaults(ctx context.Context, q queries.Querier, orgID string, in *CreateInput) error {
	d, err := readDefaults(ctx, q, orgID)
	if err != nil {
		return err
	}
	if in.ReminderDays == nil {
		in.ReminderDays = d.ReminderDays
	}
	if in.ExpiresAt == nil && !in.NoDeadline && d.ExpireDays > 0 {
		deadline := s.opts.Now().AddDate(0, 0, d.ExpireDays)
		in.ExpiresAt = &deadline
	}
	return nil
}
