package docform

import "time"

// Fixed is the values of the author that a document shows before the role signs it: those of the
// read-only fields that are visible and not disabled, by field id, as Validate takes them. Own is the
// draft of the signer and others are the answers of those who have signed: they only decide what the
// rules show, none of them is in the result. The date of signing is not known before the signing, so
// its field has no value. The fields of each role are decided as at its signing, with the values of the author
// of that role among the answers.
func Fixed(f Form, roleID string, own, others map[string]any, now time.Time) map[string]any {
	fixed := map[string]any{}
	for _, role := range f.Roles {
		draft := others // of one that has signed, the answers are there
		if role.ID == roleID {
			draft = own
		}
		states := States(f, f.answers(role.ID, draft, others, now))
		for _, field := range f.Fields {
			state := states[field.ID]
			if field.RoleID == role.ID && field.ReadOnly && field.Default != SigningDate && state.Visible && !state.Disabled {
				fixed[field.ID] = field.Default
			}
		}
	}
	return fixed
}
