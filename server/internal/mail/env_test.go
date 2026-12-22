package mail

import "testing"

// Seen from outside, the default port would mean talking to whatever listens on
// it, often a developer's Mailpit.
func TestFromEnvDefaultPort(t *testing.T) {
	t.Setenv("SMTP_HOST", "smtp.invalid")
	t.Setenv("SMTP_PORT", "")
	if got := FromEnv().(*smtpMailer).port; got != "1025" {
		t.Fatalf("port = %q", got)
	}
}
