package main

import (
	"context"
	"errors"
	"log"
	"net/http"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

func (s stagePages) Home(w http.ResponseWriter, r *http.Request, visitor access.Verified) {
	user := visitor.User
	if !user.IsPlatformAdmin {
		if landing := s.guards.Landing(user, ""); landing != page.HomePath {
			http.Redirect(w, r, page.WithNotice(landing, r.URL.Query().Get("notice")), http.StatusSeeOther)
			return
		}
	}
	r = r.WithContext(withActNowMemo(r.Context()))
	var discoveryCatalog *StageCatalogView
	if !user.IsPlatformAdmin {
		candidates, err := s.ownStages(r.Context(), user)
		if err != nil {
			page.LogError(r, err, "list discovery streams")
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		if len(candidates) > 0 {
			categories, err := s.categories.Tree(r.Context(), page.Language(r))
			if err != nil {
				page.LogError(r, err, "load discovery taxonomy")
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			catalog, ok := s.catalog(w, r, catalogSpec{
				ID:              homeCatalogID,
				FormID:          "home-stream-discovery-filter",
				Action:          page.HomePath,
				ResultsID:       homeCatalogResultsID,
				CatalogTemplate: "home_stream_discovery_catalog",
				EmptyHintKey:    "my_home_discovery_empty_hint",
			}, categories, candidates)
			if !ok {
				return
			}
			discoveryCatalog = &catalog
		}
	}
	pendingJoins, joinErr := s.joinAttentionRows(r.Context(), user)
	if joinErr != nil {
		page.LogError(r, joinErr, "load join attention for home")
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	pendingStreams, streamErr := s.listYourTurn(r.Context(), user)
	if streamErr != nil {
		page.LogError(r, streamErr, "load stream attention for home")
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	upcomingStreams, upcomingErr := s.listUpcoming(r.Context(), user)
	if upcomingErr != nil {
		page.LogError(r, upcomingErr, "load upcoming streams for home")
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	var pendingOrgCreation []page.OrganizationRequestRow
	if user.IsPlatformAdmin {
		pendingOrgCreation = s.organizationRequestRows(r.Context())
	}
	yourTurnBand := buildYourTurnBand(pendingStreams, 1)
	upcomingBand := buildUpcomingBand(upcomingStreams, 1)
	joinRequestsBand := buildJoinRequestsBand(pendingJoins, 1)
	orgCreationBand := buildOrgCreationBand(pendingOrgCreation, 1)
	base := s.site.BaseFor(r, user.Person(), "home_picker_body")
	view := homeView{
		Base:                       base,
		DiscoveryCatalog:           discoveryCatalog,
		PendingJoinRequests:        joinRequestsBand.PendingJoinRequests,
		PendingStreamActions:       yourTurnBand.PendingStreamActions,
		UpcomingStreams:            upcomingBand.UpcomingStreams,
		YourTurnBand:               yourTurnBand,
		UpcomingBand:               upcomingBand,
		JoinRequestsBand:           joinRequestsBand,
		OrgCreationBand:            orgCreationBand,
		PendingOrgCreationRequests: orgCreationBand.PendingOrgCreationRequests,
		Error:                      s.site.FlashCode(r, "home_error"),
		Confirmation:               s.site.FlashCode(r, "home_confirmation"),
	}
	if key := s.site.FlashCode(r, "notice"); key != "" {
		view.Confirmation = key
	}
	if err := s.site.Render(w, r, "home.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

type homeView struct {
	page.Base
	DiscoveryCatalog           *StageCatalogView
	PendingJoinRequests        []page.JoinRequestRow
	PendingStreamActions       []yourTurnItem
	UpcomingStreams            []upcomingItem
	YourTurnBand               yourTurnBandView
	UpcomingBand               upcomingBandView
	JoinRequestsBand           joinRequestsBandView
	OrgCreationBand            orgCreationBandView
	PendingOrgCreationRequests []page.OrganizationRequestRow
	Error                      string
	Confirmation               string
}

// ownStages lists the stages of the user's Organization, the ones that the user can start
// first. One broken stage must not blank /my, so it only logs what fails to load.
func (s stagePages) ownStages(ctx context.Context, user *access.User) ([]stageCandidate, error) {
	if !s.hasStages(user) {
		return nil, nil
	}
	keys, err := s.records.Configs.ListStreams(ctx, user.OrgSlug)
	if err != nil {
		return nil, err
	}
	var startable, rest []stageCandidate
	for _, key := range keys {
		stage, err := s.load(ctx, org.Scope{Org: user.OrgSlug, Stream: key})
		if errors.Is(err, org.ErrNotFound) {
			continue
		}
		if err != nil {
			log.Printf("discovery: load stage %s/%s: %v", user.OrgSlug, key, err)
			continue
		}
		card, err := s.card(ctx, stage, stage.Org, user.RoleSlugs)
		if err != nil {
			log.Printf("discovery: card for stage %s/%s: %v", stage.Org, stage.Key, err)
			continue
		}
		card.Href = stagePath(stage.Key) + "/"
		if stage.startableBy(user) {
			managed := managedStageCardView{Card: card, Startable: true, StartAction: stageStartPath(stage.Key)}
			startable = append(startable, candidateFor(stage, managed))
			continue
		}
		rest = append(rest, candidateFor(stage, managedStageCardView{Card: card}))
	}
	return append(startable, rest...), nil
}

func (s stagePages) joinAttentionRows(ctx context.Context, user *access.User) ([]page.JoinRequestRow, error) {
	visitor := access.ForAffiliation(user)
	pending, err := s.affiliation.JoinRequests(ctx, visitor)
	if err != nil {
		return nil, err
	}
	if len(pending) == 0 {
		return nil, nil
	}
	var roles []identity.Role
	if org, orgErr := s.people.GetOrganizationBySlug(ctx, visitor.OrgSlug); orgErr == nil && org != nil {
		roles = identity.PickableRoles(org.Roles)
	}
	return page.JoinRequestRows(pending, roles), nil
}

// organizationRequestRows leaves the rest of the page standing when they cannot be listed.
func (s stagePages) organizationRequestRows(ctx context.Context) []page.OrganizationRequestRow {
	requests, err := s.affiliation.OrganizationCreationRequests(ctx)
	if err != nil {
		log.Printf("failed to list pending organization creation requests: %v", err)
		return nil
	}
	return page.OrganizationRequestRows(requests)
}
