package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestRolePillRowTemplate(t *testing.T) {
	tmpl := parseTestTemplates(t)

	var out bytes.Buffer
	view := RolePillRowView{
		Size: "sm",
		Pills: []RolePillView{
			{Label: "QA", Palette: "emerald"},
			{Label: "Ops", Palette: "orange"},
		},
	}
	if err := tmpl.ExecuteTemplate(&out, "role_pill_row", view); err != nil {
		t.Fatalf("render role_pill_row: %v", err)
	}
	body := out.String()
	for _, want := range []string{
		`class="role-pill-row"`,
		`class="pill role-pill pill-sm"`,
		`data-role-palette="emerald"`,
		">QA<",
		`data-role-palette="orange"`,
		">Ops<",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected %q in role_pill_row, got:\n%s", want, body)
		}
	}
}

func TestRolePillRowTemplateEmptyPillsRendersNothing(t *testing.T) {
	tmpl := parseTestTemplates(t)
	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "role_pill_row", RolePillRowView{}); err != nil {
		t.Fatalf("render role_pill_row: %v", err)
	}
	if strings.TrimSpace(out.String()) != "" {
		t.Fatalf("expected empty output, got: %q", out.String())
	}
}
