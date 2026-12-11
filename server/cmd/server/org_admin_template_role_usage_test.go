package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestOrgAdminTemplateRoleUsageStates(t *testing.T) {
	tmpl := parseTestTemplates(t)

	view := OrgAdminView{
		ActivePanel: "roles",
		RoleRows: []OrgAdminRoleRow{
			{
				Slug:         "approver",
				Name:         "Approver",
				Palette:      "blue",
				InUse:        true,
				CanDelete:    false,
				DeleteReason: adminPolicyRoleInUse,
			},
			{
				Slug:      "qa-reviewer",
				Name:      "QA Reviewer",
				Palette:   "emerald",
				InUse:     false,
				CanDelete: true,
			},
		},
	}

	var out bytes.Buffer
	if err := tmpl.ExecuteTemplate(&out, "org_admin_body", view); err != nil {
		t.Fatalf("render org admin template: %v", err)
	}
	body := out.String()
	compactBody := strings.Join(strings.Fields(body), " ")

	if !strings.Contains(body, `data-role-palette="blue"`) || !strings.Contains(body, `data-role-palette="emerald"`) {
		t.Fatalf("expected role palette attributes in output, got: %s", body)
	}
	editRoleAria := testCatalogT(t, "org_admin_edit_role_aria")
	deleteRoleAria := testCatalogT(t, "org_admin_delete_role_aria")
	roleInUseTitle := testCatalogT(t, adminPolicyRoleInUse)
	if !strings.Contains(compactBody, `aria-label="`+editRoleAria+`"`) || !strings.Contains(compactBody, `title="`+roleInUseTitle+`"`) || !strings.Contains(compactBody, `disabled`) {
		t.Fatalf("expected in-use edit button to be disabled, got: %s", body)
	}
	if !strings.Contains(compactBody, `aria-label="`+deleteRoleAria+`"`) || !strings.Contains(compactBody, `title="`+roleInUseTitle+`"`) || !strings.Contains(compactBody, `disabled`) {
		t.Fatalf("expected in-use delete button to be disabled, got: %s", body)
	}
	if strings.Contains(body, `id="edit-role-approver"`) || strings.Contains(body, `id="delete-role-approver"`) {
		t.Fatalf("did not expect dialogs for in-use role, got: %s", body)
	}
	if !strings.Contains(compactBody, testCatalogT(t, "org_admin_not_used")) {
		t.Fatalf("expected unused role helper text, got: %s", body)
	}
	if !strings.Contains(body, `id="edit-role-qa-reviewer"`) || !strings.Contains(body, `id="delete-role-qa-reviewer"`) {
		t.Fatalf("expected dialogs for unused role, got: %s", body)
	}
	if strings.Contains(compactBody, `dialog-title u-text-danger">Role in use`) {
		t.Fatalf("did not expect role-in-use dialog title, got: %s", body)
	}
	if strings.Contains(body, "Remove the role from the users that have it before continuing with the action.") {
		t.Fatalf("did not expect role-in-use dialog copy, got: %s", body)
	}
}
