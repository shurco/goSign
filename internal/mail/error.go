package mail

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/textproto"
	"regexp"
	"strings"
	"unicode"

	"github.com/wneessen/go-mail/smtp"

	"github.com/shurco/gosign/pkg/netguard"
)

// Stage is the step at which Send failed.
type Stage string

const (
	StageSettings Stage = "settings" // nothing was sent to the server
	StageConnect  Stage = "connect"
	StageTLS      Stage = "tls"
	StageLogin    Stage = "login"
	StageSend     Stage = "send"
)

// maxAnswer is how many characters of an answer are kept.
const maxAnswer = 300

const hidden = "***"

// Error is a failure of Send. Its text is for logs and has only the code of an answer: a mail
// server may quote the message, and the message has links that let people in.
type Error struct {
	Stage Stage
	// Answer is what the server said, or what else went wrong. It is only for the administrator
	// who tests the settings. It has no password and no control characters.
	Answer string
	// Permanent means that another attempt with this message gives the same result: the server
	// refused the message for good, the address is forbidden or the settings are wrong. A refused
	// password is not permanent: the message waits until the administrator corrects it.
	Permanent bool

	err error // has no text of the server
}

func (e *Error) Error() string { return fmt.Sprintf("mail: %s: %s", e.Stage, e.err) }

func (e *Error) Unwrap() error { return e.err }

// refusal is the error for settings or a message that are not sent at all.
func refusal(err error) *Error {
	return &Error{Stage: StageSettings, Answer: err.Error(), Permanent: true, err: err}
}

func (c SMTPConfig) failure(ctx context.Context, stage Stage, err error) *Error {
	if reply, ok := errors.AsType[*textproto.Error](err); ok {
		return &Error{
			Stage:     stage,
			Answer:    c.clean(fmt.Sprintf("%d %s", reply.Code, reply.Msg)),
			Permanent: stage == StageSend && reply.Code/100 == 5,
			err:       fmt.Errorf("the server answered %d", reply.Code),
		}
	}

	_, malformed := errors.AsType[textproto.ProtocolError](err)
	switch {
	case ctx.Err() != nil:
		err = fmt.Errorf("the server did not answer in time: %w", ctx.Err())
	case errors.Is(err, io.EOF):
		err = errors.New("the server closed the connection")
	case malformed || errors.Is(err, smtp.ErrUnexpectedServerResponse): // both quote the server
		err = errors.New("the server does not speak SMTP")
	}
	return &Error{Stage: stage, Answer: c.clean(err.Error()), Permanent: errors.Is(err, netguard.ErrForbidden), err: err}
}

// encodedText is what can be a piece of base64.
var encodedText = regexp.MustCompile(`[A-Za-z0-9+/]{8,}`)

// clean makes a text of the server fit to be shown: without the password, also in the form in
// which it was sent and in pieces of it, on one line and not too long.
func (c SMTPConfig) clean(text string) string {
	if c.Password != "" {
		sent := []string{
			base64.StdEncoding.EncodeToString([]byte(c.Password)),
			base64.StdEncoding.EncodeToString([]byte("\x00" + c.User + "\x00" + c.Password)),
		}
		text = strings.NewReplacer(c.Password, hidden, sent[0], hidden, sent[1], hidden).Replace(text)
		forms := strings.ToLower(strings.Join(sent, " "))
		text = encodedText.ReplaceAllStringFunc(text, func(piece string) string {
			if strings.Contains(forms, strings.ToLower(piece)) {
				return hidden
			}
			return piece
		})
	}

	text = strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, text)
	line := []rune(strings.Join(strings.Fields(text), " "))
	if len(line) > maxAnswer {
		return string(line[:maxAnswer]) + "…"
	}
	return string(line)
}
