package mail_test

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
)

// smtpServer is a throwaway server on the loopback address: no test may reach a
// real one. refuse names the command it answers with an error.
type smtpServer struct {
	refuse     string
	extensions []string
	got        chan session
}

type session struct {
	commands []string
	data     string
	// firstByte tells a TLS handshake apart from an SMTP command.
	firstByte byte
}

func serve(t *testing.T, s smtpServer, secure string) (mail.Mailer, <-chan session) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	s.got = make(chan session, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		var got session
		s.talk(conn, secure, &got)
		s.got <- got
	}()
	host, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SMTP_HOST", host)
	t.Setenv("SMTP_PORT", port)
	t.Setenv("SMTP_SECURE", secure)
	return mail.FromEnv(), s.got
}

func (s smtpServer) talk(conn net.Conn, secure string, got *session) {
	r := bufio.NewReader(conn)
	reply := func(line string) { _, _ = conn.Write([]byte(line + "\r\n")) }
	if secure == "tls" || secure == "ssl" {
		got.firstByte, _ = r.ReadByte()
		return
	}
	if s.refuse == "greeting" {
		reply("554 no")
		return
	}
	reply("220 fake")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		command := strings.TrimSpace(line)
		got.commands = append(got.commands, command)
		verb, _, _ := strings.Cut(strings.ToUpper(command), " ")
		if verb == s.refuse {
			reply("554 no")
			continue
		}
		switch verb {
		case "EHLO":
			// The first line is the server's name, not an extension.
			reply("250-fake")
			for _, extension := range s.extensions {
				reply("250-" + extension)
			}
			reply("250 OK")
		case "STARTTLS":
			reply("220 go ahead")
			got.firstByte, _ = r.ReadByte()
			return
		case "AUTH":
			reply("235 OK")
		case "DATA":
			reply("354 go ahead")
			var data strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if strings.TrimRight(l, "\r\n") == "." {
					break
				}
				data.WriteString(l)
			}
			got.data = data.String()
			if s.refuse == "body" {
				reply("554 no")
				continue
			}
			reply("250 OK")
		case "QUIT":
			reply("221 bye")
			return
		default:
			reply("250 OK")
		}
	}
}

var message = mail.Message{
	Kind:    "affiliation_invite",
	To:      []string{"one@example.com", "two@example.com"},
	Subject: "Join Acme on Attesta",
	Body:    "You were invited to join Acme.",
}

func received(t *testing.T, got <-chan session) session {
	t.Helper()
	select {
	case s := <-got:
		return s
	case <-time.After(5 * time.Second):
		t.Fatal("the server saw no session")
		return session{}
	}
}

func TestSendPlain(t *testing.T) {
	t.Setenv("SMTP_FROM", "")
	t.Setenv("SMTP_USER", "")
	// STARTTLS on offer must not be taken in plain mode.
	mailer, got := serve(t, smtpServer{extensions: []string{"STARTTLS", "AUTH PLAIN"}}, "")
	if err := mailer.Send(context.Background(), message); err != nil {
		t.Fatalf("Send: %v", err)
	}
	s := received(t, got)
	want := "From: attesta@localhost\r\nTo: one@example.com, two@example.com\r\nSubject: Join Acme on Attesta\r\n" +
		"MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\nYou were invited to join Acme.\r\n"
	if s.data != want {
		t.Fatalf("message = %q", s.data)
	}
	for _, command := range s.commands {
		if strings.HasPrefix(command, "AUTH") || command == "STARTTLS" {
			t.Fatalf("unexpected %q", command)
		}
	}
}

func TestSendSignsInWhenAUserIsSet(t *testing.T) {
	t.Setenv("SMTP_FROM", "from@example.com")
	t.Setenv("SMTP_USER", " user ")
	t.Setenv("SMTP_PASSWORD", "test-password")
	mailer, got := serve(t, smtpServer{extensions: []string{"AUTH PLAIN"}}, "")
	if err := mailer.Send(context.Background(), message); err != nil {
		t.Fatalf("Send: %v", err)
	}
	s := received(t, got)
	auth := "AUTH PLAIN " + base64.StdEncoding.EncodeToString([]byte("\x00user\x00test-password"))
	if len(s.commands) < 3 || s.commands[1] != auth || !strings.HasPrefix(s.commands[2], "MAIL FROM:<from@example.com>") {
		t.Fatalf("commands = %q", s.commands)
	}
}

func TestSendSecureModes(t *testing.T) {
	const tlsHandshake = 0x16
	for _, secure := range []string{"true", "1", "yes", "on", "starttls", " STARTTLS ", "tls", "ssl"} {
		t.Run(secure, func(t *testing.T) {
			mailer, got := serve(t, smtpServer{extensions: []string{"STARTTLS"}}, secure)
			// The fake server has no certificate, so the handshake fails.
			if err := mailer.Send(context.Background(), message); err == nil {
				t.Fatal("expected an error")
			}
			if s := received(t, got); s.firstByte != tlsHandshake {
				t.Fatalf("first byte = %#x, commands = %q", s.firstByte, s.commands)
			}
		})
	}
}

func TestSendStartTLSCarriesOnWhenNotOffered(t *testing.T) {
	mailer, got := serve(t, smtpServer{}, "starttls")
	if err := mailer.Send(context.Background(), message); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if s := received(t, got); s.data == "" {
		t.Fatalf("commands = %q", s.commands)
	}
}

func TestSendReportsRefusals(t *testing.T) {
	t.Setenv("SMTP_USER", "user")
	for _, refuse := range []string{"greeting", "STARTTLS", "AUTH", "MAIL", "RCPT", "DATA", "body", "QUIT"} {
		t.Run(refuse, func(t *testing.T) {
			server := smtpServer{refuse: refuse, extensions: []string{"AUTH PLAIN"}}
			secure := ""
			if refuse == "STARTTLS" {
				server.extensions, secure = []string{"STARTTLS"}, "starttls"
			}
			mailer, _ := serve(t, server, secure)
			if err := mailer.Send(context.Background(), message); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestSendWithoutAServer(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	host, port, _ := net.SplitHostPort(listener.Addr().String())
	_ = listener.Close()
	t.Setenv("SMTP_HOST", host)
	t.Setenv("SMTP_PORT", port)
	for _, secure := range []string{"", "starttls", "tls"} {
		t.Setenv("SMTP_SECURE", secure)
		if err := mail.FromEnv().Send(context.Background(), message); err == nil {
			t.Fatalf("SMTP_SECURE=%q: expected a dial error", secure)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := mail.FromEnv().Send(ctx, message); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled: %v", err)
	}
	if err := mail.FromEnv().Send(context.Background(), mail.Message{Subject: "s"}); err == nil {
		t.Fatal("no recipients: expected an error")
	}
}
