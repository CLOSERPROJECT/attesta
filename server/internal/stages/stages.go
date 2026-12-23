// Package stages is the stage pages: the home at /my and the page of one Stage, where an
// Organization sees its own part of a Stream and the work that waits in it. The Platform
// Admin reads the same page of any Organization.
package stages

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

type Pages struct {
	site        *page.Site
	records     Records
	categories  *taxonomy.Taxonomy
	people      identity.Store
	affiliation *affiliation.Affiliation
	guards      access.Guards
	now         func() time.Time
}

type Records struct {
	Configs   org.ConfigStore
	Domains   org.DomainStore
	Passports org.PassportReader
}

func New(site *page.Site, records Records, categories *taxonomy.Taxonomy, people identity.Store, affiliation *affiliation.Affiliation, guards access.Guards, now func() time.Time) Pages {
	return Pages{site: site, records: records, categories: categories, people: people, affiliation: affiliation, guards: guards, now: now}
}

// Stage is one Organization's part of a Stream, as its Active Config has it.
type Stage struct {
	org    string
	key    string
	config org.OrgConfig
}

func (s Stage) scope() org.Scope {
	return org.Scope{Org: s.org, Stream: s.key}
}

func (s Stage) name() string {
	return strings.TrimSpace(s.config.Stream.Title)
}

// description drops the words that YAML and Python write for no value.
func (s Stage) description() string {
	description := strings.TrimSpace(s.config.Stream.Description)
	switch strings.ToLower(description) {
	case "none", "null", "nil", "undefined":
		return ""
	}
	return description
}

func (s Stage) startableBy(user *access.User) bool {
	if user.IsPlatformAdmin || user.OrgSlug != s.org {
		return false
	}
	return slices.ContainsFunc(org.AnchorStartRoles(s.config), func(role string) bool {
		return slices.Contains(user.RoleSlugs, role)
	})
}

// Own finds the Stage in the address among those of the visitor's own Organization.
func (s Pages) Own(w http.ResponseWriter, r *http.Request, visitor access.Verified) (Stage, bool) {
	if visitor.User.IsPlatformAdmin {
		http.NotFound(w, r)
		return Stage{}, false
	}
	return s.find(w, r, org.Scope{Org: visitor.User.OrgSlug, Stream: strings.TrimSpace(r.PathValue("stage"))})
}

// find answers itself when it is not ok.
func (s Pages) find(w http.ResponseWriter, r *http.Request, scope org.Scope) (Stage, bool) {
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

func (s Pages) load(ctx context.Context, scope org.Scope) (Stage, error) {
	config, err := org.LoadActiveConfig(ctx, s.records.Configs, scope)
	return Stage{org: scope.Org, key: scope.Stream, config: config}, err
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
