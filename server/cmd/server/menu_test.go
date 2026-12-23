package main

import (
	"net/http"
	"strings"
	"testing"
)

func TestOnlyThePlatformAdminFindsTheConsoleInTheMenu(t *testing.T) {
	app := appUnderTest(t)
	for visitor, want := range map[string]bool{"Platform Admin": true, "Org admin": false, "member": false} {
		body := app.ask(t, visitor, http.MethodGet, "/my").Body.String()
		if strings.Contains(body, `href="/admin"`) != want {
			t.Errorf("%s: a link to the console is there = %v, want %v:\n%s", visitor, !want, want, body)
		}
	}
}
