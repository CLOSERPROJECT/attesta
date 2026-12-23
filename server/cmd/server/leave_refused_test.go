package main

import (
	"html"
	"net/http"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
)

// One area sends the reason along in the address, and another one shows it.
func TestHomeSaysWhyNobodyMayLeave(t *testing.T) {
	app := appUnderTest(t)
	reason := `<div class="error">` + html.EscapeString(pagetest.Visitor{Site: pagetest.Site(t, areaTemplateFuncs()...), Language: "en"}.T("home_leave_sole_admin")) + `</div>`

	if home := app.ask(t, "Org admin", http.MethodGet, "/my"); home.Code != http.StatusOK || strings.Contains(home.Body.String(), reason) {
		t.Fatalf("before: %d, or the reason is there already", home.Code)
	}
	refused := app.ask(t, "Org admin", http.MethodPost, "/my/leave-organization")
	home := app.ask(t, "Org admin", http.MethodGet, refused.Header().Get("Location"))
	if home.Code != http.StatusOK || !strings.Contains(home.Body.String(), reason) {
		t.Errorf("%d %s does not say %q", home.Code, refused.Header().Get("Location"), reason)
	}
}
