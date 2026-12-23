package public

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"
	"golang.org/x/text/message"
	"golang.org/x/text/number"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

// Passport answers at its GS1 Digital Link, and with what it is made of at /chain below it.
func (s Pages) Passport(w http.ResponseWriter, r *http.Request) {
	switch rec, below, ok := s.passportAt(w, r); {
	case !ok:
	case below == "":
		s.servePassport(w, r, rec)
	case below == "chain":
		s.servePassportChain(w, r, rec)
	default:
		http.NotFound(w, r)
	}
}

// PassportFile answers at /file/{sha256} below the Digital Link. A file that is not public, or not
// of this Passport, is answered like one that does not exist.
func (s Pages) PassportFile(w http.ResponseWriter, r *http.Request) {
	rec, below, ok := s.passportAt(w, r)
	if !ok {
		return
	}
	err := s.files.Serve(w, r, rec, strings.TrimPrefix(below, "file/"))
	if errors.Is(err, org.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to open file", err, "failed to open a file of passport %s", rec.DigitalLink)
	}
}

// passportAt answers the request itself when it returns false. below is what follows the Digital
// Link, as written.
func (s Pages) passportAt(w http.ResponseWriter, r *http.Request) (rec org.DPPRecord, below string, ok bool) {
	gtin, lot, serial, below, err := untp.ParseAddress(r.URL.EscapedPath())
	if err != nil {
		http.NotFound(w, r)
		return org.DPPRecord{}, "", false
	}
	rec, err = s.passports.GetByIdentity(r.Context(), gtin, lot, serial)
	if errors.Is(err, org.ErrNotFound) {
		http.NotFound(w, r)
		return org.DPPRecord{}, "", false
	}
	if err != nil {
		page.Fail(w, r, http.StatusInternalServerError, "failed to load passport", err, "failed to load Passport")
		return org.DPPRecord{}, "", false
	}
	return rec, below, true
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

// fileLine is a file of the Passport. Without an Address nobody can open it here.
type fileLine struct{ Label, Type, Size, SHA256, Address string }

func fileLines(r *http.Request, link string, files []org.PassportFile) []fileLine {
	var lines []fileLine
	for _, file := range files {
		line := fileLine{Label: file.Label, Type: file.Type, Size: fileSize(r, file.Size), SHA256: file.SHA256}
		if file.Public {
			line.Address = file.Address(link)
		}
		lines = append(lines, line)
	}
	return lines
}

// fileSize rounds as /app does.
func fileSize(r *http.Request, bytes int64) string {
	const kb, mb = 1 << 10, 1 << 20
	printer := message.NewPrinter(language.Make(page.Language(r)))
	if bytes >= mb {
		return printer.Sprintf("%v MB", number.Decimal(float64(bytes)/mb, number.MaxFractionDigits(1)))
	}
	return printer.Sprintf("%v KB", number.Decimal(max(1, float64(bytes)/kb), number.MaxFractionDigits(0)))
}

// originBlock is what the Config states about the product and no Task records.
func (s Pages) originBlock(r *http.Request, stated *org.DPPUNTPConfig) []factBlock {
	if stated == nil {
		return nil
	}
	block := factBlock{Heading: s.site.Text(r, "dpp_chrome_origin_heading")}
	if category := stated.Category; category != nil {
		block.Facts = append(block.Facts, factLine{
			Label: s.site.Text(r, "dpp_chrome_category_label"),
			Value: fmt.Sprintf("%s (%s, %s)", category.Name, category.Scheme.Name, category.Code),
		})
	}
	if stated.Facility != nil {
		block.Facts = append(block.Facts, factLine{Label: s.site.Text(r, "dpp_chrome_facility_label"), Value: stated.Facility.Name})
	}
	if stated.Country != "" {
		block.Facts = append(block.Facts, factLine{Label: s.site.Text(r, "dpp_chrome_country_label"), Value: countryName(r, stated.Country)})
	}
	if len(block.Facts) == 0 {
		return nil
	}
	return []factBlock{block}
}

// countryName keeps the code: it is what the Passport holds.
func countryName(r *http.Request, code string) string {
	region, err := language.ParseRegion(code)
	if err != nil {
		return code
	}
	return fmt.Sprintf("%s (%s)", display.Regions(language.Make(page.Language(r))).Name(region), code)
}

type passportView struct {
	page.Base
	Proof       proof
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
	Files       []fileLine
	// SignedInputs are the inputs as the signed text names them, for a signed Passport only.
	SignedInputs []org.PassportInput
	// Chain is looked up on each visit. No signature of this Passport covers it.
	Chain passportChain
}

// Signed is false when the signature could not be checked.
func (v passportView) Signed() bool { return v.Proof != proofNone && v.Proof != proofFailed }

func (s Pages) servePassport(w http.ResponseWriter, r *http.Request, rec org.DPPRecord) {
	// Not rec.DigitalLink: the record was found by these three.
	link := untp.URL(rec.GTIN, rec.Lot, rec.Serial)
	if linkType := strings.TrimSpace(r.URL.Query().Get("linkType")); linkType != "" {
		scope, ok := untp.LinksetScope(linkType)
		if !ok {
			http.NotFound(w, r)
			return
		}
		s.serveLinkset(w, r, link, scope, rec.Signed != "")
		return
	}
	// Before the others: a digest is over what this address answers, whatever Accept says.
	if prefersSigned(r, rec) {
		serveSigned(w, r, rec)
		return
	}
	if untp.PrefersLinkset(r) {
		s.serveLinkset(w, r, link, "all", rec.Signed != "")
		return
	}
	if prefersJSON(r) {
		s.serveCredential(w, r, rec)
		return
	}
	s.servePassportPage(w, r, rec, link)
}

func (s Pages) servePassportPage(w http.ResponseWriter, r *http.Request, rec org.DPPRecord, link string) {
	said, proof, err := s.said(rec)
	view := passportView{
		Base:        s.site.Base(r, "org_dpp_body"),
		Proof:       proof,
		DigitalLink: link,
		GTIN:        rec.GTIN,
		Lot:         rec.Lot,
		Serial:      rec.Serial,
	}
	status := http.StatusOK
	if err != nil {
		page.LogError(r, err, "failed to check the signature of passport %s", link)
		status = http.StatusInternalServerError
	} else {
		view.ProductName = strings.TrimSpace(said.ProductName)
		if view.ProductName == "" {
			view.ProductName = s.site.Text(r, "dpp_chrome_subtitle")
		}
		view.Description = strings.TrimSpace(said.Description)
		view.Org = said.Org
		view.Facts = append(s.factBlocks(r, said.Facts), s.originBlock(r, said.UNTP)...)
		view.Files = fileLines(r, link, said.Files)
		view.IssuedAt, view.IssuedAtISO = issueDate(said.IssuedAt)
		if view.Signed() {
			view.SignedInputs = said.Inputs
		}
		view.Chain = s.chain(r, rec)
	}
	w.Header().Add("Vary", "Cookie")
	if err := s.site.RenderStatus(w, r, status, "org_dpp.html", view); err != nil {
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

func (s Pages) serveLinkset(w http.ResponseWriter, r *http.Request, link, scope string, signed bool) {
	linkset := untp.BuildLinkset(s.site.Origin(r), link, signed)
	if scope != "all" {
		filtered, ok := untp.FilterLinkset(linkset, scope)
		if !ok {
			http.NotFound(w, r)
			return
		}
		linkset = filtered
	}
	w.Header().Set("Content-Type", "application/linkset+json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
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
