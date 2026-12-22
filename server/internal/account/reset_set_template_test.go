package account

import (
	"bytes"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

func TestResetSetTemplateShowsConfirmPasswordAndToggles(t *testing.T) {
	tmpl := pagetest.Visitor{Site: pagetest.Site(t), Language: "en"}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "reset_set_body", ResetSetView{}); err != nil {
		t.Fatalf("render reset set template: %v", err)
	}
	body := out.String()
	title := tmpl.T("reset_set_title")
	if !strings.Contains(body, "<h1>"+title+"</h1>") {
		t.Fatalf("expected localized title %q, got: %s", title, body)
	}
	if !strings.Contains(body, tmpl.T("reset_set_submit")) {
		t.Fatalf("expected localized submit label, got: %s", body)
	}

	if !strings.Contains(body, `name="confirm_password"`) {
		t.Fatalf("expected confirm password field, got: %s", body)
	}
	if !strings.Contains(body, `data-target="password"`) {
		t.Fatalf("expected password toggle target, got: %s", body)
	}
	if !strings.Contains(body, `data-target="confirm-password"`) {
		t.Fatalf("expected confirm password toggle target, got: %s", body)
	}
	if !strings.Contains(body, "icon-eye") || !strings.Contains(body, "icon-eye-off") {
		t.Fatalf("expected eye icons, got: %s", body)
	}
}
