package main

import (
	"cmp"
	"context"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

// Console shows the panel that the address names.
func (s organizationPages) Console(w http.ResponseWriter, r *http.Request, admin access.OrgAdmin) {
	s.render(w, r, admin.User, consoleErrors{})
}

func (s organizationPages) ToProfile(w http.ResponseWriter, r *http.Request, _ access.OrgAdmin) {
	http.Redirect(w, r, page.OrganizationPath("profile"), http.StatusSeeOther)
}

func panelToShow(r *http.Request, errs consoleErrors) string {
	if strings.TrimSpace(errs.Role) != "" {
		return "roles"
	}
	if strings.TrimSpace(errs.Users) != "" || strings.TrimSpace(errs.Invite) != "" {
		return "members"
	}
	if strings.TrimSpace(errs.Organization) != "" {
		return "profile"
	}
	if r != nil {
		switch strings.TrimSuffix(r.URL.Path, "/") {
		case page.OrganizationPath("roles"):
			return "roles"
		case page.OrganizationPath("members"):
			return "members"
		}
	}
	return "profile"
}

func (s organizationPages) loadConsole(ctx context.Context, user *access.User) (*identity.Org, []identity.Role, []memberRow, []inviteRow, error) {
	org, err := s.people.GetOrganizationBySlug(ctx, user.OrgSlug)
	if err != nil || org == nil {
		return nil, nil, nil, nil, identity.ErrNotFound
	}
	roles := identity.PickableRoles(org.Roles)

	identityUsers, identityUsersErr := s.people.ListOrganizationUsers(ctx, org.Slug)
	if identityUsersErr != nil {
		return nil, nil, nil, nil, identityUsersErr
	}
	orgUsers := memberRowsOf(page.RoleOptions(roles), identityUsers)
	markOwnRow(orgUsers, user)

	if memberships, membershipsErr := s.people.ListOrganizationMemberships(ctx, org.Slug); membershipsErr == nil {
		return org, roles, orgUsers, inviteRowsOf(memberships, roles, s.now()), nil
	}
	return org, roles, orgUsers, nil, nil
}

func (s organizationPages) render(w http.ResponseWriter, r *http.Request, user *access.User, errs consoleErrors) {
	errs.Organization = strings.TrimSpace(errs.Organization)
	errs.Role = strings.TrimSpace(errs.Role)
	errs.Invite = strings.TrimSpace(errs.Invite)
	errs.Users = strings.TrimSpace(errs.Users)
	activePanel := panelToShow(r, errs)

	org, roles, orgUsers, orgInvites, err := s.loadConsole(context.Background(), user)
	if err != nil {
		if !errors.Is(err, identity.ErrNotFound) {
			log.Printf("failed to load org-admin state for org %s: %v", user.OrgSlug, err)
		}
		http.Error(w, "organization not found", http.StatusNotFound)
		return
	}
	roleRows := roleRowsOf(roles, orgUsers, orgInvites)
	pendingInvites := onlyPending(orgInvites)

	member := access.ForAffiliation(user)
	member.OrgSlug = org.Slug
	pendingJoins, pendingJoinErr := s.affiliation.JoinRequests(context.Background(), member)
	if pendingJoinErr != nil {
		log.Printf("failed to load pending join requests for org %s: %v", org.Slug, pendingJoinErr)
		http.Error(w, "failed to load pending join requests", http.StatusInternalServerError)
		return
	}

	view := consoleView{
		Base:                s.site.BaseFor(r, user.Person(), "org_admin_body"),
		Breadcrumbs:         consoleBreadcrumbs(activePanel),
		ActivePanel:         activePanel,
		Organization:        *org,
		OrganizationLogoURL: page.OrganizationPath("logo/" + strings.TrimSpace(org.LogoFileID)),
		OrganizationError:   errs.Organization,
		RoleError:           errs.Role,
		RoleDialogAction:    strings.TrimSpace(errs.RoleAction),
		RoleDialogSlug:      strings.TrimSpace(errs.RoleSlug),
		RoleDialogName:      strings.TrimSpace(errs.RoleName),
		RoleDialogPalette:   strings.TrimSpace(errs.RolePalette),
		InviteError:         errs.Invite,
		UsersError:          errs.Users,
		Roles:               roles,
		RoleRows:            roleRows,
		Users:               orgUsers,
		Invites:             pendingInvites,
		PendingJoinRequests: page.JoinRequestRows(pendingJoins, roles),
		Error:               cmp.Or(errs.Organization, errs.Role, errs.Invite, errs.Users),
	}
	if strings.TrimSpace(org.LogoFileID) == "" {
		view.OrganizationLogoURL = ""
	}
	if page.SwapsConsole(r) {
		if err := s.site.Render(w, r, "admin_console", consoleFrame(view)); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
		}
		return
	}
	if err := s.site.Render(w, r, "org_admin.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s organizationPages) renderFailure(w http.ResponseWriter, r *http.Request, user *access.User, errs consoleErrors, err error, message string, args ...interface{}) {
	page.LogError(r, err, message, args...)
	s.render(w, r, user, errs)
}

func logCapabilityCheckError(err error, message string, args ...interface{}) {
	if err == nil {
		return
	}
	log.Printf(message+": %v", append(args, err)...)
}
