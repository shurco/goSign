// Package mail sends emails.
package mail

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"net"
	netmail "net/mail"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	gomail "github.com/wneessen/go-mail"
	"github.com/wneessen/go-mail/smtp"

	"github.com/shurco/firmisto/internal/brand"
	"github.com/shurco/firmisto/pkg/netguard"
	"github.com/shurco/firmisto/pkg/utils"
)

// Values of the setting smtp_tls.
const (
	TLSStart    = "starttls" // STARTTLS is required, usually on port 587
	TLSImplicit = "tls"      // TLS from the first byte, usually on port 465
	TLSNone     = "none"
)

// Values of the setting smtp_auth.
const (
	AuthAuto  = "auto" // what the server offers; no sign-in if there is no user and no password
	AuthPlain = "plain"
	AuthLogin = "login"
	AuthNone  = "none"
)

const (
	sendTimeout = time.Minute // for the whole exchange, if the context allows it
	quitTimeout = 5 * time.Second

	// maxSubject keeps the header line, which can have no space to break it, under the 998 bytes of SMTP.
	maxSubject = 900
)

var (
	// ErrAuthInsecure refuses settings that would send the password unencrypted.
	ErrAuthInsecure = errors.New("a password needs an encrypted connection: choose STARTTLS or TLS, or no sign-in")
	// ErrIncomplete marks settings that can be saved but do not suffice to send.
	ErrIncomplete = errors.New("the settings are incomplete")
)

// SMTPConfig is a mail server and the sender of the emails.
type SMTPConfig struct {
	Host      string
	Port      int
	User      string
	Password  string
	FromEmail string
	FromName  string
	TLS       string
	Auth      string
}

// Message is an email to one recipient. Text or HTML can be empty.
type Message struct {
	// ID makes the Message-ID header. The same one in another attempt lets a mailbox recognize
	// the repetition. Empty: a random one.
	ID      string
	To      string
	Subject string
	Text    string
	HTML    string
	// ReplyTo is where answers go, empty for the sender of the email.
	ReplyTo string
	// Logo is the picture that the HTML shows as "cid:" + logoID, nil if it shows none.
	Logo *brand.Picture
}

// logoID is the Content-ID of the logo inside an email.
const logoID = "logo@firmisto"

// SMTPFromSettings reads the global setting "smtp". Without a choice of encryption and sign-in
// it is STARTTLS with PLAIN: older versions knew nothing else.
func SMTPFromSettings(value map[string]any) SMTPConfig {
	port, _ := strconv.Atoi(utils.GetStringFromMap(value, "smtp_port", "1025")) // Validate refuses 0
	return SMTPConfig{
		Host:      utils.GetStringFromMap(value, "smtp_host", ""),
		Port:      port,
		User:      utils.GetStringFromMap(value, "smtp_user", ""),
		Password:  utils.GetStringFromMap(value, "smtp_pass", ""),
		FromEmail: utils.GetStringFromMap(value, "from_email", ""),
		FromName:  utils.GetStringFromMap(value, "from_name", ""),
		TLS:       cmp.Or(utils.GetStringFromMap(value, "smtp_tls", ""), TLSStart),
		Auth:      cmp.Or(utils.GetStringFromMap(value, "smtp_auth", ""), AuthPlain),
	}
}

// Validate tells why the settings cannot work, without a connection to the server.
func (c SMTPConfig) Validate() error {
	switch {
	case !slices.Contains([]string{TLSStart, TLSImplicit, TLSNone}, c.TLS):
		return errors.New("the encryption must be starttls, tls or none")
	case !slices.Contains([]string{AuthAuto, AuthPlain, AuthLogin, AuthNone}, c.Auth):
		return errors.New("the sign-in must be auto, plain, login or none")
	case c.Port < 1 || c.Port > 65535:
		return errors.New("the port must be a number from 1 to 65535")
	case hasLineBreak(c.Host + c.FromEmail + c.FromName):
		return errors.New("the server and the sender must not have line breaks")
	case c.TLS == TLSNone && c.Auth != AuthNone && c.Password != "":
		return ErrAuthInsecure
	case c.FromEmail != "" && !isAddress(c.FromEmail):
		return errors.New("the address of the sender is not valid")
	case c.Host == "" || c.FromEmail == "":
		return ErrIncomplete
	case c.signsIn() && (c.User == "" || c.Password == ""):
		return ErrIncomplete
	default:
		return nil
	}
}

