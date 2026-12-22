package org

import (
	"strings"
	"testing"
)

func TestParseOrgConfigYAMLTaskRoles(t *testing.T) {
	const catalog = "roles:\n  - slug: operator\n  - slug: auditor\n"
	const unknown = `jobs.work Task "start": unknown role "operatr" (known: operator, auditor)`
	const malformed = `jobs.work Task "start": roles must be a list of non-empty strings`
	const none = `jobs.work Task "start": roles is missing, so nobody could complete it`
	tests := []struct {
		name, catalog, roles, wantErr string
	}{
		{name: "known", catalog: catalog, roles: "[auditor]"},
		{name: "misspelled", catalog: catalog, roles: "[operator, operatr]", wantErr: unknown},
		{name: "empty list", catalog: catalog, roles: "[]", wantErr: none},
		{name: "left out", catalog: catalog, wantErr: none},
		{name: "no list", roles: "[operatr]"},
		{name: "not a list", catalog: catalog, roles: "operator", wantErr: malformed},
		{name: "empty string", catalog: catalog, roles: `[operator, ""]`, wantErr: malformed},
		{name: "not a string", catalog: catalog, roles: "[1]", wantErr: malformed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw := strings.Replace(string(secondStreamConfigYAML), "[operator]", tt.roles, 1)
			_, err := ParseOrgConfigYAML([]byte(tt.catalog + raw))
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != tt.wantErr {
				t.Fatalf("error = %q, want %q", got, tt.wantErr)
			}
		})
	}
}
