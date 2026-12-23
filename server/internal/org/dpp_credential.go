package org

import (
	"slices"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

func DPPProductIdentity(rec DPPRecord) untp.ProductIdentity {
	name := strings.TrimSpace(rec.ProductName)
	if name == "" {
		name = "Digital Product Passport"
	}
	var validFrom time.Time
	if issued := strings.TrimSpace(rec.IssuedAt); issued != "" {
		if parsed, err := time.Parse(time.RFC3339, issued); err == nil {
			validFrom = parsed
		}
	}
	return untp.ProductIdentity{
		Name:        name,
		Description: strings.TrimSpace(rec.Description),
		OwnerName:   strings.TrimSpace(rec.Org),
		BatchNumber: strings.TrimSpace(rec.Lot),
		ItemNumber:  strings.TrimSpace(rec.Serial),
		GTIN:        strings.TrimSpace(rec.GTIN),
		ValidFrom:   validFrom,
	}
}

func BuildDPPCredential(baseURL string, rec DPPRecord) untp.Credential {
	link := strings.TrimSpace(rec.DigitalLink)
	if link == "" {
		link = untp.URL(rec.GTIN, rec.Lot, rec.Serial)
	}
	characteristics := map[string]interface{}{
		"org":       strings.TrimSpace(rec.Org),
		"subjectId": strings.TrimSpace(rec.SubjectID),
	}
	// Never the snapshot: it holds file ids and whatever the Config meant for downstream only.
	if len(rec.Facts) > 0 {
		characteristics["facts"] = slices.Clone(rec.Facts)
	}
	if v := strings.TrimSpace(rec.ConfigVersion); v != "" {
		characteristics["configVersion"] = v
	}
	return untp.BuildDPPCredential(untp.DPPInput{
		BaseURL:          baseURL,
		Link:             link,
		Product:          DPPProductIdentity(rec),
		Characteristics:  characteristics,
		RelatedDocuments: append(dppInputRelatedDocuments(baseURL, rec.Inputs), publicFileLinks(baseURL, link, rec.Files)...),
	})
}

// publicFileLinks says nothing of the other files: a link must open.
func publicFileLinks(baseURL, digitalLink string, files []PassportFile) []untp.Link {
	var links []untp.Link
	for _, file := range files {
		if file.Public {
			links = append(links, untp.Link{
				LinkURL:   untp.AbsoluteURL(baseURL, file.Address(digitalLink)),
				LinkName:  file.Label,
				MediaType: file.Type,
			})
		}
	}
	return links
}

// A Passport has no events endpoint, so no DTE link is emitted.
func dppInputRelatedDocuments(baseURL string, inputs []PassportInput) []untp.Link {
	if len(inputs) == 0 {
		return nil
	}
	links := make([]untp.Link, 0, len(inputs))
	for _, in := range inputs {
		name := strings.TrimSpace(in.ProductName)
		if name == "" {
			name = "Input passport " + strings.TrimSpace(in.Lot)
		}
		links = append(links, untp.Link{
			LinkURL:   untp.AbsoluteURL(baseURL, strings.TrimSpace(in.DigitalLink)),
			LinkName:  name,
			MediaType: "application/json",
			LinkType:  untp.LinkTypeDPP,
		})
	}
	return links
}
