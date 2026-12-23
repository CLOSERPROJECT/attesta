package main

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

// usedInVisibility is the ADR-0025 visibility rule for the downstream direction,
// per Passport: signed-in members of its issuing Org and Platform Admin only. It
// is a predicate rather than a check on the root so a trace cannot expand into
// other Organizations' consumers. The upstream tree is public and needs no check.
func (s publicPages) usedInVisibility(r *http.Request) func(org.DPPRecord) bool {
	visitor, err := s.guards.Visitor(r)
	if err != nil {
		return func(org.DPPRecord) bool { return false }
	}
	if visitor.User.IsPlatformAdmin {
		return func(org.DPPRecord) bool { return true }
	}
	if !visitor.MayUseApp() {
		return func(org.DPPRecord) bool { return false }
	}
	slug := strings.TrimSpace(visitor.User.OrgSlug)
	return func(rec org.DPPRecord) bool { return slug != "" && slug == rec.Org }
}

// chain is empty when the store fails: the page is still the Passport, only the
// optional sections drop out.
func (s publicPages) chain(r *http.Request, rec org.DPPRecord) (inputs, usedIn []*org.PassportNode, showUsedIn bool) {
	if len(rec.Inputs) > 0 {
		if tree, err := org.TracePassports(r.Context(), s.passports, rec, org.TraceUp, org.TraceLimits{}, nil); err == nil {
			inputs = tree.Children
		}
	}
	usedInVisible := s.usedInVisibility(r)
	if usedInVisible(rec) {
		if tree, err := org.TracePassports(r.Context(), s.passports, rec, org.TraceDown, org.TraceLimits{Depth: 1}, usedInVisible); err == nil {
			usedIn, showUsedIn = tree.Children, true
		}
	}
	return inputs, usedIn, showUsedIn
}

type chainResponse struct {
	Direction org.TraceDirection `json:"direction"`
	Root      org.PassportNode   `json:"root"`
}

// servePassportChain is GET {digital link}/chain?direction=up|down&depth=n.
func (s publicPages) servePassportChain(w http.ResponseWriter, r *http.Request, rec org.DPPRecord) {
	dir := org.TraceUp
	switch strings.TrimSpace(r.URL.Query().Get("direction")) {
	case "", "up":
	case "down":
		dir = org.TraceDown
	default:
		http.Error(w, "direction must be up or down", http.StatusBadRequest)
		return
	}
	depth := 0
	if raw := strings.TrimSpace(r.URL.Query().Get("depth")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 {
			http.Error(w, "depth must be a positive integer", http.StatusBadRequest)
			return
		}
		depth = n
	}
	w.Header().Add("Vary", "Cookie")
	usedInVisible := s.usedInVisibility(r)
	if dir == org.TraceDown && !usedInVisible(rec) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	root, err := org.TracePassports(r.Context(), s.passports, rec, dir, org.TraceLimits{Depth: depth}, usedInVisible)
	if err != nil {
		http.Error(w, "failed to trace passport chain", http.StatusInternalServerError)
		return
	}
	base := page.RequestOrigin(r)
	absolutizePassportLinks(&root, base)
	writeJSON(w, chainResponse{Direction: dir, Root: root})
}

func absolutizePassportLinks(n *org.PassportNode, base string) {
	n.Passport.DigitalLink = untp.AbsoluteURL(base, n.Passport.DigitalLink)
	for _, c := range n.Children {
		absolutizePassportLinks(c, base)
	}
}
