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

func newParcelHarnessOn(t *testing.T, stores func(*testing.T) (DomainStore, DPPStore)) *parcelHarness {
	t.Helper()
	domains, passports := stores(t)
	return newParcelHarness(t, domains, passports)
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

func (h *parcelHarness) wantFailed(res CommitResult, want ...EffectCode) {
	h.t.Helper()
	var got []EffectCode
	for _, f := range res.FailedEffects {
		got = append(got, f.Code)
	}
	if !reflect.DeepEqual(got, want) {
		h.t.Errorf("failed effects = %q, want %q", got, want)
	}
}

// Once stored, a Commit is a success that names what went wrong.
func TestCommitStoredIsNeverRefused(t *testing.T) {
	t.Run("links", func(t *testing.T) {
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
		h.wantFailed(res, EffectLinksNotSaved)
	})
	t.Run("http", func(t *testing.T) {
		h := newParcelHarness(t, NewMemoryDomainStore(), NewMemoryDPPStore())
		parcel := h.open(map[string]any{"code": "P1", "serial": "S1"})
		h.http.errs = []error{errors.New("printer down")}
		res, err := h.commit("seal", parcel)
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Links) != 1 || res.Links[0].Label != "Manifest" || res.Navigation != CommitNextTask {
			t.Errorf("links = %#v, navigation %q", res.Links, res.Navigation)
		}
		h.wantFailed(res, EffectHTTPFailed)
		if got := h.revision(); got != res.Revision || got != 2 {
			t.Errorf("revision %d, result says %d, want 2", got, res.Revision)
		}
	})
	t.Run("next form", func(t *testing.T) {
		h := newParcelHarness(t, NewMemoryDomainStore(), NewMemoryDPPStore())
		parcel := h.open(map[string]any{"code": "P1", "serial": "S1", "broken": true})
		h.log = nil
		res, err := h.commit("seal", parcel)
		if err != nil {
			t.Fatal(err)
		}
		if res.Navigation != CommitNextHome || res.NextTaskFormBundle != nil || len(res.Links) != 2 {
			t.Errorf("navigation = %q, next form %#v, links %#v", res.Navigation, res.NextTaskFormBundle, res.Links)
		}
		h.wantFailed(res, EffectNextFormFailed)
		h.wantLog("authorize", "http /effects/label", "http /effects/manifest", "links", "notify")
	})
	t.Run("the person leaves", func(t *testing.T) {
		h := newParcelHarness(t, NewMemoryDomainStore(), NewMemoryDPPStore())
		parcel := h.open(map[string]any{"code": "P1", "serial": "S1"})
		ctx, leave := context.WithCancel(t.Context())
		h.committer.Domains = leavingDomainStore{h.domains, leave}
		h.committer.HttpPort = cancellableHttpPort{h.http}
		res, err := h.committer.Commit(ctx, parcelScope, parcelOp, CommitRequest{TaskPath: "parcel/seal", JobInstanceID: parcel, Value: map[string]any{}})
		if err != nil {
			t.Fatal(err)
		}
		h.wantFailed(res)
	})
}

// leavingDomainStore ends the request as soon as the write is stored.
type leavingDomainStore struct {
	DomainStore
	leave func()
}

func (s leavingDomainStore) Update(ctx context.Context, scope Scope, fn func(context.Context, Domain) (Domain, error), alongside ...StoreAlongside) (Domain, int64, error) {
	defer s.leave()
	return s.DomainStore.Update(ctx, scope, fn, alongside...)
}

type cancellableHttpPort struct{ HttpPort }

func (p cancellableHttpPort) Request(ctx context.Context, req HttpRequest) (HttpPortResponse, error) {
	if err := ctx.Err(); err != nil {
		return HttpPortResponse{}, err
	}
	return p.HttpPort.Request(ctx, req)
}

type createFailsDPPStore struct{ DPPStore }

func (createFailsDPPStore) Create(context.Context, DPPRecord) error { return errors.New("boom") }

