package org

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

func chainAPI(t *testing.T, h *chainHarness, org string) *API {
	t.Helper()
	return &API{
		DomainLoader: &DomainLoader{Domains: h.domains, Configs: h.committer.Configs},
		DPPs:         h.passports,
		Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
			return OperatorIdentity{UserID: "ada", Org: org, Roles: []string{"analyst"}}, true
		},
	}
}

func getCandidates(t *testing.T, api *API, query string) (int, inputCandidatePage) {
	t.Helper()
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/org/input-candidates?"+query, nil))
	var page inputCandidatePage
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
			t.Fatal(err)
		}
	}
	return rec.Code, page
}

func postResolve(t *testing.T, api *API, field, raw string) (int, inputResolveResult) {
	t.Helper()
	body, _ := json.Marshal(inputResolveRequest{Stream: "chain-analyse", Kind: "sample", Field: field, Raw: raw})
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/org/input-resolve", strings.NewReader(string(body))))
	var res inputResolveResult
	if rec.Body.Len() > 0 && rec.Code != http.StatusBadRequest {
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			t.Fatalf("%d %s", rec.Code, rec.Body.String())
		}
	}
	return rec.Code, res
}

func candidateLinks(items []PassportCandidate) []string {
	out := make([]string, len(items))
	for i, c := range items {
		out[i] = c.DigitalLink
	}
	return out
}

func TestInputCandidatesListDeclaredSourcesOnly(t *testing.T) {
	h := newChainHarness(t)
	for _, id := range []string{"B1", "B2", "B3"} {
		h.issueBatch(id)
	}
	// A Passport the Config declares no input for must never be offered.
	stray := DPPRecord{Org: "lab-c", Stream: "elsewhere", Kind: "batch", SubjectID: "X1", GTIN: chainUpstreamGTIN, Lot: "X1", Serial: "X1", IssuedAt: "2027-01-01T00:00:00Z"}
	stray.DigitalLink = untp.URL(stray.GTIN, stray.Lot, stray.Serial)
	if err := h.passports.Create(t.Context(), stray); err != nil {
		t.Fatal(err)
	}
	// Issue freezes inputs on the consumer; seed one directly so the count does not
	// depend on how a Task issues.
	consumer := DPPRecord{Org: "lab-b", Stream: "chain-analyse", Kind: "sample", SubjectID: "S1", GTIN: "09506000999029", Lot: "S1", Serial: "S1", IssuedAt: "2027-01-02T00:00:00Z",
		Inputs: []PassportInput{{Field: "sourceBatch", Org: "lab-a", Stream: "chain-collect", Kind: "batch", SubjectID: "B2", DigitalLink: chainLink("B2")}}}
	consumer.DigitalLink = untp.URL(consumer.GTIN, consumer.Lot, consumer.Serial)
	if err := h.passports.Create(t.Context(), consumer); err != nil {
		t.Fatal(err)
	}
	api := chainAPI(t, h, "lab-b")

	code, page := getCandidates(t, api, "stream=chain-analyse&kind=sample&field=sourceBatch")
	if code != http.StatusOK {
		t.Fatalf("status = %d", code)
	}
	if got := candidateLinks(page.Items); len(got) != 3 || strings.Contains(strings.Join(got, ","), "X1") {
		t.Fatalf("items = %v, want the three lab-a batches only", got)
	}
	for _, c := range page.Items {
		if c.Org != "lab-a" || c.Kind != "batch" || c.IssuedAt == "" {
			t.Fatalf("candidate = %#v", c)
		}
		if c.UsedIn != nil {
			t.Fatalf("lab-b must not see lab-a's consumer count: %#v", c)
		}
	}
	// The issuing org sees how many Passports already name its own.
	owner := chainAPI(t, h, "lab-a")
	used := map[string]int{}
	for _, subject := range []string{"B1", "B2"} {
		rec, err := h.passports.Get(t.Context(), Scope{Org: "lab-a", Stream: "chain-collect"}, subject)
		if err != nil {
			t.Fatal(err)
		}
		c, err := owner.candidateOf(t.Context(), "lab-a", rec)
		if err != nil || c.UsedIn == nil {
			t.Fatalf("own candidate = %#v err=%v", c, err)
		}
		used[subject] = *c.UsedIn
	}
	if used["B2"] != 1 || used["B1"] != 0 {
		t.Fatalf("usedIn = %v, want B2=1 B1=0", used)
	}

	_, page = getCandidates(t, api, "stream=chain-analyse&kind=sample&field=sourceBatch&q=B3")
	if got := candidateLinks(page.Items); len(got) != 1 || got[0] != chainLink("B3") {
		t.Fatalf("search items = %v", got)
	}
}

func TestInputCandidatesPaging(t *testing.T) {
	h := newChainHarness(t)
	var want []string
	for i := 1; i <= 5; i++ {
		id := fmt.Sprintf("B%d", i)
		h.issueBatch(id)
		want = append([]string{chainLink(id)}, want...)
	}
	api := chainAPI(t, h, "lab-b")
	var got []string
	cursor := ""
	for pages := 0; pages < 5; pages++ {
		_, page := getCandidates(t, api, "stream=chain-analyse&kind=sample&field=sourceBatch&limit=2&cursor="+cursor)
		if len(page.Items) > 2 {
			t.Fatalf("page of %d items, limit 2", len(page.Items))
		}
		got = append(got, candidateLinks(page.Items)...)
		if page.Next == "" {
			break
		}
		cursor = page.Next
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("paged = %v, want newest first %v", got, want)
	}
}

