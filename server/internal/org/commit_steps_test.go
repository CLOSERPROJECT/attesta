package org

import (
	"context"
	"errors"
	"os"
	"reflect"
	"testing"
	"time"
)

var (
	parcelScope = Scope{Org: "acme", Stream: "parcels"}
	parcelOp    = OperatorIdentity{UserID: "olga", Org: "acme", Roles: []string{"operator"}}
	parcelClock = time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
)

// parcelHarness commits on testdata/commit-effects.yaml and writes down, in order, what each Commit
// asks and causes outside the Domain.
type parcelHarness struct {
	t         *testing.T
	committer *TaskCommitter
	domains   DomainStore
	passports DPPStore
	links     *MemoryLinkStore
	http      *recordingHttpPort
	notifier  *recordingNotifier
	log       []string
}

func newParcelHarness(t *testing.T, domains DomainStore, passports DPPStore) *parcelHarness {
	t.Helper()
	raw, err := os.ReadFile("testdata/commit-effects.yaml")
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := ParseOrgConfigYAML(raw)
	if err != nil {
		t.Fatal(err)
	}
	configs := NewMemoryConfigStore()
	if err := configs.Put(t.Context(), parcelScope, "1", cfg); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(t.Context(), parcelScope, "1"); err != nil {
		t.Fatal(err)
	}
	h := &parcelHarness{t: t, domains: domains, passports: passports, links: NewMemoryLinkStore(), http: &recordingHttpPort{}, notifier: &recordingNotifier{}}
	h.committer = &TaskCommitter{
		Domains: domains, Configs: configs, DPPs: passports,
		Authorizer: loggedAuthorizer{roleAuthorizer{}, h},
		HttpPort:   loggedHttpPort{h.http, h},
		LinkStore:  loggedLinkStore{h.links, h},
		Changes:    loggedNotifier{h.notifier, h},
		Now:        func() time.Time { return parcelClock },
	}
	return h
}

func (h *parcelHarness) note(what string) { h.log = append(h.log, what) }

type loggedAuthorizer struct {
	Authorizer
	h *parcelHarness
}

func (a loggedAuthorizer) AllowCommit(ctx context.Context, q AuthorizeCommit) (bool, error) {
	a.h.note("authorize")
	return a.Authorizer.AllowCommit(ctx, q)
}

type loggedHttpPort struct {
	HttpPort
	h *parcelHarness
}

func (p loggedHttpPort) Request(ctx context.Context, req HttpRequest) (HttpPortResponse, error) {
	p.h.note("http " + req.URL)
	return p.HttpPort.Request(ctx, req)
}

type loggedLinkStore struct {
	LinkStore
	h *parcelHarness
}

func (s loggedLinkStore) Put(ctx context.Context, scope Scope, addr SubmissionAddress, timestamp string, links []HttpLinkItem) error {
	s.h.note("links")
	return s.LinkStore.Put(ctx, scope, addr, timestamp, links)
}

type loggedNotifier struct {
	DomainChangeNotifier
	h *parcelHarness
}

func (n loggedNotifier) DomainChanged(scope Scope, revision int64) {
	n.h.note("notify")
	n.DomainChangeNotifier.DomainChanged(scope, revision)
}

func (h *parcelHarness) open(value map[string]any) string {
	h.t.Helper()
	res, err := h.committer.Commit(h.t.Context(), parcelScope, parcelOp, CommitRequest{TaskPath: "parcel/open", Value: value, Mint: startingNewMint()})
	if err != nil {
		h.t.Fatal(err)
	}
	return res.JobInstanceID
}

func (h *parcelHarness) commit(task, parcel string) (CommitResult, error) {
	return h.committer.Commit(h.t.Context(), parcelScope, parcelOp, CommitRequest{TaskPath: "parcel/" + task, JobInstanceID: parcel, StreamInstanceID: parcel, Value: map[string]any{}})
}

// sealed opens a parcel and seals it, so that its lock is next, and forgets what that caused.
func (h *parcelHarness) sealed(value map[string]any) string {
	h.t.Helper()
	parcel := h.open(value)
	if _, err := h.commit("seal", parcel); err != nil {
		h.t.Fatal(err)
	}
	h.log, h.notifier.calls, h.http.calls, h.http.i = nil, nil, nil, 0
	return parcel
}