// SameServer tells whether a password for one config can go to the server of the other. The
// encryption does not matter for that, because no config sends a password without it.
func (c SMTPConfig) SameServer(other SMTPConfig) bool {
	return strings.EqualFold(c.Host, other.Host) && c.Port == other.Port
}

func (c SMTPConfig) signsIn() bool {
	return c.Auth != AuthNone && (c.Auth != AuthAuto || c.User != "" || c.Password != "")
}

// isAddress tells whether s is an address and nothing else, for example no name before it.
func isAddress(s string) bool {
	parsed, err := netmail.ParseAddress(s)
	return err == nil && parsed.Address == s
}

func hasLineBreak(s string) bool { return strings.ContainsAny(s, "\r\n") }

// Send gives the message to the server. The context limits the whole exchange. No error means
// that the server took the message. Every error is an *Error.
func (c SMTPConfig) Send(ctx context.Context, m Message) error {
	err := c.Validate()
	if err != nil {
		return &Error{Stage: StageSettings, Answer: err.Error(), err: err}
	}
	msg, err := c.compose(m)
	if err != nil {
		return &Error{Stage: StageSettings, Answer: err.Error(), Permanent: true, err: err}
	}

	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	conn, client, release, err := c.connect(ctx)
	if err != nil {
		return err
	}
	defer release()
	if err := transmit(client, msg); err != nil {
		return c.failure(ctx, StageSend, err)
	}

	// The message is delivered, whatever the server answers now.
	quit(conn, client)
	return nil
}

// reach is Send without a message.
func (c SMTPConfig) reach(ctx context.Context) error {
	if err := c.Validate(); err != nil {
		return &Error{Stage: StageSettings, Answer: err.Error(), err: err}
	}
	conn, client, release, err := c.connect(ctx)
	if err != nil {
		return err
	}
	defer release()
	quit(conn, client)
	return nil
}

// connect dials the server and makes the connection ready for a message. The context ends every step.
// release closes the connection; it is nil with an error, which is an *Error.
func (c SMTPConfig) connect(ctx context.Context) (conn net.Conn, client *smtp.Client, release func(), err error) {
	conn, err = netguard.DialContext(netguard.Internal)(ctx, "tcp", net.JoinHostPort(c.Host, strconv.Itoa(c.Port)))
	if err != nil {
		return nil, nil, nil, c.failure(ctx, StageConnect, err)
	}
	// The SMTP client knows no context. A closed connection ends its work at every step.
	// The closures take their own variable: a failing return sets conn to nil while they may run.
	raw := conn
	stop := context.AfterFunc(ctx, func() { _ = raw.Close() })
	release = func() {
		stop()
		_ = raw.Close()
	}
	client, stage, err := c.open(ctx, conn)
	if err != nil {
		failure := c.failure(ctx, stage, err)
		release()
		return nil, nil, nil, failure
	}
	return conn, client, release, nil
}

func quit(conn net.Conn, client *smtp.Client) {
	_ = conn.SetDeadline(time.Now().Add(quitTimeout))
	_ = client.Quit()
}

