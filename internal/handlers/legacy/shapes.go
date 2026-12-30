package legacy

import (
	"cmp"
	"encoding/json"
	"slices"
	"time"

	"github.com/shurco/gosign/internal/config"
	"github.com/shurco/gosign/internal/docform"
	"github.com/shurco/gosign/internal/queries"
	"github.com/shurco/gosign/internal/signing"
)

// The states that the old pages know.
const (
	pending    = "pending"
	inProgress = "in_progress"
	cancelled  = "cancelled"
	completed  = "completed"
)

type link struct {
	SubmitterID string `json:"submitter_id"`
	Slug        string `json:"slug"`
	DirectURL   string `json:"direct_url"`
}

// listItem is a document in the list.
type listItem struct {
	SubmissionID   string      `json:"submission_id"`
	TemplateID     *string     `json:"template_id"` // null for a document without a template
	TemplateName   string      `json:"template_name"`
	CreatedAt      time.Time   `json:"created_at"`
	Status         string      `json:"status"`
	CompletedCount int         `json:"completed_count"`
	TotalCount     int         `json:"total_count"`
	Submitters     []submitter `json:"submitters"`
	Links          []link      `json:"links,omitempty"` // only for those who may write documents
}

type submitter struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	Email       string     `json:"email"`
	Phone       string     `json:"phone"`
	Slug        string     `json:"slug,omitempty"` // whoever has it can sign, so it is where Links is
	Status      string     `json:"status"`
	CompletedAt *time.Time `json:"completed_at"`
}

// detail is a document with its history.
type detail struct {
	listItem
	Submitters      []submitterDetail `json:"submitters"` // in the place of the ones of listItem
	CreatedIP       string            `json:"created_ip,omitempty"`
	DeclineEvents   []event           `json:"decline_events,omitempty"`
	OpenedEvents    []event           `json:"opened_events,omitempty"`
	CompletedEvents []event           `json:"completed_events,omitempty"`
}

type submitterDetail struct {
	submitter
	CreatedAt         time.Time  `json:"created_at"`
	OpenedAt          *time.Time `json:"opened_at"`
	OpenedIP          string     `json:"opened_ip"`
	OpenedLocation    string     `json:"opened_location"` // always empty: only a signature and a refusal have a place
	CompletedIP       string     `json:"completed_ip"`
	CompletedLocation string     `json:"completed_location"`
	DeclinedAt        *time.Time `json:"declined_at"`
	DeclinedIP        string     `json:"declined_ip"`
	DeclinedLocation  string     `json:"declined_location"`
	DeclineReason     string     `json:"decline_reason"`
}

type event struct {
	At            time.Time `json:"at"`
	SubmitterID   string    `json:"submitter_id"`
	SubmitterName string    `json:"submitter_name"` // at that moment
	IP            string    `json:"ip"`
	Reason        string    `json:"reason,omitempty"`
}

// documentStatus is the state of the document in the words of the old pages.
func documentStatus(d *signing.Document) string {
	switch d.Status {
	case signing.DocumentSent:
		if slices.ContainsFunc(d.Signers, func(s signing.Signer) bool { return signerStatus(s.Status) != pending }) {
			return inProgress
		}
		return pending
	case signing.DocumentVoided:
		return cancelled
	}
	return d.Status
}

// signerStatus is the state of a signer in the words of the old pages.
func signerStatus(status string) string {
	switch status {
	case signing.SignerWaiting, signing.SignerInvited:
		return pending
	case signing.SignerSigned:
		return completed
	}
	return status
}

// signersOf gives the signers in the order of the template, which is the one of the request. At the
// same position the document has them in the order of the ids of their roles.
func signersOf(d *signing.Document) []signing.Signer {
	if d.Form == nil {
		return d.Signers
	}
	place := func(s signing.Signer) int {
		return slices.IndexFunc(d.Form.Roles, func(role docform.Role) bool { return role.ID == s.RoleID })
	}
	return slices.SortedStableFunc(slices.Values(d.Signers), func(a, b signing.Signer) int { return cmp.Compare(place(a), place(b)) })
}