func (h *parcelHarness) revision() int64 {
	h.t.Helper()
	revision, err := h.domains.Revision(h.t.Context(), parcelScope)
	if err != nil {
		h.t.Fatal(err)
	}
	return revision
}

func (h *parcelHarness) wantLog(want ...string) {
	h.t.Helper()
	if !reflect.DeepEqual(h.log, want) {
		h.t.Errorf("steps = %q, want %q", h.log, want)
	}
}

type failingLinkStore struct{ LinkStore }

func (failingLinkStore) Put(context.Context, Scope, SubmissionAddress, string, []HttpLinkItem) error {
	return errors.New("links down")
}

func TestCommitResult(t *testing.T) {
	h := newParcelHarness(t, NewMemoryDomainStore(), NewMemoryDPPStore())
	parcel := h.open(map[string]any{"code": "P1", "serial": "S1"})
	h.log = nil

	res, err := h.commit("seal", parcel)
	if err != nil {
		t.Fatal(err)
	}
	ts := parcelClock.Format(time.RFC3339Nano)
	if res.Org != "acme" || res.JobInstanceID != "P1" || res.SubmissionID != ts || res.Revision != 2 {
		t.Errorf("result = %s %s %s revision %d", res.Org, res.JobInstanceID, res.SubmissionID, res.Revision)
	}
	if res.Navigation != CommitNextTask || res.NextTaskFormBundle == nil || res.NextTaskFormBundle.TaskID != "lock" {
		t.Errorf("navigation = %q, next form %#v", res.Navigation, res.NextTaskFormBundle)
	}
	wantLinks := []HttpLinkItem{
		{Label: "Label", URL: "recorded://POST:/effects/label", Action: HttpActionLink},
		{Label: "Manifest", URL: "recorded://POST:/effects/manifest", Action: HttpActionLink},
	}
	if !reflect.DeepEqual(res.Links, wantLinks) {
		t.Errorf("links = %#v", res.Links)
	}
	stored, err := h.links.Get(t.Context(), parcelScope, SubmissionAddress{JobID: "parcel", JobInstanceID: parcel, TaskID: "seal"}, ts)
	if err != nil || !reflect.DeepEqual(stored, wantLinks) {
		t.Errorf("stored links = %#v, %v", stored, err)
	}
	h.wantLog("authorize", "http /effects/label", "http /effects/manifest", "links", "notify")

	h.log = nil
	res, err = h.commit("lock", parcel)
	if err != nil {
		t.Fatal(err)
	}
	if res.Navigation != CommitNextHome || res.NextTaskFormBundle != nil || res.Revision != 3 {
		t.Errorf("navigation = %q, next form %#v, revision %d", res.Navigation, res.NextTaskFormBundle, res.Revision)
	}
	if len(res.Links) != 2 || res.Links[0].Label != "Digital Product Passport" || res.Links[1].Label != "Archive" {
		t.Errorf("links = %#v, want the Passport first", res.Links)
	}
	h.wantLog("authorize", "http /effects/archive", "links", "notify")
}

// A lost race runs the rules again, and nothing else.
func TestCommitRetryRunsOnlyTheRulesAgain(t *testing.T) {
	h := newParcelHarness(t, retryingDomainStore{NewMemoryDomainStore()}, NewMemoryDPPStore())
	parcel := h.sealed(map[string]any{"code": "P1", "serial": "S1"})
	before := h.revision()
	res, err := h.commit("lock", parcel)
	if err != nil {
		t.Fatal(err)
	}
	if res.Revision != before+1 {
		t.Errorf("revision %d, want %d", res.Revision, before+1)
	}
	h.wantLog("authorize", "authorize", "http /effects/archive", "links", "notify")
}

