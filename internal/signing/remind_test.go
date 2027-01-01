package signing

import (
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/shurco/firmisto/internal/jobs"
	"github.com/shurco/firmisto/pkg/utils/webutil"
)

// reminding is a sent document whose signers get emails, on a desk with a mail server.
func (d *desk) reminding(days []int, deadline time.Duration, roles ...string) *Document {
	d.t.Helper()

	d.useMail(25)
	in := d.mailInput(roles...)
	in.ReminderDays = days
	expires := d.now.Add(deadline)
	in.ExpiresAt = &expires
	return d.send(d.create(in).ID)
}

// queued are the planned reminders of a signer, in the order of their time.
func (d *desk) queued(doc *Document, role string) []jobs.SignerRemind {
	d.t.Helper()

	rows, err := d.pool.Query(d.t.Context(), `SELECT payload FROM job WHERE kind = $1 AND payload->>'signer_id' = $2 ORDER BY run_at`,
		jobs.KindSignerRemind, d.signer(doc, role).ID)
	ok(d.t, err)
	list, err := pgx.CollectRows(rows, pgx.RowTo[jobs.SignerRemind])
	ok(d.t, err)
	return list
}

// remind moves the clock to the time of a planned reminder and runs it.
func (d *desk) remind(p jobs.SignerRemind, at time.Time) {
	d.t.Helper()

	d.now = at
	ok(d.t, d.service.AutoRemind(d.t.Context(), p))
}

func (d *desk) reminded(docID string) string {
	d.t.Helper()

	return d.text(`SELECT count(*)::text FROM document_event WHERE document_id = $1 AND type = 'signer.reminded'`, docID)
}

func TestRemind_Schedule(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	start := d.now
	doc := d.reminding([]int{7, 3, 3}, 30*day, "ann", "bob")

	if !slices.Equal(doc.ReminderDays, []int{3, 7}) {
		t.Errorf("reminder_days = %v, want sorted, each once", doc.ReminderDays)
	}
	var days []int
	for _, p := range d.queued(doc, "ann") {
		days = append(days, p.Days)
	}
	if !slices.Equal(days, []int{3, 7, 0}) {
		t.Errorf("planned = %v, want after 3 and 7 days and before the deadline", days)
	}
	want := []time.Time{start.Add(3 * day), start.Add(7 * day), start.Add(29 * day)}
	for i, at := range want {
		got := d.text(`SELECT (abs(extract(epoch FROM run_at - $2::timestamptz)) < 1)::text FROM job WHERE kind = $1 ORDER BY run_at OFFSET $3 LIMIT 1`,
			jobs.KindSignerRemind, at, i)
		if got != "true" {
			t.Errorf("reminder %d does not run at %s", i, at)
		}
	}
	if got := d.queued(doc, "bob"); len(got) != 0 {
		t.Errorf("planned for a signer who waits = %v", got)
	}
}

func TestRemind_OnlyCurrentSigner(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	start := d.now
	doc := d.reminding([]int{3}, 30*day, "ann", "bob")
	first := d.queued(doc, "ann")[0]

	d.remind(first, start.Add(3*day))
	if got := d.reminded(doc.ID); got != "1" {
		t.Fatalf("reminded = %s, want one", got)
	}
	if got := d.text(`SELECT signer_id::text FROM document_event WHERE document_id = $1 AND type = 'signer.reminded'`, doc.ID); got != d.signer(doc, "ann").ID {
		t.Errorf("reminded %s, want the signer whose turn it is", got)
	}
	if got := d.text(`SELECT count(*)::text FROM job WHERE kind = $1 AND payload->>'template' = 'reminder'`, jobs.KindSigningNotify); got != "1" {
		t.Errorf("%s reminder emails are queued, want one", got)
	}
	d.wantIntact(doc.ID)
}

func TestRemind_NotAfterSigned(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	start := d.now
	doc := d.reminding([]int{3}, 30*day, "ann", "bob")
	first := d.queued(doc, "ann")[0]
	ok(t, d.complete(doc, "ann", "Ann"))

	d.remind(first, start.Add(3*day))
	if got := d.reminded(doc.ID); got != "0" {
		t.Errorf("reminded = %s after the signature", got)
	}
	if got := d.queued(doc, "bob"); len(got) != 2 {
		t.Errorf("planned for the next signer = %v, want after 3 days and before the deadline", got)
	}
}

