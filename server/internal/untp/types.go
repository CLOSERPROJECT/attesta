package untp

const (
	VCCredentialsContext = "https://www.w3.org/ns/credentials/v2"
	VocabularyContext    = "https://vocabulary.uncefact.org/untp/0.8.0/context/"
	LinkTypeDPP          = "https://test.uncefact.org/vocabulary/link-type/dpp"
	GS1DigitalLinkScheme = "https://id.gs1.org"
	SignedMediaType      = "application/vc+jwt"
)

// Credential is the W3C VC 2.0 envelope of a DPP credential.
type Credential struct {
	Context           []string    `json:"@context"`
	Type              []string    `json:"type"`
	ID                string      `json:"id"`
	Issuer            Party       `json:"issuer"`
	ValidFrom         string      `json:"validFrom"`
	Name              string      `json:"name"`
	CredentialSubject interface{} `json:"credentialSubject"`
}

type Party struct {
	Type []string `json:"type"`
	ID   string   `json:"id"`
	Name string   `json:"name"`
}

// Product is the credential subject of a Digital Product Passport.
type Product struct {
	Type                []string               `json:"type"`
	ID                  string                 `json:"id"`
	Name                string                 `json:"name"`
	Description         string                 `json:"description,omitempty"`
	IDScheme            IdentifierScheme       `json:"idScheme"`
	IDGranularity       string                 `json:"idGranularity"`
	BatchNumber         string                 `json:"batchNumber,omitempty"`
	ItemNumber          string                 `json:"itemNumber,omitempty"`
	ProductCategory     []Classification       `json:"productCategory"`
	ProducedAtFacility  Facility               `json:"producedAtFacility"`
	CountryOfProduction Country                `json:"countryOfProduction"`
	RelatedDocument     []Link                 `json:"relatedDocument,omitempty"`
	Characteristics     map[string]interface{} `json:"characteristics,omitempty"`
}

type IdentifierScheme struct {
	Type []string `json:"type"`
	ID   string   `json:"id"`
	Name string   `json:"name"`
}

type Classification struct {
	Type     []string         `json:"type"`
	Code     string           `json:"code"`
	Name     string           `json:"name"`
	IDScheme IdentifierScheme `json:"idScheme"`
}

type Facility struct {
	Type []string `json:"type"`
	ID   string   `json:"id"`
	Name string   `json:"name"`
}

type Country struct {
	// CountryCode is ISO 3166 alpha-2.
	CountryCode string `json:"countryCode"`
	CountryName string `json:"countryName,omitempty"`
}

// Link is a UNTP core vocabulary Link (relatedDocument entries).
type Link struct {
	LinkURL  string `json:"linkURL"`
	LinkName string `json:"linkName"`
	// DigestMultibase is over the exact bytes behind LinkURL.
	DigestMultibase string `json:"digestMultibase,omitempty"`
	MediaType       string `json:"mediaType,omitempty"`
	LinkType        string `json:"linkType,omitempty"`
}

// Linkset is an RFC 9264 linkset as returned by the identity resolver.
type Linkset struct {
	Linkset []LinksetContext `json:"linkset"`
}

type LinksetContext struct {
	Anchor string          `json:"anchor"`
	DPP    []LinksetTarget `json:"dpp,omitempty"`
	PIP    []LinksetTarget `json:"pip,omitempty"`
}

type LinksetTarget struct {
	Href     string   `json:"href"`
	Type     string   `json:"type"`
	Title    string   `json:"title"`
	Hreflang []string `json:"hreflang,omitempty"`
}