func (h *parcelHarness) wantNoPassport(parcel string) {
	h.t.Helper()
	if _, err := h.passports.Get(h.t.Context(), parcelScope, parcel); !errors.Is(err, ErrNotFound) {
		h.t.Errorf("passport of %s = %v, want none", parcel, err)
	}
}

func TestPassportIsStoredWithTheDomainOrNotAtAll(t *testing.T) {
	testPassportIsStoredWithTheDomainOrNotAtAll(t, func(*testing.T) (DomainStore, DPPStore) {
		return NewMemoryDomainStore(), NewMemoryDPPStore()
	})
}

func testPassportIsStoredWithTheDomainOrNotAtAll(t *testing.T, stores func(*testing.T) (DomainStore, DPPStore)) {
	refused := func(t *testing.T, h *parcelHarness, parcel string) error {
		t.Helper()
		before := h.revision()
		_, err := h.commit("lock", parcel)
		if err == nil {
			t.Fatal("want an error")
		}
		if after := h.revision(); after != before {
			t.Errorf("revision %d → %d: a refused Commit is stored", before, after)
		}
		open, err2 := h.domains.GetOpen(t.Context(), parcelScope)
		if err2 != nil || open.Kind("parcel")[parcel]["locked"] != nil {
			t.Errorf("parcel = %#v, %v, want it open and not locked", open.Kind("parcel")[parcel], err2)
		}
		h.wantLog("authorize")
		return err
	}

	t.Run("identity does not evaluate", func(t *testing.T) {
		h := newParcelHarnessOn(t, stores)
		parcel := h.sealed(map[string]any{"code": "P1"})
		wantCommitErr(t, refused(t, h, parcel), CodeConfigError, "")
		h.wantNoPassport(parcel)
	})
	t.Run("insert fails", func(t *testing.T) {
		h := newParcelHarnessOn(t, stores)
		parcel := h.sealed(map[string]any{"code": "P1", "serial": "S1"})
		h.committer.DPPs = createFailsDPPStore{h.passports}
		if err := refused(t, h, parcel); err.Error() != "boom" {
			t.Errorf("err = %v", err)
		}
		h.committer.DPPs = h.passports
		if _, err := h.commit("lock", parcel); err != nil {
			t.Errorf("the same Commit again: %v", err)
		}
		if _, err := h.passports.Get(t.Context(), parcelScope, parcel); err != nil {
			t.Error(err)
		}
	})
	t.Run("identity already issued", func(t *testing.T) {
		h := newParcelHarnessOn(t, stores)
		first := h.sealed(map[string]any{"code": "P1", "serial": "S1"})
		if _, err := h.commit("lock", first); err != nil {
			t.Fatal(err)
		}
		second := h.sealed(map[string]any{"code": "P2", "serial": "S1"})
		wantCommitErr(t, refused(t, h, second), CodePassportExists, "")
		h.wantNoPassport(second)
	})
}

// issueTogether locks both parcels at once and returns the refusal of the one that lost.
func (h *parcelHarness) issueTogether(a, b string) error {
	h.t.Helper()
	before := h.revision()
	// The harness log is not for concurrent use.
	h.committer.Authorizer, h.committer.HttpPort, h.committer.LinkStore, h.committer.Changes = roleAuthorizer{}, nil, nil, nil
	errs := make(chan error)
	for _, parcel := range []string{a, b} {
		go func() {
			_, err := h.commit("lock", parcel)
			errs <- err
		}()
	}
	lost, other := <-errs, <-errs
	if lost == nil {
		lost, other = other, lost
	}
	if lost == nil || other != nil {
		h.t.Fatalf("errors = %v and %v, want one stored and one refused", lost, other)
	}
	if after := h.revision(); after != before+1 {
		h.t.Errorf("revision %d → %d, want one Commit stored", before, after)
	}
	page, err := h.passports.List(h.t.Context(), PassportQuery{Sources: []PassportSource{{Org: "acme", Stream: "parcels"}}})
	if err != nil || len(page.Items) != 1 {
		h.t.Errorf("%d Passports, %v, want 1", len(page.Items), err)
	}
	return lost
}

