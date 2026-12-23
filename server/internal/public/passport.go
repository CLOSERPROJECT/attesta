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
	Files       []fileLine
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
		s.serveLinkset(w, r, link, scope, rec.Signed != "")
		return
	}
	// Before the others: a digest is over what this address answers, whatever Accept says.
	if prefersSigned(r) {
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
		Files:       fileLines(r, link, rec.Files),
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
