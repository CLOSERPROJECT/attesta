package public

import (
	"log"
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
func (s Pages) usedInVisibility(r *http.Request) func(org.DPPRecord) bool {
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

// passportChain is what a Passport page says about the Passports around this one.
type passportChain struct {
	// Inputs is the public upstream DAG below this Passport; UsedIn is set only
	// for viewers allowed to see consumers (ShowUsedIn).
	Inputs     []*org.PassportNode
	UsedIn     []*org.PassportNode
	ShowUsedIn bool
	// Unavailable means that the store failed, not that there is nothing.
	InputsUnavailable bool
	UsedInUnavailable bool
}

// chain keeps the page up when the store fails: it is still the Passport.
func (s Pages) chain(r *http.Request, rec org.DPPRecord) (chain passportChain) {
	if len(rec.Inputs) > 0 {
		tree, err := org.TracePassports(r.Context(), s.passports, rec, org.TraceUp, org.TraceLimits{}, nil)
		if err != nil {
			log.Printf("inputs of passport %s: %v", rec.DigitalLink, err)
			chain.InputsUnavailable = true
		} else {
			chain.Inputs = tree.Children
		}
	}
	usedInVisible := s.usedInVisibility(r)
	if usedInVisible(rec) {
		chain.ShowUsedIn = true
		tree, err := org.TracePassports(r.Context(), s.passports, rec, org.TraceDown, org.TraceLimits{Depth: 1}, usedInVisible)
		if err != nil {
			log.Printf("consumers of passport %s: %v", rec.DigitalLink, err)
			chain.UsedInUnavailable = true
		} else {
			chain.UsedIn = tree.Children
		}
	}
	return chain
}

type chainResponse struct {
	Direction org.TraceDirection `json:"direction"`
	Root      org.PassportNode   `json:"root"`
}

// servePassportChain is GET {digital link}/chain?direction=up|down&depth=n.
func (s Pages) servePassportChain(w http.ResponseWriter, r *http.Request, rec org.DPPRecord) {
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
	// As on the page: nothing is shown around a Passport that cannot be relied on.
	if rec.Signed != "" {
		if _, _, err := s.checkSigned(rec); err != nil {
			failSignature(w, r, err, rec)
			return
		}
	}
	root, err := org.TracePassports(r.Context(), s.passports, rec, dir, org.TraceLimits{Depth: depth}, usedInVisible)
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to trace passport chain", err, "failed to trace the chain of passport %s", rec.DigitalLink)
		return
	}
	base := s.site.Origin(r)
	absolutizePassportLinks(&root, base)
	writeJSON(w, chainResponse{Direction: dir, Root: root})
}

func absolutizePassportLinks(n *org.PassportNode, base string) {
	n.Passport.DigitalLink = untp.AbsoluteURL(base, n.Passport.DigitalLink)
	for _, c := range n.Children {
		absolutizePassportLinks(c, base)
	}
}