func TestRemind_Nothing(t *testing.T) {
	d := newDesk(t, "ann", "bob")
	start := d.now
	voided := d.reminding([]int{3}, 30*day, "ann", "bob")
	first := d.queued(voided, "ann")[0]
	ok(t, d.service.Void(t.Context(), user1, voided.ID, "wrong file", Meta{}))
	d.remind(first, start.Add(3*day))

	d.now = start
	replaced := d.reminding([]int{3}, 30*day, "ann", "bob")
	old := d.queued(replaced, "ann")[0]
	d.now = start.Add(day)
	ok(t, d.service.UpdateSigner(t.Context(), user1, d.signer(replaced, "ann").ID, "Eve", "eve@example.com", "", Meta{}))
	d.remind(old, start.Add(3*day)) // of the invitation before

	for _, doc := range []*Document{voided, replaced} {
		if got := d.reminded(doc.ID); got != "0" {
			t.Errorf("reminded = %s for %s", got, doc.Status)
		}
	}
	if got := d.queued(replaced, "ann"); len(got) != 4 {
		t.Errorf("planned = %d, want two for each invitation", len(got))
	}
	ok(t, d.service.AutoRemind(t.Context(), jobs.SignerRemind{DocumentID: "no-uuid"}))

	d.now = start
	none := d.reminding([]int{}, 30*day, "ann", "bob")
	if got := d.queued(none, "ann"); len(got) != 0 {
		t.Errorf("planned = %v for a document without reminders", got)
	}
}

func TestRemind_DailyLimitWithManual(t *testing.T) {
	d := newDesk(t, "ann")
	start := d.now
	doc := d.reminding([]int{3, 7}, 30*day, "ann")
	planned := d.queued(doc, "ann")

	d.now = start.Add(3*day - time.Hour)
	ok(t, d.service.Remind(t.Context(), user1, doc.ID, nil, Meta{}))
	d.remind(planned[0], start.Add(3*day))
	if got := d.reminded(doc.ID); got != "1" {
		t.Fatalf("reminded = %s, want only the manual one", got)
	}

	d.remind(planned[1], start.Add(7*day))
	d.remind(planned[1], start.Add(7*day)) // a job can run twice
	if got := d.reminded(doc.ID); got != "2" {
		t.Errorf("reminded = %s, want one more", got)
	}
	d.now = start.Add(7*day + time.Hour)
	ok(t, d.service.Remind(t.Context(), user1, doc.ID, nil, Meta{})) // by hand the pause is 5 minutes
	wantRefusal(t, d.service.Remind(t.Context(), user1, doc.ID, nil, Meta{}), 429, webutil.CodeTooSoon)
}

func TestExpire_ExtendedDeadline(t *testing.T) {
	d := newDesk(t, "ann")
	start := d.now
	doc := d.reminding([]int{3}, 2*day, "ann")
	byDeadline := func(doc *Document) []jobs.SignerRemind {
		return slices.DeleteFunc(d.queued(doc, "ann"), func(p jobs.SignerRemind) bool { return p.Days != 0 })
	}
	old := byDeadline(doc)

	d.now = start.Add(time.Hour)
	later := start.Add(10 * day)
	changed, err := d.service.UpdateSent(t.Context(), user1, doc, Terms{ExpiresAt: &later, ReminderDays: doc.ReminderDays}, Meta{})
	ok(t, err)
	if changed.ExpiresAt == nil || !changed.ExpiresAt.Truncate(time.Second).Equal(later.Truncate(time.Second)) {
		t.Fatalf("expires_at = %v, want %s", changed.ExpiresAt, later)
	}

	planned := byDeadline(changed)
	if len(old) != 1 || len(planned) != 2 {
		t.Fatalf("reminders before a deadline: %d before the change, %d after it", len(old), len(planned))
	}
	d.remind(planned[0], start.Add(day)) // of the old deadline
	if got := d.reminded(doc.ID); got != "0" {
		t.Errorf("reminded = %s for a deadline that has moved", got)
	}

	d.runExpiry(start.Add(2 * day))
	d.wantStatus(doc.ID, DocumentSent)
	d.remind(planned[1], start.Add(9*day))
	if got := d.reminded(doc.ID); got != "1" {
		t.Errorf("reminded = %s before the new deadline", got)
	}
	d.runExpiry(later.Add(time.Second))
	d.wantStatus(doc.ID, DocumentExpired)
	d.wantEvents(doc.ID, "document.created document.sent signer.invited document.deadline_changed signer.reminded document.expired")
	d.wantIntact(doc.ID)
}

