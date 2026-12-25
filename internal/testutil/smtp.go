package testutil

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"io"
	"math/big"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// SMTPServer is a mail server on 127.0.0.1, also as localhost. Set the fields before Start.
//
// Go trusts its certificate only in a test binary with `//go:debug x509usefallbackroots=1`.
type SMTPServer struct {
	TLS  string // starttls, tls or none, as in the settings
	Auth string // the mechanisms that it offers, for example "PLAIN LOGIN"
	User string
	Pass string

	// Untrusted gives the server a certificate that nobody trusts.
	Untrusted bool
	// Replies replace the answer to a command. CONNECT is the greeting, END the end of a message.
	// An empty reply closes the connection. {auth} is what the client sent to sign in.
	Replies map[string]string
	// SilentAt is the command that the server never answers. Silent is closed when it comes.
	SilentAt string
	Silent   chan struct{}

	Port int

	mu       sync.Mutex
	commands []string
	mails    []SMTPMail
}

// SMTPMail is a message that the server accepted.
type SMTPMail struct {
	From, To, Data string
	Login          string // the mechanism, empty without a sign-in
	Encrypted      bool
}

// StartSMTP starts the server and stops it at the end of the test.
func StartSMTP(t *testing.T, s *SMTPServer) *SMTPServer {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	s.Port = listener.Addr().(*net.TCPAddr).Port
	s.Silent = make(chan struct{})
	certificate := trustedCertificate()
	if s.Untrusted {
		certificate, _ = newCertificate()
	}
	config := &tls.Config{Certificates: []tls.Certificate{certificate}}

	var sessions sync.WaitGroup
	done := make(chan struct{})
	t.Cleanup(func() {
		close(done)
		_ = listener.Close()
		sessions.Wait()
	})
	sessions.Go(func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			sessions.Go(func() {
				session := &smtpSession{server: s, config: config, done: done, encrypted: s.TLS == "tls"}
				session.serve(conn)
			})
		}
	})
	return s
}

// Mails returns the messages that the server accepted.
func (s *SMTPServer) Mails() []SMTPMail {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.mails)
}

// Commands returns the first words of all lines from clients. CONNECT is a new connection.
func (s *SMTPServer) Commands() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.commands)
}

type smtpSession struct {
	server    *SMTPServer
	config    *tls.Config
	done      chan struct{}
	conn      net.Conn
	lines     *bufio.Scanner
	encrypted bool
	auth      string // what the client sent to sign in
	mail      SMTPMail
}

func (s *smtpSession) use(conn net.Conn) {
	s.conn, s.lines = conn, bufio.NewScanner(conn)
}

func (s *smtpSession) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	// The end of the test also ends a session whose client is still connected.
	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-s.done:
			_ = conn.Close()
		case <-stop:
		}
	}()

	s.use(conn)
	if s.server.SilentAt == "TLS" {
		s.staySilent()
		return
	}
	if s.encrypted {
		s.use(tls.Server(conn, s.config))
	}
	for ok := s.answer("CONNECT", "220 test"); ok && s.lines.Scan(); {
		ok = s.handle(s.lines.Text())
	}
}

// handle runs one command and tells whether the session goes on.
func (s *smtpSession) handle(line string) bool {
	command, argument, _ := strings.Cut(line, " ")
	switch command = strings.ToUpper(command); command {
	case "EHLO":
		return s.answer(command, s.extensions())
	case "STARTTLS":
		if !s.answer(command, "220 go") {
			return false
		}
		if s.server.Replies[command] == "" {
			s.use(tls.Server(s.conn, s.config))
			s.encrypted = true
		}
		return true
	case "AUTH":
		return s.signIn(argument)
	case "MAIL":
		s.mail.From = address(argument)
	case "RCPT":
		s.mail.To = address(argument)
	case "DATA":
		if !s.answer(command, "354 go") {
			return false
		}
		return s.server.Replies[command] != "" || s.receive()
	case "QUIT":
		_ = s.answer(command, "221 bye")
		return false
	}
	return s.answer(command, "250 ok")
}

func (s *smtpSession) extensions() string {
	lines := []string{"250-test"}
	if s.server.TLS == "starttls" && !s.encrypted {
		lines = append(lines, "250-STARTTLS")
	}
	if s.server.Auth != "" {
		lines = append(lines, "250-AUTH "+s.server.Auth)
	}
	return strings.Join(append(lines, "250 HELP"), "\r\n")
}

func (s *smtpSession) signIn(argument string) bool {
	mechanism, initial, _ := strings.Cut(argument, " ")
	s.auth = initial
	want := "\x00" + s.server.User + "\x00" + s.server.Pass
	if mechanism == "LOGIN" {
		want = s.server.Pass
		for _, prompt := range []string{"Username:", "Password:"} {
			s.write("334 " + base64.StdEncoding.EncodeToString([]byte(prompt)))
			if !s.lines.Scan() {
				return false
			}
			s.auth = s.lines.Text()
		}
	}
	if s.auth != base64.StdEncoding.EncodeToString([]byte(want)) {
		return s.answer("AUTH", "535 5.7.8 wrong user or password")
	}
	s.mail.Login = mechanism
	return s.answer("AUTH", "235 ok")
}

func (s *smtpSession) receive() bool {
	var data strings.Builder
	for s.lines.Scan() {
		if line := s.lines.Text(); line != "." {
			data.WriteString(line + "\n")
			continue
		}
		if reply, ok := s.server.Replies["END"]; !ok || strings.HasPrefix(reply, "2") {
			s.mail.Data, s.mail.Encrypted = data.String(), s.encrypted
			s.server.mu.Lock()
			s.server.mails = append(s.server.mails, s.mail)
			s.server.mu.Unlock()
		}
		return s.answer("END", "250 ok")
	}
	return false
}

// answer sends the reply to a command and tells whether the session goes on.
func (s *smtpSession) answer(command, reply string) bool {
	s.server.mu.Lock()
	s.server.commands = append(s.server.commands, command)
	s.server.mu.Unlock()

	if s.server.SilentAt == command {
		s.staySilent()
		return false
	}
	if other, ok := s.server.Replies[command]; ok {
		reply = strings.ReplaceAll(other, "{auth}", s.auth)
	}
	if reply == "" {
		return false
	}
	s.write(reply)
	return true
}

func (s *smtpSession) write(line string) { _, _ = s.conn.Write([]byte(line + "\r\n")) }

// staySilent keeps the connection open until the client closes it.
func (s *smtpSession) staySilent() {
	close(s.server.Silent)
	buffer := make([]byte, 1024)
	for {
		if _, err := s.conn.Read(buffer); err != nil {
			return
		}
	}
}

// address takes the address from "FROM:<a@example.com> BODY=8BITMIME".
func address(argument string) string {
	_, after, _ := strings.Cut(argument, "<")
	inside, _, _ := strings.Cut(after, ">")
	return inside
}

// trustedCertificate is one for all servers, because a process can set the fallback roots only once.
var trustedCertificate = sync.OnceValue(func() tls.Certificate {
	certificate, parsed := newCertificate()
	roots := x509.NewCertPool()
	roots.AddCert(parsed)
	x509.SetFallbackRoots(roots)
	return certificate
})

func newCertificate() (tls.Certificate, *x509.Certificate) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		DNSNames:              []string{"localhost"},
		IPAddresses:           []net.IP{net.IPv4(127, 0, 0, 1)},
		IsCA:                  true,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		panic(err)
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		panic(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, parsed
}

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