func TestInputCandidatesRejectUndeclaredInput(t *testing.T) {
	h := newChainHarness(t)
	api := chainAPI(t, h, "lab-b")
	for _, q := range []string{
		"stream=chain-analyse&kind=sample&field=nope",
		"stream=chain-analyse&kind=batch&field=sourceBatch",
		"stream=chain-analyse&kind=sample",
	} {
		if code, _ := getCandidates(t, api, q); code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", q, code)
		}
	}
	// Another org's Config is not reachable through this one's session.
	if code, _ := getCandidates(t, chainAPI(t, h, "lab-a"), "stream=chain-analyse&kind=sample&field=sourceBatch"); code != http.StatusNotFound {
		t.Errorf("foreign stream: status = %d, want 404", code)
	}
}

func TestInputResolve(t *testing.T) {
	h := newChainHarness(t)
	h.issueBatch("B1")
	crate := DPPRecord{Org: "lab-a", Stream: "chain-collect", Kind: "crate", SubjectID: "C1", GTIN: chainUpstreamGTIN, Lot: "C1", Serial: "C1", IssuedAt: "t"}
	crate.DigitalLink = untp.URL(crate.GTIN, crate.Lot, crate.Serial)
	if err := h.passports.Create(t.Context(), crate); err != nil {
		t.Fatal(err)
	}
	api := chainAPI(t, h, "lab-b")

	for _, raw := range []string{chainLink("B1"), "https://attesta.example" + chainLink("B1"), " " + chainLink("B1") + "/"} {
		code, res := postResolve(t, api, "sourceBatch", raw)
		if code != http.StatusOK || res.Candidate == nil || res.Candidate.DigitalLink != chainLink("B1") {
			t.Fatalf("%q: %d %#v", raw, code, res)
		}
	}
	for _, tc := range []struct{ name, field, raw, code string }{
		{"garbage", "sourceBatch", "hello", inputErrNotAPassport},
		{"not issued", "sourceBatch", chainLink("B9"), inputErrNotFound},
		{"wrong kind", "sourceBatch", crate.DigitalLink, inputErrWrongSource},
	} {
		code, res := postResolve(t, api, tc.field, tc.raw)
		if code != http.StatusUnprocessableEntity || res.Error == nil || res.Error.Code != tc.code || res.Candidate != nil {
			t.Errorf("%s: %d %#v", tc.name, code, res)
		}
	}
	// The crate is a declared source of `references` (any kind), so it resolves there.
	if code, res := postResolve(t, api, "references", crate.DigitalLink); code != http.StatusOK || res.Candidate == nil {
		t.Errorf("references: %d %#v", code, res)
	}
	if code, _ := postResolve(t, api, "nope", chainLink("B1")); code != http.StatusBadRequest {
		t.Errorf("undeclared: status = %d, want 400", code)
	}
}

func TestInputResolveReadsThePrintedAddressOfALotThatHoldsASlash(t *testing.T) {
	h := newChainHarness(t)
	crate := DPPRecord{Org: "lab-a", Stream: "chain-collect", Kind: "crate", SubjectID: "C/1", GTIN: chainUpstreamGTIN, Lot: "C/1", Serial: "50%", IssuedAt: "t"}
	crate.DigitalLink = untp.URL(crate.GTIN, crate.Lot, crate.Serial)
	if err := h.passports.Create(t.Context(), crate); err != nil {
		t.Fatal(err)
	}
	code, res := postResolve(t, chainAPI(t, h, "lab-b"), "references", "https://attesta.example"+crate.DigitalLink)
	if code != http.StatusOK || res.Candidate == nil || res.Candidate.DigitalLink != crate.DigitalLink {
		t.Fatalf("%d %#v", code, res)
	}
}

func TestTaskFormProjectsPassportPickers(t *testing.T) {
	h := newChainHarness(t)
	cfg, err := h.committer.Configs.Get(t.Context(), chainDownstream, "1")
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := BuildTaskFormBundle(cfg, EmptyDomain(), ActionableTaskRef{JobID: "sample", TaskID: "receive"}, "")
	if err != nil {
		t.Fatal(err)
	}
	ui := bundle.UiSchema
	single := ui["sourceBatch"].(map[string]any)
	if single["ui:components"].(map[string]any)["stringField"] != "passportInputField" {
		t.Fatalf("sourceBatch ui = %#v", single)
	}
	opts := single["ui:options"].(map[string]any)["passportInput"].(map[string]any)
	if opts["kind"] != "sample" || opts["field"] != "sourceBatch" || opts["many"] != false ||
		fmt.Sprint(opts["sources"]) != "[lab-a/chain-collect/batch]" {
		t.Fatalf("sourceBatch picker = %#v", opts)
	}
	many := ui["references"].(map[string]any)
	if many["ui:components"].(map[string]any)["arrayField"] != "passportInputField" {
		t.Fatalf("references ui = %#v", many)
	}
	if mo := many["ui:options"].(map[string]any)["passportInput"].(map[string]any); fmt.Sprint(mo["max"]) != "2" || mo["many"] != true {
		t.Fatalf("references picker = %#v", mo)
	}
	if _, has := bundle.Schema["properties"].(map[string]any)["sourceBatch"].(map[string]any)["enum"]; has {
		t.Fatal("picker must not inject an enum")
	}
}
