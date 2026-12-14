package org

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

func TestCollectInstancePassportsScopesToStreamInstance(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	passports := NewMemoryDPPStore()
	c.DPPs = passports
	c.Now = func() time.Time { return time.Date(2026, 11, 4, 14, 0, 0, 0, time.UTC) }

	loadA, _ := seedFullyProcessedLoad(t, c)
	domain, err := c.Domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	truckA, _ := domain.Kind("lot")[loadA]["truckId"].(string)
	if truckA == "" {
		t.Fatal("expected truckId on locked lot")
	}
	truckB := commitTruckArrive(t, c)
	_ = commitLotRegister(t, c, truckB, registerLotValue())

	locked, err := c.Commit(t.Context(), FeragameScope(), adminOp(), CommitRequest{
		TaskPath:         "lot_processing/lock",
		JobInstanceID:    loadA,
		Value:            map[string]any{"ack": true},
		StreamInstanceID: truckA,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(locked.Links) != 1 {
		t.Fatalf("links = %#v", locked.Links)
	}

	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	domain, err = c.Domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}

	focusA, err := TimelineInstance(truckA)
	if err != nil {
		t.Fatal(err)
	}
	gotA, err := CollectInstancePassports(t.Context(), cfg, domain, focusA, passports)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotA) != 1 || gotA[0].SubjectID != loadA {
		t.Fatalf("truck A passports = %#v, want subject %s", gotA, loadA)
	}
	wantLink := untp.URL("09506000134352", "FIR-1", loadA)
	if gotA[0].DigitalLink != wantLink {
		t.Fatalf("digitalLink = %q, want %q", gotA[0].DigitalLink, wantLink)
	}

	focusB, err := TimelineInstance(truckB)
	if err != nil {
		t.Fatal(err)
	}
	gotB, err := CollectInstancePassports(t.Context(), cfg, domain, focusB, passports)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotB) != 0 {
		t.Fatalf("truck B passports = %#v, want none", gotB)
	}

	boot, err := CollectInstancePassports(t.Context(), cfg, domain, TimelineBoot(), passports)
	if err != nil {
		t.Fatal(err)
	}
	if len(boot) != 0 {
		t.Fatalf("boot passports = %#v", boot)
	}

	cfgNoDPP := cfg
	cfgNoDPP.DPP = nil
	empty, err := CollectInstancePassports(t.Context(), cfgNoDPP, domain, focusA, passports)
	if err != nil {
		t.Fatal(err)
	}
	if len(empty) != 0 {
		t.Fatalf("no passport block = %#v", empty)
	}
}

func TestHandlePassportsScopedToStreamInstance(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	passports := NewMemoryDPPStore()
	c.DPPs = passports
	c.Now = func() time.Time { return time.Date(2026, 11, 4, 14, 0, 0, 0, time.UTC) }

	loadA, _ := seedFullyProcessedLoad(t, c)
	domain, err := c.Domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	truckA, _ := domain.Kind("lot")[loadA]["truckId"].(string)
	if truckA == "" {
		t.Fatal("expected truckId")
	}
	truckB := commitTruckArrive(t, c)
	if _, err := c.Commit(t.Context(), FeragameScope(), adminOp(), CommitRequest{
		TaskPath:         "lot_processing/lock",
		JobInstanceID:    loadA,
		Value:            map[string]any{"ack": true},
		StreamInstanceID: truckA,
	}); err != nil {
		t.Fatal(err)
	}

	h := &API{
		DomainLoader: loader,
		DPPs:         passports,
		Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
			return adminOp(), true
		},
	}

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/passports?stream=pv-recovery&instance="+truckA, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var got InstancePassportsView
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Passports) != 1 || got.Passports[0].SubjectID != loadA {
		t.Fatalf("passports = %#v", got.Passports)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/passports?stream=pv-recovery&instance="+truckB, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("truck B status = %d body=%s", rec.Code, rec.Body.String())
	}
	var empty InstancePassportsView
	if err := json.Unmarshal(rec.Body.Bytes(), &empty); err != nil {
		t.Fatal(err)
	}
	if len(empty.Passports) != 0 {
		t.Fatalf("truck B = %#v", empty.Passports)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/passports?stream=pv-recovery", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing instance = %d, want 400", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/passports?stream=pv-recovery&instance=missing-truck", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing instance = %d, want 404", rec.Code)
	}
}

func TestHandlePassportsNilStoreReturnsEmpty(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	truckA := commitTruckArrive(t, c)
	h := &API{
		DomainLoader: loader,
		Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
			return adminOp(), true
		},
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/api/org/passports?stream=pv-recovery&instance="+truckA, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var got InstancePassportsView
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Passports == nil {
		t.Fatal("want empty slice, got nil")
	}
	if len(got.Passports) != 0 {
		t.Fatalf("got = %#v", got.Passports)
	}
}

