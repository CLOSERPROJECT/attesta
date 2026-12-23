package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

const platformAdminOrganizationsPerPage = 12

func normalizePlatformAdminPage(raw int, totalItems int) int {
	totalPages := 1
	if totalItems > 0 {
		totalPages = (totalItems + platformAdminOrganizationsPerPage - 1) / platformAdminOrganizationsPerPage
	}
	if raw < 1 {
		return 1
	}
	if raw > totalPages {
		return totalPages
	}
	return raw
}

func platformAdminListStateFromRequest(r *http.Request) (string, int) {
	if r == nil {
		return "", 1
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	shownPage := page.Number(r.URL.Query().Get("page"), 1)
	if r.Method == http.MethodPost {
		if value := strings.TrimSpace(r.FormValue("q")); value != "" || query == "" {
			query = value
		}
		shownPage = page.Number(r.FormValue("page"), shownPage)
	}
	return query, shownPage
}

func platformAdminPath(query string, shownPage int) string {
	values := url.Values{}
	if trimmedQuery := strings.TrimSpace(query); trimmedQuery != "" {
		values.Set("q", trimmedQuery)
	}
	if shownPage > 1 {
		values.Set("page", strconv.Itoa(shownPage))
	}
	base := page.AdminPath("organizations")
	if encoded := values.Encode(); encoded != "" {
		return base + "?" + encoded
	}
	return base
}

func redirectPlatformAdminWithMessage(w http.ResponseWriter, r *http.Request, query string, page int, catalogCode string, msgArgs ...any) {
	target := platformAdminPath(query, page)
	trimmed := strings.TrimSpace(catalogCode)
	if trimmed == "" {
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}
	values := url.Values{}
	if parsed, err := url.Parse(target); err == nil {
		values = parsed.Query()
		target = parsed.Path
	}
	values.Set("confirmation", trimmed)
	for i := 0; i+1 < len(msgArgs); i += 2 {
		key := strings.TrimSpace(fmt.Sprint(msgArgs[i]))
		if key == "" {
			continue
		}
		values.Set("flash_"+key, strings.TrimSpace(fmt.Sprint(msgArgs[i+1])))
	}
	http.Redirect(w, r, target+"?"+values.Encode(), http.StatusSeeOther)
}

// platformAdminConfirmation puts in the detail that redirectPlatformAdminWithMessage added.
func (s *Server) platformAdminConfirmation(r *http.Request, key string) string {
	key = strings.TrimSpace(key)
	detail := s.site.FlashCode(r, "flash_detail")
	if key == "" || detail == "" {
		return key
	}
	return s.site.Text(r, key, "detail", s.site.Text(r, detail))
}

func platformAdminOrganizationRows(ctx context.Context, organizations []identity.Org, idp identity.Store) []PlatformAdminOrganizationRow {
	rows := make([]PlatformAdminOrganizationRow, len(organizations))
	var wg sync.WaitGroup
	for i, organization := range organizations {
		wg.Add(1)
		go func(i int, organization identity.Org) {
			defer wg.Done()
			row := PlatformAdminOrganizationRow{
				Name:             organization.Name,
				Slug:             organization.Slug,
				LogoAttachmentID: strings.TrimSpace(organization.LogoFileID),
			}
			if idp != nil && (strings.TrimSpace(organization.ID) != "" || strings.TrimSpace(organization.Slug) != "") {
				memberships, err := idp.ListOrganizationMembershipsLite(ctx, organization)
				if err != nil {
					log.Printf("failed to list organization memberships for %s: %v", organization.Slug, err)
				} else {
					row.OrgAdminEmails, row.PendingOrgAdminEmails = summarizePlatformOrgAdminMemberships(
						filterPlatformOrgAdminMemberships(memberships),
					)
				}
			}
			row.OrgAdminStatus, row.OrgAdminStatusClassName = platformOrgAdminStatusKey(row.OrgAdminEmails, row.PendingOrgAdminEmails)
			rows[i] = row
		}(i, organization)
	}
	wg.Wait()
	return rows
}

func filterPlatformOrgAdminMemberships(memberships []identity.Membership) []identity.Membership {
	out := make([]identity.Membership, 0, len(memberships))
	for _, membership := range memberships {
		if !membership.IsOrgAdmin {
			continue
		}
		out = append(out, membership)
	}
	return out
}

func summarizePlatformOrgAdminMemberships(memberships []identity.Membership) ([]string, []string) {
	accepted := map[string]struct{}{}
	pending := map[string]struct{}{}
	for _, membership := range memberships {
		if !membership.IsOrgAdmin || identity.IsPlatformAdmin(membership.Email) {
			continue
		}
		email := strings.TrimSpace(membership.Email)
		if email == "" {
			continue
		}
		if membership.Confirmed {
			accepted[email] = struct{}{}
			continue
		}
		pending[email] = struct{}{}
	}
	return sortedStringKeys(accepted), sortedStringKeys(pending)
}

func sortedStringKeys(items map[string]struct{}) []string {
	if len(items) == 0 {
		return nil
	}
	out := make([]string, 0, len(items))
	for item := range items {
		out = append(out, item)
	}
	sort.Strings(out)
	return out
}

func platformOrgAdminStatusKey(accepted []string, pending []string) (string, string) {
	switch {
	case len(accepted) > 0:
		return paStatusOrgAdminAccepted, "accepted"
	case len(pending) > 0:
		return paStatusOrgAdminPending, "pending"
	default:
		return paStatusOrgAdminMissing, "missing"
	}
}