func TestCommitRefusedCausesNothing(t *testing.T) {
	for name, tc := range map[string]struct {
		op    OperatorIdentity
		value map[string]any
		setup func(h *parcelHarness, parcel string)
		code  RefusalCode
		asked bool
	}{
		"instance": {op: parcelOp, code: CodeClosed, setup: func(h *parcelHarness, parcel string) {
			if _, err := h.commit("lock", parcel); err != nil {
				h.t.Fatal(err)
			}
		}},
		"role": {op: OperatorIdentity{UserID: "ivan", Org: "acme", Roles: []string{"inspector"}}, code: CodeRoleNotAllowed, asked: true},
		"passport exists": {op: parcelOp, code: CodePassportExists, asked: true, setup: func(h *parcelHarness, parcel string) {
			if err := h.passports.Create(h.t.Context(), DPPRecord{Org: "acme", Stream: "parcels", SubjectID: parcel}); err != nil {
				h.t.Fatal(err)
			}
		}},
		"no passport store": {op: parcelOp, code: CodeNotConfigured, asked: true, setup: func(h *parcelHarness, _ string) { h.committer.DPPs = nil }},
		"store":             {op: parcelOp, code: CodeDataChanged, setup: func(h *parcelHarness, _ string) { h.committer.Domains = conflictDomainStore{h.domains} }},
	} {
		t.Run(name, func(t *testing.T) {
			h := newParcelHarness(t, NewMemoryDomainStore(), NewMemoryDPPStore())
			parcel := h.sealed(map[string]any{"code": "P1", "serial": "S1"})
			if tc.setup != nil {
				tc.setup(h, parcel)
			}
			h.log = nil
			before := h.revision()
			_, err := h.committer.Commit(t.Context(), parcelScope, tc.op, CommitRequest{TaskPath: "parcel/lock", JobInstanceID: parcel, StreamInstanceID: parcel, Value: map[string]any{}})
			wantCommitErr(t, err, tc.code, "")
			if after := h.revision(); after != before {
				t.Errorf("revision %d → %d", before, after)
			}
			if tc.asked {
				h.wantLog("authorize")
			} else {
				h.wantLog()
			}
		})
	}
}

func TestCommitSurvivesALinkStoreThatFails(t *testing.T) {
	h := newParcelHarness(t, NewMemoryDomainStore(), NewMemoryDPPStore())
	parcel := h.open(map[string]any{"code": "P1", "serial": "S1"})
	h.committer.LinkStore = failingLinkStore{}
	res, err := h.commit("seal", parcel)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Links) != 2 {
		t.Errorf("links = %#v", res.Links)
	}
}

func TestCommitStoredButNextFormFails(t *testing.T) {
	h := newParcelHarness(t, NewMemoryDomainStore(), NewMemoryDPPStore())
	parcel := h.open(map[string]any{"code": "P1", "serial": "S1", "broken": true})
	h.log = nil
	if _, err := h.commit("seal", parcel); err == nil {
		t.Fatal("want an error")
	}
	if got := h.revision(); got != 2 {
		t.Errorf("revision %d, want 2: the Commit is stored", got)
	}
	h.wantLog("authorize", "notify")
}

func TestCommitStoredButPassportFails(t *testing.T) {
	for name, tc := range map[string]struct {
		value map[string]any
		setup func(h *parcelHarness)
	}{
		"identity does not evaluate": {value: map[string]any{"code": "P1"}},
		"insert fails": {value: map[string]any{"code": "P1", "serial": "S1"}, setup: func(h *parcelHarness) {
			h.committer.DPPs = &createErrDPPStore{err: errors.New("boom")}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			h := newParcelHarness(t, NewMemoryDomainStore(), NewMemoryDPPStore())
			parcel := h.sealed(tc.value)
			if tc.setup != nil {
				tc.setup(h)
			}
			if _, err := h.commit("lock", parcel); err == nil {
				t.Fatal("want an error")
			}
			if got := h.revision(); got != 3 {
				t.Errorf("revision %d, want 3: the Commit is stored", got)
			}
			h.wantLog("authorize", "notify")
		})
	}
}

