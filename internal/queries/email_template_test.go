package queries

import (
	"slices"
	"testing"

	"github.com/shurco/firmisto/internal/testutil"
)

func TestEmailTemplates_Organization(t *testing.T) {
	q := &EmailTemplateQueries{Pool: testutil.NewTestDB(t)}
	org, other := testutil.User1.OrganizationID, testutil.User2.OrganizationID
	assert := func(step, orgID string, want ...string) {
		t.Helper()
		all, err := q.GetEmailTemplates(t.Context(), orgID, []string{"base", "invitation"}, []string{"en", "ru"})
		if err != nil {
			t.Fatalf("%s: %v", step, err)
		}
		var got []string
		for _, template := range all {
			got = append(got, template.Name+"/"+template.Locale+": "+template.Subject+" "+template.Content)
			if !template.Custom || template.UpdatedAt == nil {
				t.Errorf("%s: %+v, want a custom one with a time", step, template)
			}
		}
		if slices.Sort(got); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", step, got, want)
		}
	}
	save := func(orgID, name, locale, content string) {
		t.Helper()
		if err := q.SaveEmailTemplate(t.Context(), orgID, name, locale, "Subject", content); err != nil {
			t.Fatalf("save %s/%s: %v", name, locale, err)
		}
	}

	assert("nothing written", org)
	save(org, "invitation", "en", "first")
	save(org, "invitation", "en", "second")
	save(org, "invitation", "ru", "second")
	save(org, "reminder", "en", "not asked for")
	save(org, "base", "de", "not asked for")
	save(other, "invitation", "en", "foreign")
	assert("saved", org, "invitation/en: Subject second", "invitation/ru: Subject second")
	assert("other organization", other, "invitation/en: Subject foreign")

	for range 2 { // what is not there is deleted too
		if err := q.DeleteEmailTemplate(t.Context(), org, "invitation", "en"); err != nil {
			t.Fatalf("delete: %v", err)
		}
	}
	assert("deleted", org, "invitation/ru: Subject second")
	assert("other organization keeps its own", other, "invitation/en: Subject foreign")
}
