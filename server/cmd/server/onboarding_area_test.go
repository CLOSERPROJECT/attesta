package main

import (
	"context"
	"html"
	"net/http"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
	"github.com/CLOSERPROJECT/attesta/server/internal/affiliation"
	"github.com/CLOSERPROJECT/attesta/server/internal/identity"
	"github.com/CLOSERPROJECT/attesta/server/internal/mail"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/page/pagetest"
	"github.com/CLOSERPROJECT/attesta/server/internal/router"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

// onboardingTestArea is onboarding behind the real guards. A test sets what it needs.
type onboardingTestArea struct {
	identity   identity.Store
	authorizer access.Authorizer
	site       *page.Site
	now        func() time.Time
	requests   affiliation.Store
}

func (a *onboardingTestArea) nowUTC() time.Time { return a.now().UTC() }

func (a *onboardingTestArea) members() *affiliation.Affiliation {
	if a.requests == nil {
		a.requests = affiliation.NewMemoryStore()
	}
	return affiliation.New(a.identity, a.requests, &mail.Recorder{}, a.nowUTC, nil)
}

// ServeHTTP repeats the onboarding rows of cmd/server, which judges them in its route tests.
func (a *onboardingTestArea) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	is := access.New(a.identity, a.members(), a.authorizer, a.nowUTC)
	on := newOnboardingPages(a.site, a.identity, a.members())
	router.New(router.WithSlash(
		is.Unaffiliated("GET /my/onboarding", on.Start),
		is.Unaffiliated("POST /my/onboarding", on.Decide),
		is.FreeToAsk("GET /my/onboarding/join", on.JoinForm),
		is.FreeToAsk("POST /my/onboarding/join", on.Join),
		is.FreeToAsk("GET /my/onboarding/request-organization", on.RequestForm),
		is.FreeToAsk("POST /my/onboarding/request-organization", on.Request),
		is.Verified("POST /my/leave-organization", on.Leave),
	)...).ServeHTTP(w, r)
}

func onboardingVisitor(t testing.TB) pagetest.Visitor {
	t.Helper()
	return pagetest.Visitor{Site: pagetest.Site(t), Language: "en"}
}

func onboardingText(t testing.TB, key string) string {
	t.Helper()
	return html.EscapeString(onboardingVisitor(t).T(key))
}

// failingRequests fails the calls whose error is set.
type failingRequests struct {
	affiliation.Store
	findJoinErr       error
	findCreationErr   error
	deleteJoinErr     error
	deleteCreationErr error
}

func (s failingRequests) FindPendingJoinRequestByUser(ctx context.Context, userID string) (*affiliation.JoinRequest, error) {
	if s.findJoinErr != nil {
		return nil, s.findJoinErr
	}
	return s.Store.FindPendingJoinRequestByUser(ctx, userID)
}

func (s failingRequests) FindPendingOrganizationCreationRequestByUser(ctx context.Context, userID string) (*affiliation.OrganizationCreationRequest, error) {
	if s.findCreationErr != nil {
		return nil, s.findCreationErr
	}
	return s.Store.FindPendingOrganizationCreationRequestByUser(ctx, userID)
}

func (s failingRequests) DeleteJoinRequest(ctx context.Context, id primitive.ObjectID) error {
	if s.deleteJoinErr != nil {
		return s.deleteJoinErr
	}
	return s.Store.DeleteJoinRequest(ctx, id)
}

func (s failingRequests) DeleteOrganizationCreationRequest(ctx context.Context, id primitive.ObjectID) error {
	if s.deleteCreationErr != nil {
		return s.deleteCreationErr
	}
	return s.Store.DeleteOrganizationCreationRequest(ctx, id)
}
