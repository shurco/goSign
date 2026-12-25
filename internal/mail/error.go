package mail

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/textproto"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/wneessen/go-mail/smtp"
)

// Stage is the step at which Send failed.
type Stage string

const (
	StageTemplate Stage = "template" // the text of the email, before the settings are read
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
	// Permanent means that the fault is in the message, and another attempt gives the same result.
	// A fault of the settings is not permanent: each attempt reads them again, so the message
	// waits until the administrator corrects them.
	Permanent bool

	err error // has no text of the server
}

func (e *Error) Error() string { return fmt.Sprintf("mail: %s: %s", e.Stage, e.err) }

func (e *Error) Unwrap() error { return e.err }

// settingsCodes are the permanent answers that are about the sign-in or the encryption.
var settingsCodes = []int{530, 535, 538}

// senderRefused marks the answer to the address of the sender, which is one of the settings.
type senderRefused struct{ error }

func (e senderRefused) Unwrap() error { return e.error }

// isPermanent tells whether an answer that refuses the message is about the message itself.
func isPermanent(code int, err error) bool {
	_, bySender := errors.AsType[senderRefused](err)
	return code/100 == 5 && !bySender && !slices.Contains(settingsCodes, code)
}

func (c SMTPConfig) failure(ctx context.Context, stage Stage, err error) *Error {
	if reply, ok := errors.AsType[*textproto.Error](err); ok {
		return &Error{
			Stage:     stage,
			Answer:    c.clean(fmt.Sprintf("%d %s", reply.Code, reply.Msg)),
			Permanent: stage == StageSend && isPermanent(reply.Code, err),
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
	return &Error{Stage: stage, Answer: c.clean(err.Error()), err: err}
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
	return cut(strings.Join(strings.Fields(text), " "), maxAnswer)
}

// cut shortens a text to the number of characters.
func cut(text string, length int) string {
	if characters := []rune(text); len(characters) > length {
		return string(characters[:length]) + "…"
	}
	return text
}
