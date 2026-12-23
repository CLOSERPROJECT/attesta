package org

import (
	"fmt"
	"strings"

	"golang.org/x/text/language"

	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

// DPPUNTPConfig is what UNTP asks of a product and no Task records. The credential calls a part
// that is missing "Not stated".
type DPPUNTPConfig struct {
	Category *DPPCategoryConfig `json:"category,omitempty" yaml:"category" bson:"category,omitempty"`
	// Facility is the place of production.
	Facility *DPPNamedURIConfig `json:"facility,omitempty" yaml:"facility" bson:"facility,omitempty"`
	// Country of production, ISO 3166 alpha-2.
	Country string `json:"country,omitempty" yaml:"country" bson:"country,omitempty"`
}

// DPPCategoryConfig is a class of a public classification, such as UN CPC.
type DPPCategoryConfig struct {
	Code   string            `json:"code" yaml:"code" bson:"code"`
	Name   string            `json:"name" yaml:"name" bson:"name"`
	Scheme DPPNamedURIConfig `json:"scheme" yaml:"scheme" bson:"scheme"`
}

type DPPNamedURIConfig struct {
	ID   string `json:"id" yaml:"id" bson:"id"`
	Name string `json:"name" yaml:"name" bson:"name"`
}

func (c *DPPUNTPConfig) validate() error {
	if c == nil {
		return nil
	}
	if c.Category != nil {
		if strings.TrimSpace(c.Category.Code) == "" || strings.TrimSpace(c.Category.Name) == "" {
			return fmt.Errorf("org: passport.untp.category needs a code and a name")
		}
		if holdsEmail(c.Category.Code) || holdsEmail(c.Category.Name) {
			return fmt.Errorf("org: passport.untp.category holds an e-mail address")
		}
		if err := c.Category.Scheme.validate("category.scheme"); err != nil {
			return err
		}
	}
	if c.Facility != nil {
		if err := c.Facility.validate("facility"); err != nil {
			return err
		}
	}
	if c.Country != "" && !isCountryCode(c.Country) {
		return fmt.Errorf("org: passport.untp.country: %q is not a country code of two capitals, such as IT", c.Country)
	}
	return nil
}

func (c DPPNamedURIConfig) validate(at string) error {
	if strings.TrimSpace(c.Name) == "" {
		return fmt.Errorf("org: passport.untp.%s needs a name", at)
	}
	if holdsEmail(c.Name) || holdsEmail(c.ID) {
		return fmt.Errorf("org: passport.untp.%s holds an e-mail address", at)
	}
	if !untp.IsURI(c.ID) {
		return fmt.Errorf("org: passport.untp.%s.id: %q is not a full web address or other URI", at, c.ID)
	}
	return nil
}

func isCountryCode(code string) bool {
	region, err := language.ParseRegion(code)
	// Canonicalize turns UK into GB, and String writes capitals.
	return err == nil && region.IsCountry() && !region.IsPrivateUse() && region.Canonicalize().String() == code
}

// addTo leaves out what is not stated.
func (c *DPPUNTPConfig) addTo(in *untp.DPPInput) {
	if c == nil {
		return
	}
	if c.Category != nil {
		scheme := untp.NewIdentifierScheme(c.Category.Scheme.ID, c.Category.Scheme.Name)
		category := untp.NewClassification(c.Category.Code, c.Category.Name, scheme)
		in.Category = &category
	}
	if c.Facility != nil {
		facility := untp.NewFacility(c.Facility.ID, c.Facility.Name)
		in.Facility = &facility
	}
	if c.Country != "" {
		in.Country = &untp.Country{CountryCode: c.Country}
	}
}

// readUNTP is the reverse of addTo.
func readUNTP(stated untp.Stated) *DPPUNTPConfig {
	var c DPPUNTPConfig
	if category := stated.Category; category != nil {
		c.Category = &DPPCategoryConfig{
			Code: category.Code, Name: category.Name,
			Scheme: DPPNamedURIConfig{ID: category.IDScheme.ID, Name: category.IDScheme.Name},
		}
	}
	if stated.Facility != nil {
		c.Facility = &DPPNamedURIConfig{ID: stated.Facility.ID, Name: stated.Facility.Name}
	}
	if stated.Country != nil {
		c.Country = stated.Country.CountryCode
	}
	if c == (DPPUNTPConfig{}) {
		return nil
	}
	return &c
}
