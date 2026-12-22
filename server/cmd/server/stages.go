package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/taxonomy"
)

type stagePages struct {
	site        *page.Site
	records     stageRecords
	categories  *taxonomy.Taxonomy
	people      identity.Store
	affiliation *affiliation.Affiliation
	guards      access.Guards
	now         func() time.Time
}

type stageRecords struct {
	Configs   org.ConfigStore
	Domains   org.DomainStore
	Passports org.PassportReader
}

func newStagePages(site *page.Site, records stageRecords, categories *taxonomy.Taxonomy, people identity.Store, affiliation *affiliation.Affiliation, guards access.Guards, now func() time.Time) stagePages {
	return stagePages{site: site, records: records, categories: categories, people: people, affiliation: affiliation, guards: guards, now: now}
}

// Stage is one Organization's part of a Stream, as its Active Config has it.
type Stage struct {
	Org    string
	Key    string
	Config org.OrgConfig
}

func (s Stage) scope() org.Scope {
	return org.Scope{Org: s.Org, Stream: s.Key}
}

func (s Stage) name() string {
	return strings.TrimSpace(s.Config.Stream.Title)
}

// description drops the words that YAML and Python write for no value.
func (s Stage) description() string {
	description := strings.TrimSpace(s.Config.Stream.Description)
	switch strings.ToLower(description) {
	case "none", "null", "nil", "undefined":
		return ""
	}
	return description
}

func (s Stage) startableBy(user *access.User) bool {
	if user.IsPlatformAdmin || user.OrgSlug != s.Org {
		return false
	}
	return slices.ContainsFunc(org.AnchorStartRoles(s.Config), func(role string) bool {
		return slices.Contains(user.RoleSlugs, role)
	})
}

// Own finds the Stage in the address among those of the visitor's own Organization.
func (s stagePages) Own(w http.ResponseWriter, r *http.Request, visitor access.Verified) (Stage, bool) {
	if visitor.User.IsPlatformAdmin {
		http.NotFound(w, r)
		return Stage{}, false
	}
	return s.find(w, r, org.Scope{Org: visitor.User.OrgSlug, Stream: strings.TrimSpace(r.PathValue("stage"))})
}

// find answers itself when it is not ok.
func (s stagePages) find(w http.ResponseWriter, r *http.Request, scope org.Scope) (Stage, bool) {
	stage, err := s.load(r.Context(), scope)
	if errors.Is(err, org.ErrNotFound) {
		http.NotFound(w, r)
		return Stage{}, false
	}
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load stream", err, "failed to load Org Config for stream %s", scope.Stream)
		return Stage{}, false
	}
	return stage, true
}

func (s stagePages) load(ctx context.Context, scope org.Scope) (Stage, error) {
	config, err := org.LoadActiveConfig(ctx, s.records.Configs, scope)
	return Stage{Org: scope.Org, Key: scope.Stream, Config: config}, err
}

func stagePath(key string) string {
	return "/my/streams/" + strings.TrimSpace(key)
}

func stageStartPath(key string) string {
	return stagePath(key) + "/instance/start"
}

// stageEventsPath names the Organization because Platform Admin has none.
func stageEventsPath(scope org.Scope) string {
	return "/api/org/events?stream=" + url.QueryEscape(scope.Stream) + "&org=" + url.QueryEscape(scope.Org)
}
