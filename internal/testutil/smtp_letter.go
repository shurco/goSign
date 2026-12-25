package testutil

import (
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"
)

// Letter is what a person sees of a message.
type Letter struct{ ID, Subject, Text, HTML string }

// Read decodes the message.
func (m SMTPMail) Read(t *testing.T) Letter {
	t.Helper()

	message, err := mail.ReadMessage(strings.NewReader(strings.ReplaceAll(m.Data, "\n..", "\n."))) // SMTP doubles a dot that starts a line
	if err != nil {
		t.Fatalf("read email: %v", err)
	}
	letter := Letter{ID: message.Header.Get("Message-ID")}
	if letter.Subject, err = new(mime.WordDecoder).DecodeHeader(message.Header.Get("Subject")); err != nil {
		t.Fatalf("decode subject: %v", err)
	}
	add := func(contentType string, body io.Reader) {
		content, err := io.ReadAll(body)
		if err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if strings.HasPrefix(contentType, "text/html") {
			letter.HTML = string(content)
		} else {
			letter.Text = string(content)
		}
	}

	contentType, parameters, err := mime.ParseMediaType(message.Header.Get("Content-Type"))
	if err != nil {
		t.Fatalf("content type: %v", err)
	}
	if contentType != "multipart/alternative" {
		add(contentType, quotedprintable.NewReader(message.Body))
		return letter
	}
	for parts := multipart.NewReader(message.Body, parameters["boundary"]); ; {
		part, err := parts.NextPart() // decodes quoted-printable
		if errors.Is(err, io.EOF) {
			return letter
		}
		if err != nil {
			t.Fatalf("read part: %v", err)
		}
		add(part.Header.Get("Content-Type"), part)
	}
}
