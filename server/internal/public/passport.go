package public

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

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

// factBlock is a run of facts under one heading, or under none.
type factBlock struct {
	Heading string
	Facts   []factLine
}

type factLine struct{ Label, Value string }

func (s Pages) factBlocks(r *http.Request, facts []org.PassportFact) []factBlock {
	var blocks []factBlock
	for _, fact := range facts {
		if len(blocks) == 0 || blocks[len(blocks)-1].Heading != fact.Group {
			blocks = append(blocks, factBlock{Heading: fact.Group})
		}
		var value string
		switch v := fact.Value.(type) {
		case bool:
			value = s.site.Text(r, "dpp_chrome_no")
			if v {
				value = s.site.Text(r, "dpp_chrome_yes")
			}
		case float64:
			// %v would print a large weight as 1.25e+07.
			value = strconv.FormatFloat(v, 'f', -1, 64)
		default:
			value = fmt.Sprint(v)
		}
		last := &blocks[len(blocks)-1]
		last.Facts = append(last.Facts, factLine{Label: fact.Label, Value: value})
	}
	return blocks
}

type passportView struct {
	page.Base
	DigitalLink string
	GTIN        string
	Lot         string
	Serial      string
	IssuedAt    string
	IssuedAtISO string
	ProductName string
	Description string
	Org         string
	Facts       []factBlock
	Chain       passportChain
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
	view := passportView{
		Base:        s.site.Base(r, "org_dpp_body"),
		DigitalLink: link,
		GTIN:        rec.GTIN,
		Lot:         rec.Lot,
		Serial:      rec.Serial,
		ProductName: productName,
		Description: strings.TrimSpace(rec.Description),
		Org:         rec.Org,
		Facts:       s.factBlocks(r, rec.Facts),
	}
	view.IssuedAt, view.IssuedAtISO = issueDate(rec.IssuedAt)
	view.Chain = s.chain(r, rec)
	w.Header().Add("Vary", "Cookie")
	if err := s.site.Render(w, r, "org_dpp.html", view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// issueDate is the text shown before JavaScript, and the value it localizes;
// both are empty when the stored date cannot be read.
func issueDate(stored string) (human, iso string) {
	issued, err := time.Parse(time.RFC3339, stored)
	if err != nil {
		return "", ""
	}
	return page.Timestamp(issued), untp.FormatRFC3339UTC(issued)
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