// Each request breaks its own rule and the ones below it.
func TestCommitRefusalsInOrder(t *testing.T) {
	inspector := OperatorIdentity{UserID: "ivan", Org: "acme", Roles: []string{"inspector"}}
	operator := OperatorIdentity{UserID: "olga", Org: "acme", Roles: operatorOnly}
	badFile := map[string]any{"photo": "x", "nope": 1}
	for _, tc := range []struct {
		name    string
		scope   Scope
		op      OperatorIdentity
		req     CommitRequest
		code    RefusalCode
		message string
	}{
		{"scope", Scope{}, inspector, CommitRequest{TaskPath: "nope"}, CodeForbidden, "organization"},
		{"task path", rulesScope, inspector, CommitRequest{TaskPath: "nope", Mint: &CommitMint{Kind: "other"}}, CodeBadRequest, "path"},
		{"mint", rulesScope, inspector, CommitRequest{TaskPath: "visit/gone", JobInstanceID: "_new", Mint: &CommitMint{Kind: "other"}}, CodeBadRequest, "mint.kind"},
		{"_new", rulesScope, inspector, CommitRequest{TaskPath: "visit/gone", JobInstanceID: "_new"}, CodeBadRequest, "_new"},
		{"no instance", rulesScope, inspector, CommitRequest{TaskPath: "visit/gone"}, CodeBadRequest, "jobInstanceId required"},
		{"no value", rulesScope, inspector, CommitRequest{TaskPath: "visit/gone", JobInstanceID: "V0"}, CodeBadRequest, "value required"},
		{"unknown Task", rulesScope, inspector, CommitRequest{TaskPath: "visit/gone", JobInstanceID: "V0", Value: badFile}, CodeTaskNotFound, "gone"},
		{"files", rulesScope, inspector, CommitRequest{TaskPath: "visit/once", JobInstanceID: "V0", StreamInstanceID: "V1", Value: badFile}, CodeFileNotUploaded, ""},
		{"instance", rulesScope, inspector, CommitRequest{TaskPath: "visit/ready", JobInstanceID: "V2", StreamInstanceID: "V1", Value: map[string]any{"nope": 1}}, CodeWrongInstance, ""},
		{"role", rulesScope, inspector, CommitRequest{TaskPath: "single/start", Mint: startingNewMint(), StreamInstanceID: "V1", Value: map[string]any{"lotId": "L1"}}, CodeRoleNotAllowed, ""},
		{"starts once", rulesScope, operator, CommitRequest{TaskPath: "single/start", Mint: startingNewMint(), StreamInstanceID: "V1", Value: map[string]any{"lotId": "L1"}}, CodeJobStartsOnce, ""},
		{"apply", rulesScope, operator, CommitRequest{TaskPath: "lot/take", Mint: startingNewMint(), StreamInstanceID: "V2", Value: map[string]any{"lotId": "L1"}}, CodeAlreadyExists, ""},
		{"instance of a start", rulesScope, operator, CommitRequest{TaskPath: "some/start", Mint: startingNewMint(), StreamInstanceID: "V2", Value: map[string]any{"lotId": "L1"}}, CodeWrongInstance, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			domain := rulesDomain()
			started(&domain, "single", "start", "L1")
			started(&domain, "lot", "take", "L1")
			h := newRulesHarness(t, rulesConfig(t), roleAuthorizer{}, tc.op, domain)
			_, err := h.api.TaskCommitter.Commit(t.Context(), tc.scope, tc.op, tc.req)
			wantCommitErr(t, err, tc.code, tc.message)
			if got, _ := h.domains.Revision(t.Context(), rulesScope); got != 1 {
				t.Errorf("revision %d, want 1", got)
			}
		})
	}
}

func TestCommitRefusesAnIssuedPassportBeforeItsInputs(t *testing.T) {
	h := newChainHarness(t)
	if _, err := h.receive(map[string]any{"sampleId": "S1"}); err != nil {
		t.Fatal(err)
	}
	wantCommitErr(t, h.lock(chainDownstream, "sample/lock", "S1"), CodeInputTooFew, "")
	if err := h.passports.Create(t.Context(), DPPRecord{Org: chainDownstream.Org, Stream: chainDownstream.Stream, SubjectID: "S1"}); err != nil {
		t.Fatal(err)
	}
	wantCommitErr(t, h.lock(chainDownstream, "sample/lock", "S1"), CodePassportExists, "")
}