func TestOfTwoCommitsIssuingTogetherOneIsStored(t *testing.T) {
	testOfTwoCommitsIssuingTogetherOneIsStored(t, func(*testing.T) (DomainStore, DPPStore) {
		return NewMemoryDomainStore(), NewMemoryDPPStore()
	})
}

func testOfTwoCommitsIssuingTogetherOneIsStored(t *testing.T, stores func(*testing.T) (DomainStore, DPPStore)) {
	t.Run("same subject", func(t *testing.T) {
		h := newParcelHarnessOn(t, stores)
		parcel := h.sealed(map[string]any{"code": "P1", "serial": "S1"})
		wantCommitErr(t, h.issueTogether(parcel, parcel), CodeClosed, "")
	})
	t.Run("same identity", func(t *testing.T) {
		h := newParcelHarnessOn(t, stores)
		first := h.sealed(map[string]any{"code": "P1", "serial": "S1"})
		second := h.sealed(map[string]any{"code": "P2", "serial": "S1"})
		wantCommitErr(t, h.issueTogether(first, second), CodePassportExists, "")
	})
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

func TestTheCommitThatClosesIssuesItsPassport(t *testing.T) {
	testTheCommitThatClosesIssuesItsPassport(t, func(*testing.T) (DomainStore, DPPStore) {
		return NewMemoryDomainStore(), NewMemoryDPPStore()
	})
}

func testTheCommitThatClosesIssuesItsPassport(t *testing.T, stores func(*testing.T) (DomainStore, DPPStore)) {
	h := newParcelHarnessOn(t, stores)
	parcel := h.sealed(map[string]any{"code": "P1", "serial": "S1"})
	res, err := h.commit("lock", parcel)
	if err != nil {
		t.Fatal(err)
	}
	owned, err := h.domains.GetInstance(t.Context(), parcelScope, parcel)
	if err != nil {
		t.Fatal(err)
	}
	want := Closing{Instance: parcel, At: parcelClock}
	for name, d := range map[string]Domain{"result": res.Domain, "stored": owned} {
		if stamp, ok := jobClosing(d, "parcel", parcel); !ok || !stamp.equal(want) {
			t.Errorf("%s job closing = %+v ok=%v, want %+v", name, stamp, ok, want)
		}
		if got := d.EntityMeta["parcel"][parcel].Closing; !got.equal(want) {
			t.Errorf("%s entity closing = %+v, want %+v", name, got, want)
		}
	}
	record, err := h.passports.Get(t.Context(), parcelScope, parcel)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]any{"parcel": parcel, "locked": true}; !reflect.DeepEqual(record.Snapshot, want) {
		t.Errorf("snapshot = %#v, want %#v", record.Snapshot, want)
	}
}

func TestCommitRefusesToCloseBeforeItsPassport(t *testing.T) {
	h := newParcelHarness(t, NewMemoryDomainStore(), NewMemoryDPPStore())
	parcel := h.sealed(map[string]any{"code": "P1", "serial": "S1"})
	if err := h.passports.Create(t.Context(), DPPRecord{Org: "acme", Stream: "parcels", SubjectID: parcel}); err != nil {
		t.Fatal(err)
	}
	_, err := h.commit("lock", parcel)
	wantCommitErr(t, err, CodePassportExists, "")

	cfg, err := LoadActiveConfig(t.Context(), h.committer.Configs, parcelScope)
	if err != nil {
		t.Fatal(err)
	}
	spec := cfg.Domain.Entities["parcel"]
	spec.OpenWhile = `$error("no answer")`
	cfg.Domain.Entities["parcel"] = spec
	configs := NewMemoryConfigStore()
	if err := configs.Put(t.Context(), parcelScope, "2", cfg); err != nil {
		t.Fatal(err)
	}
	if err := configs.SetActiveVersion(t.Context(), parcelScope, "2"); err != nil {
		t.Fatal(err)
	}
	h.committer.Configs = configs
	_, err = h.commit("lock", parcel)
	wantCommitErr(t, err, CodeConfigRule, "no answer")
}
