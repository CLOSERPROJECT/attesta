package org

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

var (
	chainUpstream   = Scope{Org: "lab-a", Stream: "chain-collect"}
	chainDownstream = Scope{Org: "lab-b", Stream: "chain-analyse"}
)

const (
	chainUpstreamGTIN   = "09506000999012"
	chainDownstreamFile = "testdata/chains/lab-b--chain-analyse.yaml"
)

func chainLink(batch string) string { return untp.URL(chainUpstreamGTIN, batch, batch) }

func readChainYAML(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestParsePassportSource(t *testing.T) {
	for _, tc := range []struct {
		raw     string
		want    PassportSource
		wantErr string
	}{
		{raw: "lab-a/chain-collect", want: PassportSource{Org: "lab-a", Stream: "chain-collect"}},
		{raw: "lab-a/chain-collect/batch", want: PassportSource{Org: "lab-a", Stream: "chain-collect", Kind: "batch"}},
		{raw: "lab-a", wantErr: "not org/stream[/kind]"},
		{raw: "lab-a/chain-collect/batch/x", wantErr: "not org/stream[/kind]"},
		{raw: "Lab_A/chain-collect", wantErr: "org must be a slug"},
		{raw: "lab-a/Chain", wantErr: "stream must be a stream key"},
		{raw: "lab-a/chain-collect/bad-kind", wantErr: "kind must be an identifier"},
	} {
		got, err := ParsePassportSource(tc.raw)
		if tc.wantErr != "" {
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("%q: err = %v, want %q", tc.raw, err, tc.wantErr)
			}
			continue
		}
		if err != nil || got != tc.want || got.String() != tc.raw {
			t.Errorf("%q: got %#v (%q), err %v", tc.raw, got, got.String(), err)
		}
	}
}

