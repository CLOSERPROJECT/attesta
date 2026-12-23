package public

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

// Passport answers at its GS1 Digital Link, and with what it is made of at /chain below it.
func (s Pages) Passport(w http.ResponseWriter, r *http.Request) {
	gtin, lot, serial, below, err := untp.ParseAddress(r.URL.EscapedPath())
	if err != nil {
		http.NotFound(w, r)
		return
	}
	var serve func(http.ResponseWriter, *http.Request, org.DPPRecord)
	switch below {
	case "":
		serve = s.servePassport
	case "chain":
		serve = s.servePassportChain
	default:
		http.NotFound(w, r)
		return
	}
	rec, err := s.passports.GetByIdentity(r.Context(), gtin, lot, serial)
	if errors.Is(err, org.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load passport", err, "failed to load Passport")
		return
	}
	serve(w, r, rec)
}

type passportView struct {
	page.Base
	DigitalLink  string
	GTIN         string
	Lot          string
	Serial       string
	IssuedAt     string
	ProductName  string
	Description  string
	Org          string
	SnapshotJSON string
	// Inputs is the public upstream DAG below this Passport; UsedIn is set only
	// for viewers allowed to see consumers (ShowUsedIn).
	Inputs     []*org.PassportNode
	UsedIn     []*org.PassportNode
	ShowUsedIn bool
}

func (s Pages) servePassport(w http.ResponseWriter, r *http.Request, rec org.DPPRecord) {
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
		serveLinkset(w, r, link, scope)
		return
	}
	if untp.PrefersLinkset(r) {
		serveLinkset(w, r, link, "all")
		return
	}
	if prefersJSON(r) {
		writeJSON(w, org.BuildDPPCredential(page.RequestOrigin(r), rec))
		return
	}

	productName := strings.TrimSpace(rec.ProductName)
	if productName == "" {
		productName = s.site.Text(r, "dpp_chrome_subtitle")
	}
	snapshotJSON := "{}"
	if rec.Snapshot != nil {
		if raw, err := json.MarshalIndent(org.PrintFiles(rec.Snapshot), "", "  "); err == nil {
			snapshotJSON = string(raw)
		}
	}
	view := passportView{
		Base:         s.site.Base(r, "org_dpp_body"),
		DigitalLink:  link,
		GTIN:         rec.GTIN,
		Lot:          rec.Lot,
		Serial:       rec.Serial,
		IssuedAt:     rec.IssuedAt,
		ProductName:  productName,
		Description:  strings.TrimSpace(rec.Description),
		Org:          rec.Org,
		SnapshotJSON: snapshotJSON,
	}
	view.Inputs, view.UsedIn, view.ShowUsedIn = s.chain(r, rec)
	w.Header().Add("Vary", "Cookie")
	if err := s.site.Render(w, r, "org_dpp.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func serveLinkset(w http.ResponseWriter, r *http.Request, link, scope string) {
	linkset := untp.BuildLinkset(page.RequestOrigin(r), link)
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

func prefersJSON(r *http.Request) bool {
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("format")), "json") {
		return true
	}
	accept := strings.ToLower(strings.TrimSpace(r.Header.Get("Accept")))
	return strings.Contains(accept, "application/json")
}

func writeJSON(w http.ResponseWriter, value interface{}) {
	w.Header().Set("Content-Type", "application/json")
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(value)
}