func (c SMTPConfig) compose(m Message) (*gomail.Msg, error) {
	if hasLineBreak(m.Subject + m.To + m.ID + m.ReplyTo) {
		return nil, errors.New("the subject, the recipient, the reply address and the ID must not have line breaks")
	}
	msg := gomail.NewMsg()
	msg.FromMailAddress(&netmail.Address{Name: c.FromName, Address: c.FromEmail})
	if err := msg.To(m.To); err != nil {
		return nil, errors.New("the address of the recipient is not valid")
	}
	if m.ReplyTo != "" {
		msg.ReplyToMailAddress(&netmail.Address{Address: m.ReplyTo})
	}
	// The picture travels with the email: it shows also without an address of the server that the reader
	// can reach.
	if m.Logo != nil {
		name := "logo." + strings.TrimPrefix(m.Logo.MIME, "image/")
		err := msg.EmbedReader(name, bytes.NewReader(m.Logo.Data),
			gomail.WithFileContentID("<"+logoID+">"), gomail.WithFileContentType(gomail.ContentType(m.Logo.MIME)))
		if err != nil {
			return nil, err
		}
	}
	msg.Subject(cut(m.Subject, maxSubject))
	_, domain, _ := strings.CutLast(c.FromEmail, "@")
	if strings.ContainsFunc(domain, func(r rune) bool { return r > unicode.MaxASCII }) {
		domain = "firmisto" // this header has no encoding for other letters
	}
	msg.SetMessageIDWithValue(cmp.Or(m.ID, rand.Text()) + "@" + domain)

	switch {
	case m.HTML == "":
		msg.SetBodyString(gomail.TypeTextPlain, m.Text)
	case m.Text == "":
		msg.SetBodyString(gomail.TypeTextHTML, m.HTML)
	default: // the last part is the preferred one
		msg.SetBodyString(gomail.TypeTextPlain, m.Text)
		msg.AddAlternativeString(gomail.TypeTextHTML, m.HTML)
	}
	return msg, nil
}

// open makes the connection ready for a message. The stage is the one of the error.
func (c SMTPConfig) open(ctx context.Context, conn net.Conn) (*smtp.Client, Stage, error) {
	config := &tls.Config{ServerName: c.Host}
	if c.TLS == TLSImplicit {
		secure := tls.Client(conn, config)
		if err := secure.HandshakeContext(ctx); err != nil {
			return nil, StageTLS, err
		}
		conn = secure
	}
	client, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		return nil, StageConnect, err
	}
	name, err := os.Hostname()
	if err != nil {
		name = "localhost"
	}
	if err := client.Hello(name); err != nil {
		return nil, StageConnect, err
	}
	if c.TLS == TLSStart {
		if offered, _ := client.Extension("STARTTLS"); !offered {
			return nil, StageTLS, errors.New("the server does not offer STARTTLS")
		}
		if err := client.StartTLS(config); err != nil {
			return nil, StageTLS, err
		}
	}
	if c.signsIn() {
		if err := c.signIn(client); err != nil {
			return nil, StageLogin, err
		}
	}
	return client, "", nil
}

func (c SMTPConfig) signIn(client *smtp.Client) error {
	_, offered := client.Extension("AUTH")
	mechanisms := strings.Fields(strings.ToUpper(offered))
	usable := func(auth, mechanism string) bool {
		return (c.Auth == auth || c.Auth == AuthAuto) && slices.Contains(mechanisms, mechanism)
	}
	switch {
	case usable(AuthPlain, "PLAIN"):
		return client.Auth(smtp.PlainAuth("", c.User, c.Password, c.Host, false))
	case usable(AuthLogin, "LOGIN"):
		return client.Auth(smtp.LoginAuth(c.User, c.Password, c.Host, false))
	default:
		return errors.New("the server does not offer this way to sign in")
	}
}

func transmit(client *smtp.Client, msg *gomail.Msg) error {
	from, err := msg.GetSender(false)
	if err != nil {
		return err
	}
	recipients, err := msg.GetRecipients()
	if err != nil {
		return err
	}
	if err := client.Mail(from); err != nil {
		return senderRefused{err}
	}
	for _, recipient := range recipients {
		if err := client.Rcpt(recipient); err != nil {
			return err
		}
	}
	body, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := msg.WriteTo(body); err != nil {
		return err
	}
	return body.Close()
}