// The worker was down: the job for the deadline has not run, and still nobody signs after it.
func TestExpire_WorkerDownStillBlocks(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.reminding([]int{3}, day, "ann")
	d.now = d.now.Add(2 * day)

	wantRefusal(t, d.complete(doc, "ann", "Ann"), 410, webutil.CodeExpired)
	d.wantStatus(doc.ID, DocumentExpired)
	wantRefusal(t, func() error {
		later := d.now.Add(day)
		_, err := d.service.UpdateSent(t.Context(), user1, doc, Terms{ExpiresAt: &later}, Meta{})
		return err
	}(), 410, webutil.CodeExpired)
}

func TestUpdateSent_Refused(t *testing.T) {
	d := newDesk(t, "ann")
	doc := d.reminding([]int{3}, 10*day, "ann")
	past, later := d.now.Add(-time.Hour), d.now.Add(20*day)
	stale := *doc

	change := func(before *Document, terms Terms) error {
		_, err := d.service.UpdateSent(t.Context(), user1, before, terms, Meta{})
		return err
	}
	wantRefusal(t, change(doc, Terms{ExpiresAt: &past}), 422, webutil.CodeFieldsInvalid)
	wantRefusal(t, change(doc, Terms{ExpiresAt: doc.ExpiresAt, ReminderDays: []int{0}}), 422, webutil.CodeFieldsInvalid)
	foreign := user1
	foreign.OrgID = "00000000-0000-0000-0000-000000000000"
	_, err := d.service.UpdateSent(t.Context(), foreign, doc, Terms{ExpiresAt: &later}, Meta{})
	wantRefusal(t, err, 404, webutil.CodeNotFound)

	ok(t, change(doc, Terms{ExpiresAt: &later, ReminderDays: []int{3}}))
	wantRefusal(t, change(&stale, Terms{ExpiresAt: &later}), 409, webutil.CodeDraftChanged)
}

func TestCreate_Defaults(t *testing.T) {
	d := newDesk(t, "ann")

	doc := d.create(d.input("ann"))
	if doc.ExpiresAt == nil || !doc.ExpiresAt.Truncate(time.Second).Equal(d.now.AddDate(0, 0, 30).Truncate(time.Second)) {
		t.Errorf("expires_at = %v, want 30 days from now", doc.ExpiresAt)
	}
	if !slices.Equal(doc.ReminderDays, []int{3, 7}) {
		t.Errorf("reminder_days = %v", doc.ReminderDays)
	}

	own := d.now.Add(time.Hour)
	in := d.input("ann")
	in.ExpiresAt, in.ReminderDays = &own, []int{1}
	if doc := d.create(in); doc.ExpiresAt.After(own) || !slices.Equal(doc.ReminderDays, []int{1}) {
		t.Errorf("explicit values = %v %v", doc.ExpiresAt, doc.ReminderDays)
	}
	in = d.input("ann")
	in.NoDeadline = true
	if doc := d.create(in); doc.ExpiresAt != nil {
		t.Errorf("expires_at = %v, want none", doc.ExpiresAt)
	}

	ok(t, d.service.SetDefaults(t.Context(), user1.OrgID, Defaults{ExpireDays: 0, ReminderDays: []int{}}))
	if doc := d.create(d.input("ann")); doc.ExpiresAt != nil || len(doc.ReminderDays) != 0 {
		t.Errorf("with the setting = %v %v, want neither", doc.ExpiresAt, doc.ReminderDays)
	}
	for _, wrong := range []Defaults{{ExpireDays: -1}, {ExpireDays: 366}, {ReminderDays: []int{366}}} {
		wantRefusal(t, d.service.SetDefaults(t.Context(), user1.OrgID, wrong), 422, webutil.CodeFieldsInvalid)
	}
}