func linksOf(d *signing.Document) []link {
	var links []link
	for _, signer := range signersOf(d) {
		if token, ok := signer.Token(); ok {
			links = append(links, link{SubmitterID: signer.ID, Slug: token, DirectURL: config.Data().AppLink("/s/" + token)})
		}
	}
	return links
}

func newListItem(d *signing.Document, withLinks bool) listItem {
	item := listItem{
		SubmissionID: d.ID, TemplateName: d.Title, CreatedAt: d.CreatedAt.UTC(), Status: documentStatus(d),
		TotalCount: len(d.Signers), Submitters: []submitter{},
	}
	if d.TemplateID != "" {
		item.TemplateID = &d.TemplateID
	}
	if withLinks {
		item.Links = linksOf(d)
	}
	for _, signer := range signersOf(d) {
		s := submitter{
			ID: signer.ID, Name: signer.Name, Email: signer.Email, Phone: signer.Phone,
			Status: signerStatus(signer.Status), CompletedAt: utc(signer.SignedAt),
		}
		if withLinks {
			s.Slug, _ = signer.Token()
		}
		if s.Status == completed {
			item.CompletedCount++
		}
		item.Submitters = append(item.Submitters, s)
	}
	return item
}

func newDetail(d *signing.Document, journal []queries.JournalEvent, withLinks bool) detail {
	answer := detail{listItem: newListItem(d, withLinks), Submitters: []submitterDetail{}}
	ips := map[string]string{} // by the type of the event and the id of the signer
	for _, line := range journal {
		if line.Type == signing.EventDocumentCreated {
			answer.CreatedIP = line.IP
		}
		if line.SignerID == nil {
			continue
		}
		ips[line.Type+*line.SignerID] = line.IP
		switch line.Type {
		case signing.EventSignerOpened:
			answer.OpenedEvents = append(answer.OpenedEvents, newEvent(line))
		case signing.EventSignerSigned:
			answer.CompletedEvents = append(answer.CompletedEvents, newEvent(line))
		case signing.EventSignerDeclined:
			answer.DeclineEvents = append(answer.DeclineEvents, newEvent(line))
		}
	}

	for i, signer := range signersOf(d) {
		s := submitterDetail{
			submitter: answer.listItem.Submitters[i], CreatedAt: d.CreatedAt.UTC(),
			OpenedAt: utc(signer.OpenedAt), DeclinedAt: utc(signer.DeclinedAt), DeclineReason: signer.DeclineReason,
		}
		if signer.OpenedAt != nil { // else somebody else had this place when it was opened
			s.OpenedIP = ips[signing.EventSignerOpened+signer.ID]
		}
		switch signer.Status {
		case signing.SignerSigned:
			s.CompletedIP, s.CompletedLocation = ips[signing.EventSignerSigned+signer.ID], signer.Location
		case signing.SignerDeclined:
			s.DeclinedIP, s.DeclinedLocation = ips[signing.EventSignerDeclined+signer.ID], signer.Location
		}
		answer.Submitters = append(answer.Submitters, s)
	}
	return answer
}

func newEvent(line queries.JournalEvent) event {
	var actor struct {
		Name string `json:"name"`
	}
	var data struct {
		Reason string `json:"reason"`
	}
	// A line that was changed past the application is shown as far as it can be read.
	_, _ = json.Unmarshal(line.Actor, &actor), json.Unmarshal(line.Data, &data)
	return event{At: line.At, SubmitterID: *line.SignerID, SubmitterName: actor.Name, IP: line.IP, Reason: data.Reason}
}

func utc(at *time.Time) *time.Time {
	if at == nil {
		return nil
	}
	return new(at.UTC())
}
