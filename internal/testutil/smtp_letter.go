package testutil

import (
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"net/textproto"
	"strings"
	"testing"
)

// Letter is what a person sees of a message.
type Letter struct {
	ID, Subject, Text, HTML string
	// Images are the pictures inside the message by their Content-ID, which the HTML names after "cid:".
	Images map[string][]byte
}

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
	var walk func(header textproto.MIMEHeader, body io.Reader)
	walk = func(header textproto.MIMEHeader, body io.Reader) {
		contentType, parameters, err := mime.ParseMediaType(header.Get("Content-Type"))
		if err != nil {
			t.Fatalf("content type: %v", err)
		}
		if strings.HasPrefix(contentType, "multipart/") {
			// NextRawPart, so that every part is decoded by the same code below.
			for parts := multipart.NewReader(body, parameters["boundary"]); ; {
				part, err := parts.NextRawPart()
				if errors.Is(err, io.EOF) {
					return
				}
				if err != nil {
					t.Fatalf("read part: %v", err)
				}
				walk(part.Header, part)
			}
		}
		switch header.Get("Content-Transfer-Encoding") {
		case "quoted-printable":
			body = quotedprintable.NewReader(body)
		case "base64":
			body = base64.NewDecoder(base64.StdEncoding, body)
		}
		content, err := io.ReadAll(body)
		if err != nil {
			t.Fatalf("decode body: %v", err)
		}
		switch id := header.Get("Content-Id"); {
		case id != "":
			if letter.Images == nil {
				letter.Images = map[string][]byte{}
			}
			letter.Images[strings.Trim(id, "<>")] = content
		case contentType == "text/html":
			letter.HTML = string(content)
		default:
			letter.Text = string(content)
		}
	}
	walk(textproto.MIMEHeader(message.Header), message.Body)
	return letter
}