func TestHandlePassportsValidationAndErrors(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	truckA := commitTruckArrive(t, c)

	t.Run("method not allowed", func(t *testing.T) {
		h := &API{DomainLoader: loader, Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
			return adminOp(), true
		}}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/org/passports?stream=pv-recovery&instance="+truckA, nil))
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("status = %d, want 405", rec.Code)
		}
	})

	t.Run("not configured", func(t *testing.T) {
		for _, mut := range []func(*API){
			func(h *API) { h.Gate = nil },
			func(h *API) { h.DomainLoader = nil },
		} {
			h := &API{
				DomainLoader: loader,
				Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
					return adminOp(), true
				},
			}
			mut(h)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/org/passports?stream=pv-recovery&instance="+truckA, nil))
			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("status = %d, want 500", rec.Code)
			}
		}
	})

	t.Run("empty org", func(t *testing.T) {
		h := &API{
			DomainLoader: loader,
			Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
				op := adminOp()
				op.Org = ""
				return op, true
			},
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/org/passports?stream=pv-recovery&instance="+truckA, nil))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403", rec.Code)
		}
	})

	t.Run("missing stream", func(t *testing.T) {
		h := &API{
			DomainLoader: loader,
			Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
				return adminOp(), true
			},
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/org/passports?instance="+truckA, nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
	})

	t.Run("blank instance", func(t *testing.T) {
		h := &API{
			DomainLoader: loader,
			Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
				return adminOp(), true
			},
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/org/passports?stream=pv-recovery&instance=%20", nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
	})

	t.Run("domain load failure", func(t *testing.T) {
		h := &API{
			DomainLoader: &DomainLoader{
				Domains: getErrDomainStore{err: errors.New("boom")},
				Configs: loader.Configs,
			},
			Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
				return adminOp(), true
			},
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/org/passports?stream=pv-recovery&instance="+truckA, nil))
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d body=%s, want 500", rec.Code, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), "failed to resolve instance") {
			t.Fatalf("body = %q", rec.Body.String())
		}
	})

	t.Run("head ok", func(t *testing.T) {
		h := &API{
			DomainLoader: loader,
			Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
				return adminOp(), true
			},
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, "/api/org/passports?stream=pv-recovery&instance="+truckA, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if rec.Body.Len() != 0 {
			t.Fatalf("HEAD body = %q", rec.Body.String())
		}
	})

	t.Run("gate denied", func(t *testing.T) {
		h := &API{
			DomainLoader: loader,
			Gate: func(w http.ResponseWriter, _ *http.Request) (OperatorIdentity, bool) {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return OperatorIdentity{}, false
			},
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/org/passports?stream=pv-recovery&instance="+truckA, nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
	})

	t.Run("unknown stream", func(t *testing.T) {
		h := &API{
			DomainLoader: loader,
			Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
				return adminOp(), true
			},
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/org/passports?stream=missing&instance="+truckA, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})

	t.Run("domain get fails after ensure", func(t *testing.T) {
		h := &API{
			DomainLoader: &DomainLoader{
				Domains: &nthGetDomainStore{DomainStore: c.Domains, failAt: 2, err: errors.New("boom")},
				Configs: loader.Configs,
			},
			Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
				return adminOp(), true
			},
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/org/passports?stream=pv-recovery&instance="+truckA, nil))
		if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "failed to load passports") {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
	})

	t.Run("domain missing after ensure", func(t *testing.T) {
		h := &API{
			DomainLoader: &DomainLoader{
				Domains: &nthGetDomainStore{DomainStore: c.Domains, failAt: 2, err: ErrNotFound},
				Configs: loader.Configs,
			},
			Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
				return adminOp(), true
			},
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/org/passports?stream=pv-recovery&instance="+truckA, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d body=%s, want 200 with empty domain", rec.Code, rec.Body.String())
		}
	})

	t.Run("collect passports failure", func(t *testing.T) {
		c.DPPs = NewMemoryDPPStore()
		loadA, _ := seedFullyProcessedLoad(t, c)
		domain, err := c.Domains.GetOpen(t.Context(), FeragameScope())
		if err != nil {
			t.Fatal(err)
		}
		truck, _ := domain.Kind("lot")[loadA]["truckId"].(string)
		if truck == "" {
			t.Fatal("expected truckId")
		}
		if _, err := c.Commit(t.Context(), FeragameScope(), adminOp(), CommitRequest{
			TaskPath:         "lot_processing/lock",
			JobInstanceID:    loadA,
			Value:            map[string]any{"ack": true},
			StreamInstanceID: truck,
		}); err != nil {
			t.Fatal(err)
		}
		h := &API{
			DomainLoader: loader,
			DPPs:         getErrDPPStore{err: errors.New("dpp boom")},
			Gate: func(http.ResponseWriter, *http.Request) (OperatorIdentity, bool) {
				return adminOp(), true
			},
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/org/passports?stream=pv-recovery&instance="+truck, nil))
		if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "failed to load passports") {
			t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
		}
	})
}

type getErrDomainStore struct {
	DomainStore
	err error
}

func (s getErrDomainStore) GetOpen(context.Context, Scope) (Domain, error) {
	return EmptyDomain(), s.err
}

type nthGetDomainStore struct {
	DomainStore
	n      int
	failAt int
	err    error
}

func (s *nthGetDomainStore) GetOpen(ctx context.Context, scope Scope) (Domain, error) {
	s.n++
	if s.n == s.failAt {
		return EmptyDomain(), s.err
	}
	return s.DomainStore.GetOpen(ctx, scope)
}

type getErrDPPStore struct {
	err error
}

func (s getErrDPPStore) Get(context.Context, Scope, string) (DPPRecord, error) {
	return DPPRecord{}, s.err
}

func (getErrDPPStore) GetByIdentity(context.Context, string, string, string) (DPPRecord, error) {
	return DPPRecord{}, ErrNotFound
}

func (getErrDPPStore) Create(context.Context, DPPRecord) error { return nil }

func (getErrDPPStore) DeleteByOrg(context.Context, string) error { return nil }
