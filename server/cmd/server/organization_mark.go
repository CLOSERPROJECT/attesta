package main

import (
	"context"
	"log"
	"net/url"
	"strings"
)

// OrganizationMarkView is a logo, or initials, next to the name.
type OrganizationMarkView struct {
	Name     string
	LogoURL  string
	Initials string
}

type organizationDirectory map[string]OrganizationMarkView

// organizationDirectory asks the identity store once, so a page should call it once.
// Without an answer the page still works, with slugs for names.
func (s *Server) organizationDirectory(ctx context.Context) organizationDirectory {
	directory := organizationDirectory{}
	if s.identity == nil {
		return directory
	}
	orgs, err := s.identity.ListOrganizations(ctx)
	if err != nil {
		log.Printf("organization names: %v", err)
		return directory
	}
	for _, o := range orgs {
		slug := strings.TrimSpace(o.Slug)
		name := firstNonEmpty(strings.TrimSpace(o.Name), slug)
		mark := OrganizationMarkView{Name: name, Initials: organizationInitials(name)}
		if strings.TrimSpace(o.LogoFileID) != "" {
			mark.LogoURL = "/organization/logo/" + url.PathEscape(slug)
		}
		directory[slug] = mark
	}
	return directory
}

func (d organizationDirectory) mark(slug string) OrganizationMarkView {
	if mark, ok := d[slug]; ok {
		return mark
	}
	return OrganizationMarkView{Name: slug, Initials: organizationInitials(slug)}
}
