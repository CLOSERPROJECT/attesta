package org

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

// BuildDPPCredential depends on nothing but its arguments: a signature is over its JSON. origin is
// where the Passport can be opened. issuer is the address or the DID of Attesta.
func BuildDPPCredential(origin, issuer string, rec DPPRecord) untp.Credential {
	link := strings.TrimSpace(rec.DigitalLink)
	if link == "" {
		link = untp.URL(rec.GTIN, rec.Lot, rec.Serial)
	}
	issuedAt, _ := time.Parse(time.RFC3339, strings.TrimSpace(rec.IssuedAt))
	in := untp.DPPInput{
		BaseURL: origin,
		Link:    link,
		Issuer:  issuer,
		Product: untp.ProductIdentity{
			Name:        rec.ProductName,
			Description: rec.Description,
			BatchNumber: rec.Lot,
			ItemNumber:  rec.Serial,
			GTIN:        rec.GTIN,
			ValidFrom:   issuedAt,
		},
		Characteristics:  passportCharacteristics(rec),
		RelatedDocuments: append(inputPassportLinks(origin, rec.Inputs), publicFileLinks(origin, link, rec.Files)...),
	}
	rec.UNTP.addTo(&in)
	return untp.BuildDPPCredential(in)
}

// ReadDPPCredential is the reverse of BuildDPPCredential. What the credential does not hold is
// empty: the snapshot, the title, file ids, and of an input all but its name, address and digest.
func ReadDPPCredential(payload []byte) (DPPRecord, error) {
	var credential struct {
		ID                string `json:"id"`
		ValidFrom         string `json:"validFrom"`
		CredentialSubject struct {
			untp.Product
			Characteristics struct {
				Organization  string         `json:"organization"`
				Stage         string         `json:"stage"`
				Kind          string         `json:"kind"`
				SubjectID     string         `json:"subjectId"`
				ConfigVersion string         `json:"configVersion"`
				Facts         []PassportFact `json:"facts"`
				Files         []PassportFile `json:"files"`
			} `json:"characteristics"`
		} `json:"credentialSubject"`
	}
	if err := json.Unmarshal(payload, &credential); err != nil {
		return DPPRecord{}, fmt.Errorf("org: read credential: %w", err)
	}
	gtin, lot, serial, err := passportAt(credential.ID)
	if err != nil {
		return DPPRecord{}, fmt.Errorf("org: read credential: %w", err)
	}
	subject := credential.CredentialSubject
	stated, says := subject.Stated(), subject.Characteristics
	rec := DPPRecord{
		Org: says.Organization, Stream: says.Stage, Kind: says.Kind, SubjectID: says.SubjectID,
		GTIN: gtin, Lot: lot, Serial: serial, DigitalLink: untp.URL(gtin, lot, serial),
		ProductName: stated.Name, Description: subject.Description,
		Facts: says.Facts, Files: says.Files, UNTP: readUNTP(stated),
		ConfigVersion: says.ConfigVersion, IssuedAt: credential.ValidFrom,
	}
	for _, link := range subject.RelatedDocument {
		if link.LinkType != untp.LinkTypeDPP {
			continue
		}
		gtin, lot, serial, err := passportAt(link.LinkURL)
		if err != nil {
			return DPPRecord{}, fmt.Errorf("org: read credential: input: %w", err)
		}
		rec.Inputs = append(rec.Inputs, PassportInput{
			GTIN: gtin, Lot: lot, Serial: serial, DigitalLink: untp.URL(gtin, lot, serial),
			ProductName: link.LinkName, SignedDigest: link.DigestMultibase,
		})
	}
	return rec, nil
}

// passportAt leaves out the origin, which may have changed since the address was written.
func passportAt(address string) (gtin, lot, serial string, err error) {
	parsed, err := url.Parse(address)
	if err != nil {
		return "", "", "", err
	}
	return untp.ParsePath(parsed.EscapedPath())
}

// passportCharacteristics never holds the snapshot: that has file ids, and whatever the Config
// meant for downstream only.
func passportCharacteristics(rec DPPRecord) map[string]any {
	out := map[string]any{}
	for key, value := range map[string]string{
		"organization":  rec.Org,
		"stage":         rec.Stream,
		"kind":          rec.Kind,
		"subjectId":     rec.SubjectID,
		"configVersion": rec.ConfigVersion,
	} {
		if value = strings.TrimSpace(value); value != "" {
			out[key] = value
		}
	}
	if len(rec.Facts) > 0 {
		out["facts"] = rec.Facts
	}
	if len(rec.Files) > 0 {
		out["files"] = rec.Files
	}
	return out
}

// publicFileLinks leaves out the other files: a link must open.
func publicFileLinks(origin, digitalLink string, files []PassportFile) []untp.Link {
	var links []untp.Link
	for _, file := range files {
		if file.Public {
			links = append(links, untp.Link{
				LinkURL:         untp.AbsoluteURL(origin, file.Address(digitalLink)),
				LinkName:        file.Label,
				MediaType:       file.Type,
				DigestMultibase: untp.SHA256Multibase(file.SHA256),
			})
		}
	}
	return links
}

func inputPassportLinks(origin string, inputs []PassportInput) []untp.Link {
	var links []untp.Link
	for _, in := range inputs {
		name := strings.TrimSpace(in.ProductName)
		if name == "" {
			name = "Input passport " + strings.TrimSpace(in.Lot)
		}
		link := untp.Link{
			LinkURL:  untp.AbsoluteURL(origin, strings.TrimSpace(in.DigitalLink)),
			LinkName: name,
			LinkType: untp.LinkTypeDPP,
		}
		// Without a signature there are no fixed bytes: a Digital Link answers with a page, a
		// credential or a linkset.
		if in.SignedDigest != "" {
			link.LinkURL = untp.SignedAddress(link.LinkURL)
			link.MediaType = untp.SignedMediaType
			link.DigestMultibase = in.SignedDigest
		}
		links = append(links, link)
	}
	return links
}
