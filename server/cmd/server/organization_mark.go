package main

import (
	"context"
	"log"
	"net/url"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

type organizationDirectory map[string]page.OrganizationMark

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
		mark := page.OrganizationMark{Name: name, Initials: page.Initials(name)}
		if strings.TrimSpace(o.LogoFileID) != "" {
			mark.LogoURL = "/organization/logo/" + url.PathEscape(slug)
		}
		directory[slug] = mark
	}
	return directory
}

func (d organizationDirectory) mark(slug string) page.OrganizationMark {
	if mark, ok := d[slug]; ok {
		return mark
	}
	return page.OrganizationMark{Name: slug, Initials: page.Initials(slug)}
}
