package notification

import (
	"bufio"
	"net"
	"strings"
	"testing"

	"github.com/wneessen/go-mail"
)

// startSMTPServer serves one plain-text session and returns the port.
// Replies override the default answer to a command; an empty reply drops the connection.
func startSMTPServer(t *testing.T, replies map[string]string) int {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })

	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()

		send := func(reply string) { _, _ = conn.Write([]byte(reply + "\r\n")) }
		send("220 test")
		inData := false
		for lines := bufio.NewScanner(conn); lines.Scan(); {
			command, _, _ := strings.Cut(lines.Text(), " ")
			if inData {
				if command != "." {
					continue
				}
				inData = false
				command = "END"
			}
			reply, ok := replies[command]
			switch {
			case ok && reply == "":
				return
			case ok:
				send(reply)
			case command == "DATA":
				inData = true
				send("354 go")
			default:
				send("250 ok")
			}
		}
	}()

	return listener.Addr().(*net.TCPAddr).Port
}

// The tests call deliver, because Send demands TLS with a certificate the system trusts.
func TestDeliver(t *testing.T) {
	tests := []struct {
		name    string
		replies map[string]string
		wantErr bool
	}{
		{"delivered", map[string]string{"QUIT": "221 bye"}, false},
		{"RSET fails after delivery", map[string]string{"RSET": "554 no", "QUIT": "221 bye"}, false},
		{"QUIT fails after delivery", map[string]string{"QUIT": "554 no"}, false},
		{"connection drops after delivery", map[string]string{"RSET": ""}, false},
		{"recipient refused", map[string]string{"RCPT": "550 no such user", "QUIT": "221 bye"}, true},
		{"message refused", map[string]string{"END": "554 spam", "QUIT": "221 bye"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client, err := mail.NewClient("127.0.0.1",
				mail.WithPort(startSMTPServer(t, tt.replies)), mail.WithTLSPolicy(mail.NoTLS))
			if err != nil {
				t.Fatalf("new client: %v", err)
			}
			msg := mail.NewMsg()
			if err := msg.From("from@example.com"); err != nil {
				t.Fatalf("from: %v", err)
			}
			if err := msg.To("to@example.com"); err != nil {
				t.Fatalf("to: %v", err)
			}
			msg.SetBodyString(mail.TypeTextPlain, "hello")

			if err := deliver(client, msg); (err != nil) != tt.wantErr {
				t.Errorf("deliver() error = %v, wantErr %t", err, tt.wantErr)
			}
		})
	}
}
