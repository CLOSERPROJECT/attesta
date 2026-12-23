package untptest_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp/untptest"
)

const link = "/01/09506000134352/10/LOT-1/21/S-1"

// broken returns the JSON of v after change.
func broken(t *testing.T, v any, change func(doc map[string]any)) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	change(doc)
	if raw, err = json.Marshal(doc); err != nil {
		t.Fatal(err)
	}
	return raw
}

func at(doc map[string]any, keys ...string) map[string]any {
	for _, key := range keys {
		switch next := doc[key].(type) {
		case []any:
			doc = next[0].(map[string]any)
		case map[string]any:
			doc = next
		}
	}
	return doc
}

func TestABrokenCredentialFails(t *testing.T) {
	credential := untp.BuildDPPCredential(untp.DPPInput{
		BaseURL: "https://dl.example.com", Link: link, Issuer: "https://dl.example.com",
		Product:          untp.ProductIdentity{Name: "Widget", BatchNumber: "LOT-1", ItemNumber: "S-1", ValidFrom: time.Unix(0, 0)},
		RelatedDocuments: []untp.Link{{LinkURL: "https://dl.example.com" + link, LinkName: "Input"}},
	})
	if err := untptest.CheckCredential(broken(t, credential, func(map[string]any) {})); err != nil {
		t.Fatalf("whole: %v", err)
	}
	for name, change := range map[string]func(map[string]any){
		"another type":                  func(d map[string]any) { d["type"] = []any{"VerifiableCredential"} },
		"an older context":              func(d map[string]any) { d["@context"].([]any)[1] = "https://vocabulary.uncefact.org/untp/" },
		"an id that is no address":      func(d map[string]any) { d["id"] = link },
		"no issuer":                     func(d map[string]any) { delete(d, "issuer") },
		"an issuer of another type":     func(d map[string]any) { at(d, "issuer")["type"] = []any{"CredentialIssuer"} },
		"a date without a time":         func(d map[string]any) { d["validFrom"] = "2026-11-04" },
		"no date":                       func(d map[string]any) { d["validFrom"] = "" },
		"no product name":               func(d map[string]any) { delete(at(d, "credentialSubject"), "name") },
		"no category":                   func(d map[string]any) { at(d, "credentialSubject")["productCategory"] = []any{} },
		"a category without a scheme":   func(d map[string]any) { delete(at(d, "credentialSubject", "productCategory"), "idScheme") },
		"no facility":                   func(d map[string]any) { delete(at(d, "credentialSubject"), "producedAtFacility") },
		"a facility that is no address": func(d map[string]any) { at(d, "credentialSubject", "producedAtFacility")["id"] = "refinery" },
		"a facility with a space": func(d map[string]any) {
			at(d, "credentialSubject", "producedAtFacility")["id"] = "https://example.org/plant 1"
		},
		"a facility without a host":       func(d map[string]any) { at(d, "credentialSubject", "producedAtFacility")["id"] = "https:///plant" },
		"no country":                      func(d map[string]any) { delete(at(d, "credentialSubject"), "countryOfProduction") },
		"an unknown granularity":          func(d map[string]any) { at(d, "credentialSubject")["idGranularity"] = "lot" },
		"a link without a name":           func(d map[string]any) { delete(at(d, "credentialSubject", "relatedDocument"), "linkName") },
		"a link with an unknown key":      func(d map[string]any) { at(d, "credentialSubject", "relatedDocument")["sha256"] = "ab" },
		"characteristics that are a list": func(d map[string]any) { at(d, "credentialSubject")["characteristics"] = []any{} },
	} {
		if untptest.CheckCredential(broken(t, credential, change)) == nil {
			t.Errorf("%s: passes", name)
		}
	}
	if untptest.CheckCredential([]byte("{")) == nil {
		t.Error("half a JSON text passes")
	}
}

func TestABrokenLinksetFails(t *testing.T) {
	linkset := untp.BuildLinkset("https://dl.example.com", link, false)
	if err := untptest.CheckLinkset(broken(t, linkset, func(map[string]any) {})); err != nil {
		t.Fatalf("whole: %v", err)
	}
	for name, change := range map[string]func(map[string]any){
		"no anchor":                  func(d map[string]any) { delete(at(d, "linkset"), "anchor") },
		"an anchor without a host":   func(d map[string]any) { at(d, "linkset")["anchor"] = link },
		"an address without a host":  func(d map[string]any) { at(d, "linkset", "dpp")["href"] = link },
		"a link without a title":     func(d map[string]any) { delete(at(d, "linkset", "dpp"), "title") },
		"a link with an unknown key": func(d map[string]any) { at(d, "linkset", "dpp")["digest"] = "ab" },
		"a relation in capitals":     func(d map[string]any) { at(d, "linkset")["DPP"] = at(d, "linkset")["dpp"] },
	} {
		if untptest.CheckLinkset(broken(t, linkset, change)) == nil {
			t.Errorf("%s: passes", name)
		}
	}
}