func TestPassportInputDeclarationErrors(t *testing.T) {
	base := readChainYAML(t, chainDownstreamFile)
	if _, err := ParseOrgConfigYAML([]byte(base)); err != nil {
		t.Fatalf("fixture: %v", err)
	}
	const sourceBatch = `                sourceBatch:
                    from: lab-a/chain-collect/batch
                    min: 1`
	for _, tc := range []struct {
		name, old, new, want string
	}{
		{"field name", sourceBatch, strings.Replace(sourceBatch, "sourceBatch:", "source_batch:", 1), "field name must be camelCase"},
		{"also a field", "fields: [result, locked]", "fields: [result, locked, sourceBatch]", "an input is listed once"},
		{"also a ref", "fields: [result, locked]", "fields: [result, locked]\n            refs: {sourceBatch: sample}", "an input is listed once"},
		{"no source", "from: lab-a/chain-collect/batch", "from: []", "needs at least one source"},
		{"bad source", "from: lab-a/chain-collect/batch", "from: lab-a", "not org/stream[/kind]"},
		{"duplicate source", "from: [lab-a/chain-collect]", "from: [lab-a/chain-collect, lab-a/chain-collect]", "listed twice"},
		{"single with min 2", "min: 1\n", "min: 2\n", "min 2 needs many: true"},
		{"single with max", "min: 1\n", "min: 1\n                    max: 1\n", "max needs many: true"},
		{"min above max", "max: 2", "max: 2\n                    min: 3", "min 3 is above max 2"},
		{"unknown key", "many: true", "mnay: true", `unknown key "mnay"`},
		{"undeclared target", "sourceBatch: sample.sourceBatch, references", "sourceBatch: sample.result, references", `"result" is not in domain.entities.sample.inputs`},
		{"single on array", "sourceBatch: {type: string}\n                      references", "sourceBatch: {type: array, items: {type: string}}\n                      references", "must be type string"},
		{"many on string", "references: {type: array, items: {type: string}}", "references: {type: string}", "must be an array of strings"},
		{"missing property", "inputFields: {sourceBatch: sample.sourceBatch}", "inputFields: {batch: sample.sourceBatch}", `no schema property "batch"`},
		{"array item path", "inputFields: {sourceBatch: sample.sourceBatch}", "inputFields: {\"rows[].lot\": sample.sourceBatch}", `no schema property "rows"`},
		{"reserved alias", "as: sample", "as: inputs", "reserved for Passport inputs"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !strings.Contains(base, tc.old) {
				t.Fatalf("fixture lacks %q", tc.old)
			}
			_, err := ParseOrgConfigYAML([]byte(strings.Replace(base, tc.old, tc.new, 1)))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestPassportInputArrayItemPath(t *testing.T) {
	base := readChainYAML(t, chainDownstreamFile)
	cfgYAML := strings.Replace(base,
		"inputFields: {sourceBatch: sample.sourceBatch}\n",
		"inputFields: {\"rows[].batch\": sample.sourceBatch}\n", 1)
	cfgYAML = strings.Replace(cfgYAML,
		"                      sourceBatch: {type: string}\n                      result",
		"                      rows: {type: array, items: {type: object, properties: {batch: {type: string}}}}\n                      result", 1)
	if _, err := ParseOrgConfigYAML([]byte(cfgYAML)); err != nil {
		t.Fatal(err)
	}
}

func TestPassportInputsSurviveStoredConfigJSON(t *testing.T) {
	cfg, err := ParseOrgConfigYAML([]byte(readChainYAML(t, chainDownstreamFile)))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"from":["lab-a/chain-collect/batch"]`) {
		t.Fatalf("stored from is not a source path list: %s", raw)
	}
	var back OrgConfig
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back.Domain.Entities["sample"].Inputs, cfg.Domain.Entities["sample"].Inputs) {
		t.Fatalf("inputs = %#v, want %#v", back.Domain.Entities["sample"].Inputs, cfg.Domain.Entities["sample"].Inputs)
	}
	var one PassportSources
	if err := json.Unmarshal([]byte(`"lab-a/chain-collect"`), &one); err != nil || len(one) != 1 || one[0].Stream != "chain-collect" {
		t.Fatalf("scalar from = %#v, %v", one, err)
	}
}

// countingDPPStore counts identity lookups, so the retry test can tell a cached
// resolution from a second read.
type countingDPPStore struct {
	DPPStore
	mu      sync.Mutex
	lookups map[string]int
}

func (s *countingDPPStore) GetByIdentity(ctx context.Context, gtin, lot, serial string) (DPPRecord, error) {
	s.mu.Lock()
	s.lookups[untp.URL(gtin, lot, serial)]++
	s.mu.Unlock()
	return s.DPPStore.GetByIdentity(ctx, gtin, lot, serial)
}

// retryingDomainStore runs every Update callback twice, as a store does after
// losing a write race.
type retryingDomainStore struct{ *MemoryDomainStore }

func (s retryingDomainStore) Update(ctx context.Context, scope Scope, fn func(context.Context, Domain) (Domain, error), alongside ...StoreAlongside) (Domain, int64, error) {
	open, err := s.GetOpen(ctx, scope)
	if errors.Is(err, ErrNotFound) {
		open = EmptyDomain()
	} else if err != nil {
		return Domain{}, 0, err
	}
	if _, err := fn(ctx, open); err != nil {
		return Domain{}, 0, err
	}
	return s.MemoryDomainStore.Update(ctx, scope, fn, alongside...)
}

type chainHarness struct {
	t         *testing.T
	committer *TaskCommitter
	domains   *MemoryDomainStore
	passports *countingDPPStore
}

func newChainHarness(t *testing.T) *chainHarness {
	t.Helper()
	domains := NewMemoryDomainStore()
	configs := NewMemoryConfigStore()
	passports := &countingDPPStore{DPPStore: NewMemoryDPPStore(), lookups: map[string]int{}}
	for scope, path := range map[Scope]string{
		chainUpstream:   "testdata/chains/lab-a--chain-collect.yaml",
		chainDownstream: chainDownstreamFile,
	} {
		cfg, err := ParseOrgConfigYAML([]byte(readChainYAML(t, path)))
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if err := configs.Put(t.Context(), scope, "1", cfg); err != nil {
			t.Fatal(err)
		}
		if err := configs.SetActiveVersion(t.Context(), scope, "1"); err != nil {
			t.Fatal(err)
		}
	}
	return &chainHarness{
		t: t,
		committer: &TaskCommitter{
			Domains:    domains,
			Configs:    configs,
			DPPs:       passports,
			Authorizer: AllowAllAuthorizer{},
			Now:        func() time.Time { return time.Date(2026, 12, 19, 9, 0, 0, 0, time.UTC) },
		},
		domains:   domains,
		passports: passports,
	}
}

func (h *chainHarness) commit(scope Scope, req CommitRequest) (CommitResult, error) {
	op := OperatorIdentity{UserID: "ada", Org: scope.Org, Roles: []string{"operator", "analyst"}}
	return h.committer.Commit(h.t.Context(), scope, op, req)
}

func (h *chainHarness) issueBatch(id string) {
	h.t.Helper()
	if _, err := h.commit(chainUpstream, CommitRequest{TaskPath: "batch/register", Mint: startingNewMint(), Value: map[string]any{"batchId": id, "weightKg": 12.5}}); err != nil {
		h.t.Fatal(err)
	}
	if _, err := h.commit(chainUpstream, CommitRequest{TaskPath: "batch/lock", JobInstanceID: id, Value: map[string]any{}}); err != nil {
		h.t.Fatal(err)
	}
}

func (h *chainHarness) receive(value map[string]any) (CommitResult, error) {
	return h.commit(chainDownstream, CommitRequest{TaskPath: "sample/receive", Mint: startingNewMint(), Value: value})
}

func TestCommitBindsIssuedUpstreamPassport(t *testing.T) {
	h := newChainHarness(t)
	h.issueBatch("B1")
	rec, err := h.passports.Get(t.Context(), chainUpstream, "B1")
	if err != nil || rec.Kind != "batch" || rec.DigitalLink != chainLink("B1") {
		t.Fatalf("upstream passport = %#v, %v", rec, err)
	}

	res, err := h.receive(map[string]any{"sampleId": "S1", "sourceBatch": chainLink("B1"), "references": []any{chainLink("B1")}})
	if err != nil {
		t.Fatal(err)
	}
	if got := res.Domain.Kind("sample")["S1"]["sourceBatch"]; got != chainLink("B1") {
		t.Fatalf("sourceBatch = %#v", got)
	}

	// min is enforced when the Passport is issued, not on every write.
	if _, err := h.receive(map[string]any{"sampleId": "S2"}); err != nil {
		t.Fatalf("receive without input: %v", err)
	}
}

// The form's schema refuses these when a person sends them; a transform can still compute them.
func TestInputLinksRejectsOtherShapes(t *testing.T) {
	for _, tc := range []struct {
		in    PassportInputSpec
		value any
		want  string
	}{
		{PassportInputSpec{}, 42.0, "must be one Digital Link path"},
		{PassportInputSpec{Many: true}, chainLink("B1"), "must be a list of Digital Link paths"},
		{PassportInputSpec{Many: true}, []any{chainLink("B1"), 7.0}, "must be a list of Digital Link paths"},
	} {
		if _, err := inputLinks(tc.in, tc.value); err == nil || err.Error() != tc.want {
			t.Errorf("%v: err = %v, want %q", tc.value, err, tc.want)
		}
	}
}

func TestCommitRejectsBadPassportInputs(t *testing.T) {
	h := newChainHarness(t)
	for _, id := range []string{"B1", "B2", "B3"} {
		h.issueBatch(id)
	}
	// Passports the store holds that no Commit here could issue: another stream's,
	// and one of another kind in the declared stream.
	for _, rec := range []DPPRecord{
		{Org: "lab-c", Stream: "elsewhere", Kind: "batch", SubjectID: "X1", GTIN: chainUpstreamGTIN, Lot: "X1", Serial: "X1", IssuedAt: "t"},
		{Org: "lab-a", Stream: "chain-collect", Kind: "crate", SubjectID: "C1", GTIN: chainUpstreamGTIN, Lot: "C1", Serial: "C1", IssuedAt: "t"},
	} {
		rec.DigitalLink = untp.URL(rec.GTIN, rec.Lot, rec.Serial)
		if err := h.passports.Create(t.Context(), rec); err != nil {
			t.Fatal(err)
		}
	}

	for _, tc := range []struct {
		name  string
		value map[string]any
		code  RefusalCode
		want  string
	}{
		{"single not a string", map[string]any{"sourceBatch": 42}, CodeSchema, "/sourceBatch type type string"},
		{"many not a list", map[string]any{"references": chainLink("B1")}, CodeSchema, "/references type type array"},
		{"many with a non-string", map[string]any{"references": []any{chainLink("B1"), 7}}, CodeSchema, "/references/1 type type string"},
		{"short gtin", map[string]any{"sourceBatch": "/01/9506000999012/10/B1/21/B1"}, CodeInputNotPassport, "not in canonical form " + chainLink("B1")},
		{"absolute url", map[string]any{"sourceBatch": "https://example.test" + chainLink("B1")}, CodeInputNotPassport, "not a Digital Link path"},
		{"over max", map[string]any{"references": []any{chainLink("B1"), chainLink("B2"), chainLink("B3")}}, CodeInputTooMany, "holds 3 Passports, more than max 2"},
		{"duplicate", map[string]any{"references": []any{chainLink("B1"), chainLink("B1")}}, CodeInputDuplicate, "listed twice (" + chainLink("B1") + ")"},
		{"not issued", map[string]any{"sourceBatch": chainLink("B9")}, CodeInputNotFound, "no issued Passport at this Digital Link (" + chainLink("B9") + ")"},
		{"wrong source", map[string]any{"sourceBatch": chainLink("X1")}, CodeInputWrongSource, "issued by lab-c/elsewhere/batch, not a declared source (lab-a/chain-collect/batch)"},
		{"wrong kind", map[string]any{"sourceBatch": chainLink("C1")}, CodeInputWrongSource, "issued by lab-a/chain-collect/crate, not a declared source"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before, err := h.domains.Revision(t.Context(), chainDownstream)
			if err != nil {
				t.Fatal(err)
			}
			tc.value["sampleId"] = "S-" + strings.ReplaceAll(tc.name, " ", "-")
			_, err = h.receive(tc.value)
			var ce *Refusal
			if !asRefusal(err, &ce) || ce.Code != tc.code || !strings.Contains(ce.Message, tc.want) {
				t.Fatalf("err = %v, want %s containing %q", err, tc.code, tc.want)
			}
			if after, _ := h.domains.Revision(t.Context(), chainDownstream); after != before {
				t.Fatalf("revision %d → %d: a refused input wrote the Domain", before, after)
			}
		})
	}

	// A kind-less source admits every kind the stream issues.
	if _, err := h.receive(map[string]any{"sampleId": "S-any-kind", "references": []any{chainLink("C1")}}); err != nil {
		t.Fatalf("kind-less source: %v", err)
	}
}

func TestCommitChecksOnlyChangedInputs(t *testing.T) {
	h := newChainHarness(t)
	h.issueBatch("B1")
	if _, err := h.receive(map[string]any{"sampleId": "S1", "sourceBatch": chainLink("B1")}); err != nil {
		t.Fatal(err)
	}
	// The upstream record disappears (a reseed): the unchanged value is not re-checked.
	if err := h.passports.DeleteByScope(t.Context(), chainUpstream); err != nil {
		t.Fatal(err)
	}
	relink := func(value map[string]any) error {
		_, err := h.commit(chainDownstream, CommitRequest{TaskPath: "sample/relink", JobInstanceID: "S1", Value: value})
		return err
	}
	if err := relink(map[string]any{"sourceBatch": chainLink("B1"), "result": "ok"}); err != nil {
		t.Fatalf("unchanged input: %v", err)
	}
	if err := relink(map[string]any{"result": "again"}); err != nil {
		t.Fatalf("value without the input: %v", err)
	}
	var ce *Refusal
	if err := relink(map[string]any{"sourceBatch": chainLink("B2")}); !asRefusal(err, &ce) || ce.Code != CodeInputNotFound {
		t.Fatalf("changed input to a missing Passport: err = %v", err)
	}
}

func TestCommitInputResolutionIsCachedAcrossRetries(t *testing.T) {
	h := newChainHarness(t)
	h.issueBatch("B1")
	h.issueBatch("B2")
	h.committer.Domains = retryingDomainStore{h.domains}
	if _, err := h.receive(map[string]any{"sampleId": "S1", "sourceBatch": chainLink("B1"), "references": []any{chainLink("B1"), chainLink("B2")}}); err != nil {
		t.Fatal(err)
	}
	for _, link := range []string{chainLink("B1"), chainLink("B2")} {
		if n := h.passports.lookups[link]; n != 1 {
			t.Errorf("%s looked up %d times, want 1", link, n)
		}
	}
}

func TestWriteCommitErrorInputIsBadRequest(t *testing.T) {
	rec := httptest.NewRecorder()
	writeCommitError(rec, inputValueError{code: CodeInputDuplicate, reason: errors.New("listed twice")}.refusal("sample.sourceBatch", nil))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "sample.sourceBatch") {
		t.Fatalf("status %d body %q", rec.Code, rec.Body.String())
	}
}
