package signing

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestCompletedBrand(t *testing.T) {
	completed := func(body string) []chainEvent {
		return []chainEvent{{Event: Event{Type: EventDocumentCompleted, Body: json.RawMessage(body)}}}
	}
	for name, tt := range map[string]struct {
		events []chainEvent
		want   *Brand
	}{
		"no such event": {nil, nil},
		// A document that was completed before the brand was kept.
		"without data": {completed(`{"data":null}`), nil},
		"with a brand": {completed(`{"data":{"brand":{"name":"Acme","color":"#123456"}}}`), &Brand{Name: "Acme", Color: "#123456"}},
	} {
		got, err := completedBrand(tt.events)
		if err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %+v, %v, want %+v", name, got, err, tt.want)
		}
	}
}

// Without a brand the journal keeps the name of the organization.
func TestEvidence_BrandOfTheCompletion(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.signed()
	name := d.text(`SELECT name FROM organization WHERE id = $1`, doc.OrganizationID)
	d.exec(`UPDATE organization SET name = 'Later' WHERE id = $1`, doc.OrganizationID)

	if got := d.evidence(doc.ID).Brand; got == nil || *got != (Brand{Name: name}) {
		t.Errorf("brand = %+v, want the name %q", got, name)
	}
}
