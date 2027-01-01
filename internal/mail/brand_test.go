package mail

import (
	"bytes"
	"image"
	"image/png"
	netmail "net/mail"
	"strings"
	"testing"
	"time"

	filestore "github.com/shurco/firmisto/internal/files"
	"github.com/shurco/firmisto/internal/queries"
	"github.com/shurco/firmisto/internal/testutil"
)

// logo stores an empty picture of this size and makes it the logo of the organization.
func (p post) logo(t *testing.T, store *filestore.Store, orgID string, width, height int) []byte {
	t.Helper()

	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewNRGBA(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	file, err := store.Put(t.Context(), p.pool, filestore.In{
		OrgID: orgID, Kind: filestore.KindBrand, MIME: "image/png", Data: picture.Bytes(), Width: float64(width), Height: float64(height),
	})
	if err != nil {
		t.Fatal(err)
	}
	p.exec(t, `INSERT INTO brand (organization_id, logo_file_id) VALUES ($1, $2)
		ON CONFLICT (organization_id) DO UPDATE SET logo_file_id = EXCLUDED.logo_file_id`, orgID, file.ID)
	return picture.Bytes()
}

// header is a header of the last message that the mail server got.
func (p post) header(t *testing.T, name string) string {
	t.Helper()

	mails := p.server.Mails()
	message, err := netmail.ReadMessage(strings.NewReader(mails[len(mails)-1].Data))
	if err != nil {
		t.Fatal(err)
	}
	return message.Header.Get(name)
}

func TestMail_LogoInline(t *testing.T) {
	p := newPost(t, &testutil.SMTPServer{})
	store := filestore.New(p.pool, queries.NewSettingQueries(p.pool), t.TempDir(), time.Now)
	want := p.logo(t, store, p.org, 120, 30)
	other := testutil.User2.OrganizationID
	theirs := p.logo(t, store, other, 40, 40)
	p.exec(t, `UPDATE brand SET sender_name = 'Acme Office', reply_to = 'office@example.com' WHERE organization_id = $1`, p.org)

	const img = `<img src="cid:logo@firmisto" width="120"`
	send := func(vars Vars) []byte {
		t.Helper()
		before := len(p.server.Mails())
		if err := Send(t.Context(), "invitation", "en", "to@example.com", vars); err != nil {
			t.Fatal(err)
		}
		letter := p.server.Mails()[before].Read(t)
		if shown := strings.Contains(letter.HTML, "cid:logo@firmisto"); shown != (letter.Images["logo@firmisto"] != nil) {
			t.Errorf("the page shows the logo: %t, the message has %d pictures: %s", shown, len(letter.Images), letter.HTML)
		}
		if !strings.Contains(letter.HTML, "Signed via Firmisto") || !strings.Contains(letter.Text, "Signed via Firmisto") {
			t.Errorf("no line of Firmisto: %s", letter.HTML)
		}
		return letter.Images["logo@firmisto"]
	}

	data := map[string]any{"SigningLink": "https://app.example.com/s/1"}
	vars := Vars{OrgID: p.org, Data: data, Files: store, ReplyTo: "ann@example.com"}
	if got := send(vars); !bytes.Equal(got, want) {
		t.Errorf("logo of %d bytes, want the %d of the organization", len(got), len(want))
	}
	if html := p.server.Mails()[0].Read(t).HTML; !strings.Contains(html, img) {
		t.Errorf("no %s in %s", img, html)
	}
	if from, reply := p.header(t, "From"), p.header(t, "Reply-To"); from != `"Acme Office" <from@example.com>` || reply != "<office@example.com>" {
		t.Errorf("From %q and Reply-To %q of the brand", from, reply)
	}

	// Without a reply address of the brand the answers go to the person who has sent.
	p.exec(t, `UPDATE brand SET sender_name = '', reply_to = '', name = 'Acme' WHERE organization_id = $1`, p.org)
	send(vars)
	if from, reply := p.header(t, "From"), p.header(t, "Reply-To"); from != `"Acme" <from@example.com>` || reply != "<ann@example.com>" {
		t.Errorf("From %q and Reply-To %q without those of the brand", from, reply)
	}

	vars.OrgID = other
	if got := send(vars); !bytes.Equal(got, theirs) {
		t.Errorf("logo of %d bytes, want the one of the other organization", len(got))
	}
	vars.OrgID, vars.Files = p.org, nil
	if got := send(vars); got != nil {
		t.Error("a logo without a store")
	}
	// A frame of the organization that leaves the logo out does not get it as an attachment.
	vars.Files = store
	p.replace(t, p.org, nameBase, "en", "", `<body><b>Own frame</b>{{template "content" .}}</body>`)
	if got := send(vars); got != nil {
		t.Error("a logo that nothing shows")
	}
}

// A line break in a name or an address would add a header to the email.
func TestMail_FromNameInjection(t *testing.T) {
	p := newPost(t, &testutil.SMTPServer{})
	const evil = "Acme\r\nBcc: other@example.com"
	p.exec(t, `INSERT INTO brand (organization_id, sender_name) VALUES ($1, $2)`, p.org, evil)
	p.settings(t, map[string]any{"from_name": ""}) // so that any name in From came from the brand

	p.send(t, "invitation", "en", Vars{OrgID: p.org, Data: map[string]any{"SigningLink": "https://app.example.com/s/1"}})
	if from, bcc := p.header(t, "From"), p.header(t, "Bcc"); from != "<from@example.com>" || bcc != "" {
		t.Errorf("From %q and Bcc %q, want the sender of the server alone", from, bcc)
	}
	p.exec(t, `UPDATE brand SET sender_name = $2 WHERE organization_id = $1`, p.org, "Acme \u202etxt")
	p.send(t, "invitation", "en", Vars{OrgID: p.org, Data: map[string]any{"SigningLink": "https://app.example.com/s/1"}})
	if from := p.header(t, "From"); from != "<from@example.com>" {
		t.Errorf("From %q, want the sender of the server alone", from)
	}

	server := SMTPConfig{Host: "127.0.0.1", Port: p.server.Port, FromEmail: "from@example.com", TLS: TLSNone, Auth: AuthNone}
	before := len(p.server.Mails())
	named := server
	named.FromName = evil
	for step, err := range map[string]error{
		"name of the sender": named.Send(t.Context(), Message{To: "to@example.com", Subject: "a", Text: "a"}),
		"reply address":      server.Send(t.Context(), Message{To: "to@example.com", Subject: "a", Text: "a", ReplyTo: "a@example.com\r\nBcc: b@example.com"}),
	} {
		if err == nil {
			t.Errorf("%s with a line break: sent", step)
		}
	}
	if got := len(p.server.Mails()); got != before {
		t.Errorf("%d messages, want %d", got, before)
	}
}
