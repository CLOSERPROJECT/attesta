package mail_test

import (
	"context"
	"errors"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
)

func TestAbsoluteURL(t *testing.T) {
	cases := []struct{ base, path, want string }{
		{"https://app.example", "/my", "https://app.example/my"},
		{"https://app.example/", "my", "https://app.example/my"},
		{"https://app.example/", "/my/organization", "https://app.example/my/organization"},
		{"", "/my/onboarding", "/my/onboarding"},
		{"", "my/onboarding", "/my/onboarding"},
		{"https://app.example", "", "https://app.example"},
	}
	for _, tc := range cases {
		if got := (&mail.Recorder{BaseURL: tc.base}).AbsoluteURL(tc.path); got != tc.want {
			t.Errorf("base %q path %q = %q, want %q", tc.base, tc.path, got, tc.want)
		}
	}
	if got := mail.Discard.AbsoluteURL("my"); got != "/my" {
		t.Errorf("Discard = %q", got)
	}
}

func TestFromEnvLinksUseThePublicBaseURL(t *testing.T) {
	t.Setenv("PUBLIC_BASE_URL", "https://app.example")
	for _, host := range []string{"", "smtp.invalid"} {
		t.Setenv("SMTP_HOST", host)
		if got := mail.FromEnv().AbsoluteURL("/my"); got != "https://app.example/my" {
			t.Errorf("SMTP_HOST=%q: %q", host, got)
		}
	}
}

func TestFromEnvWithoutHostSendsNothing(t *testing.T) {
	t.Setenv("SMTP_HOST", " ")
	// A mailer that tried to send would reject a message without recipients.
	if err := mail.FromEnv().Send(context.Background(), mail.Message{}); err != nil {
		t.Fatal(err)
	}
}

func TestRecorder(t *testing.T) {
	boom := errors.New("boom")
	recorder := &mail.Recorder{Err: boom}
	to := []string{"admin@example.com"}
	if err := recorder.Send(context.Background(), mail.Message{Kind: "k", To: to}); !errors.Is(err, boom) {
		t.Fatalf("Send = %v", err)
	}
	to[0] = "changed by the sender"
	recorder.Messages()[0].To[0] = "changed by a reader"
	got := recorder.Messages()
	if len(got) != 1 || got[0].Kind != "k" || got[0].To[0] != "admin@example.com" {
		t.Fatalf("messages = %+v", got)
	}
}
