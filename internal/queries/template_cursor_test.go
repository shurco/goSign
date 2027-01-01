package queries

import (
	"errors"
	"testing"
)

// A cursor that PostgreSQL could not read is refused before the query.
func TestParseTemplateCursor_Forged(t *testing.T) {
	const id = "00000000-0000-4000-8000-000000000001"
	cursor := func(value, id string) string {
		return templateCursor{SortBy: "created_at", Order: "desc", Value: value, ID: id}.text()
	}

	if _, err := parseTemplateCursor(cursor("0000-01-01 00:00:00", id), "created_at", "desc"); !errors.Is(err, ErrCursor) {
		t.Errorf("the year 0: %v, want ErrCursor", err)
	}
	got, err := parseTemplateCursor(cursor("2027-01-01 00:00:00", "urn:uuid:"+id), "created_at", "desc")
	if err != nil || got.ID != id {
		t.Errorf("id = %q, %v, want %q", got.ID, err, id)
	}
}
