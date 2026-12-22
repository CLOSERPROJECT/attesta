package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

// OrgDPPPageView is the public Digital Link HTML page for a locked org DPP.
type OrgDPPPageView struct {
	PageBase
	DigitalLink  string
	GTIN         string
	Lot          string
	Serial       string
	IssuedAt     string
	ProductName  string
	Description  string
	Org          string
	SubjectID    string
	SnapshotJSON string
	// Inputs is the public upstream DAG below this Passport; UsedIn is set only
	// for viewers allowed to see consumers (ShowUsedIn).
	Inputs     []*org.PassportNode
	UsedIn     []*org.PassportNode
	ShowUsedIn bool
}

func (s *Server) loadOrgDPPByIdentity(ctx context.Context, gtin, lot, serial string) (org.DPPRecord, bool) {
	s.ensureOrgStores()
	if s.orgDPPs == nil {
		return org.DPPRecord{}, false
	}
	rec, err := s.orgDPPs.GetByIdentity(ctx, gtin, lot, serial)
	if err != nil {
		return org.DPPRecord{}, false
	}
	return rec, true
}

func (s *Server) serveOrgDPP(w http.ResponseWriter, r *http.Request, rec org.DPPRecord) {
	link := strings.TrimSpace(rec.DigitalLink)
	if link == "" {
		link = untp.URL(rec.GTIN, rec.Lot, rec.Serial)
	}
	if linkType := strings.TrimSpace(r.URL.Query().Get("linkType")); linkType != "" {
		scope, ok := untp.LinksetScope(linkType)
		if !ok {
			http.NotFound(w, r)
			return
		}
		serveUNTPLinkset(w, r, link, scope)
		return
	}
	if untp.PrefersLinkset(r) {
		serveUNTPLinkset(w, r, link, "all")
		return
	}
	if prefersJSONResponse(r) {
		writeJSON(w, org.BuildDPPCredential(requestBaseURL(r), rec))
		return
	}

	productName := strings.TrimSpace(rec.ProductName)
	if productName == "" {
		productName = s.msg(r, "dpp_chrome_subtitle")
	}
	snapshotJSON := "{}"
	if rec.Snapshot != nil {
		if raw, err := json.MarshalIndent(org.PrintFiles(rec.Snapshot), "", "  "); err == nil {
			snapshotJSON = string(raw)
		}
	}
	view := OrgDPPPageView{
		PageBase:     s.pageBase(r, "org_dpp_body", "", productName),
		DigitalLink:  link,
		GTIN:         rec.GTIN,
		Lot:          rec.Lot,
		Serial:       rec.Serial,
		IssuedAt:     rec.IssuedAt,
		ProductName:  productName,
		Description:  strings.TrimSpace(rec.Description),
		Org:          rec.Org,
		SubjectID:    rec.SubjectID,
		SnapshotJSON: snapshotJSON,
	}
	view.Inputs, view.UsedIn, view.ShowUsedIn = s.orgDPPChainView(r, rec)
	w.Header().Add("Vary", "Cookie")
	if err := s.render(w, r, "org_dpp.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func serveUNTPLinkset(w http.ResponseWriter, r *http.Request, link, scope string) {
	linkset := untp.BuildLinkset(requestBaseURL(r), link)
	if scope != "all" {
		filtered, ok := untp.FilterLinkset(linkset, scope)
		if !ok {
			http.NotFound(w, r)
			return
		}
		linkset = filtered
	}
	w.Header().Set("Content-Type", "application/linkset+json")
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(linkset)
}

// usedInVisibility is the ADR-0025 visibility rule for the downstream direction,
// per Passport: signed-in members of its issuing Org and Platform Admin only. It
// is a predicate rather than a check on the root so a trace cannot expand into
// other Organizations' consumers. The upstream tree is public and needs no check.
func (s *Server) usedInVisibility(r *http.Request) func(org.DPPRecord) bool {
	user, _, err := s.currentUser(r)
	if err != nil || user == nil {
		return func(org.DPPRecord) bool { return false }
	}
	if user.IsPlatformAdmin {
		return func(org.DPPRecord) bool { return true }
	}
	if !s.emailVerificationService().AllowsAppAccess(*user) {
		return func(org.DPPRecord) bool { return false }
	}
	slug := strings.TrimSpace(user.OrgSlug)
	return func(rec org.DPPRecord) bool { return slug != "" && slug == rec.Org }
}

// orgDPPChainView degrades to an empty chain when the store errors: the page is
// still the Passport, only the optional sections drop out.
func (s *Server) orgDPPChainView(r *http.Request, rec org.DPPRecord) (inputs, usedIn []*org.PassportNode, showUsedIn bool) {
	if len(rec.Inputs) > 0 {
		if tree, err := org.TracePassports(r.Context(), s.orgDPPs, rec, org.TraceUp, org.TraceLimits{}, nil); err == nil {
			inputs = tree.Children
		}
	}
	usedInVisible := s.usedInVisibility(r)
	if usedInVisible(rec) {
		if tree, err := org.TracePassports(r.Context(), s.orgDPPs, rec, org.TraceDown, org.TraceLimits{Depth: 1}, usedInVisible); err == nil {
			usedIn, showUsedIn = tree.Children, true
		}
	}
	return inputs, usedIn, showUsedIn
}

type orgDPPChainResponse struct {
	Direction org.TraceDirection `json:"direction"`
	Root      org.PassportNode   `json:"root"`
}

// serveOrgDPPChain is GET {digital link}/chain?direction=up|down&depth=n.
func (s *Server) serveOrgDPPChain(w http.ResponseWriter, r *http.Request, rec org.DPPRecord) {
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
	root, err := org.TracePassports(r.Context(), s.orgDPPs, rec, dir, org.TraceLimits{Depth: depth}, usedInVisible)
	if err != nil {
		http.Error(w, "failed to trace passport chain", http.StatusInternalServerError)
		return
	}
	base := requestBaseURL(r)
	absolutizePassportLinks(&root, base)
	writeJSON(w, orgDPPChainResponse{Direction: dir, Root: root})
}

func absolutizePassportLinks(n *org.PassportNode, base string) {
	n.Passport.DigitalLink = untp.AbsoluteURL(base, n.Passport.DigitalLink)
	for _, c := range n.Children {
		absolutizePassportLinks(c, base)
	}
}
