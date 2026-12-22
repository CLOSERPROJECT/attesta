package org

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFixtureIncludesLockedQrRules(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.QR == nil || len(cfg.QR.Rules) != 1 {
		t.Fatalf("qr.rules = %#v", cfg.QR)
	}
	rule := cfg.QR.Rules[0]
	if rule.ID != "lot-pallet-weigh" {
		t.Fatalf("rule id = %q", rule.ID)
	}
	if rule.Match.JobID != "lot_processing" || rule.Match.TaskID != "weigh" {
		t.Fatalf("match = %#v", rule.Match)
	}
	if rule.Seed["palletId"] == "" {
		t.Fatalf("seed = %#v", rule.Seed)
	}
	if rule.Messages.OnZero == "" || rule.Messages.OnMany == "" || rule.Messages.OnIneligible == "" {
		t.Fatalf("messages = %#v", rule.Messages)
	}
}

func TestResolveQROneCandidateSeedsPalletID(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID, loadID, _ := commitIntakeThroughLotsClosed(t, c)
	_ = commitFirstWeigh(t, c, loadID) // weighs .1; scan remaining unweighed .2
	cfg := mustActiveConfig(t, c)
	domain := mustDomain(t, c)
	op := OperatorIdentity{UserID: "log", Org: "feragame", Roles: []string{"logistic"}}
	palletID := loadID + ".2"

	got := ResolveQR(cfg, domain, op, "https://plant.example/app?entityId="+palletID)
	if got.Error != nil {
		t.Fatalf("error = %#v", got.Error)
	}
	if got.Navigate == nil {
		t.Fatal("expected navigate")
	}
	if got.Navigate.JobID != "lot_processing" || got.Navigate.JobInstanceID != loadID ||
		got.Navigate.TaskID != "weigh" {
		t.Fatalf("navigate = %#v", got.Navigate)
	}
	if got.Navigate.StreamInstanceID != truckID {
		t.Fatalf("streamInstanceId = %q, want truck %q", got.Navigate.StreamInstanceID, truckID)
	}
	if got.Seed["palletId"] != palletID {
		t.Fatalf("seed = %#v", got.Seed)
	}
}

func TestResolveQRReturnsStreamInstanceWithinStreamAndColdScan(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID, loadID, _ := commitIntakeThroughLotsClosed(t, c)
	_ = commitFirstWeigh(t, c, loadID) // weighs .1; scan remaining unweighed .2
	cfg := mustActiveConfig(t, c)
	domain := mustDomain(t, c)
	op := OperatorIdentity{UserID: "log", Org: "feragame", Roles: []string{"logistic"}}
	palletID := loadID + ".2"

	t.Run("within_stream_bare_id", func(t *testing.T) {
		got := ResolveQR(cfg, domain, op, palletID)
		if got.Error != nil || got.Navigate == nil {
			t.Fatalf("got = %#v", got)
		}
		if got.Navigate.StreamInstanceID != truckID {
			t.Fatalf("streamInstanceId = %q, want %q", got.Navigate.StreamInstanceID, truckID)
		}
	})

	t.Run("cold_scan_url_no_current_instance", func(t *testing.T) {
		// Server resolve has no current-instance input; cold scan just returns the candidate's truck.
		got := ResolveQR(cfg, domain, op, "https://plant.example/app?entityId="+palletID)
		if got.Error != nil || got.Navigate == nil {
			t.Fatalf("got = %#v", got)
		}
		if got.Navigate.StreamInstanceID != truckID {
			t.Fatalf("streamInstanceId = %q, want %q", got.Navigate.StreamInstanceID, truckID)
		}
	})
}

func TestResolveQRCrossTruckReturnsOtherStreamInstance(t *testing.T) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		t.Fatal(err)
	}
	op := OperatorIdentity{UserID: "log", Org: "feragame", Roles: []string{"logistic"}}

	domain := EmptyDomain()
	domain.Entities = map[string]EntityMap{
		"truck": {
			"T-A": {"truckWeight": 1000.0},
			"T-B": {"truckWeight": 1100.0},
		},
		"lot": {
			"L-A1": {"truckId": "T-A", "status": "registered", "client": "A"},
			"L-B1": {"truckId": "T-B", "status": "open", "client": "B"},
		},
		"pallet": {
			"L-B1.1": {"lotId": "L-B1"},
		},
	}
	domain.JobInstances = []JobInstance{
		{JobID: "intake", ID: "T-A", Label: "T-A"},
		{JobID: "intake", ID: "T-B", Label: "T-B"},
		{JobID: "lot_processing", ID: "L-B1", Label: "Lotto L-B1"},
	}
	domain.Submissions = []Submission{
		sub("lot_processing", "weigh", "L-B1"),
	}

	// Filtered to T-A must not surface truck B's weigh; unfiltered resolve still finds it.
	wlA := ProjectWorklist(cfg, domain, op, "T-A")
	if lp, ok := worklistJobByID(wlA, "lot_processing"); ok {
		for _, inst := range lp.Instances {
			if inst.ID == "L-B1" {
				t.Fatal("filtered T-A Worklist must not include L-B1")
			}
		}
	}

	got := ResolveQR(cfg, domain, op, "L-B1.1")
	if got.Error != nil || got.Navigate == nil {
		t.Fatalf("got = %#v", got)
	}
	if got.Navigate.JobID != "lot_processing" || got.Navigate.JobInstanceID != "L-B1" ||
		got.Navigate.TaskID != "weigh" {
		t.Fatalf("navigate = %#v", got.Navigate)
	}
	if got.Navigate.StreamInstanceID != "T-B" {
		t.Fatalf("streamInstanceId = %q, want T-B (other truck)", got.Navigate.StreamInstanceID)
	}
	if got.Seed["palletId"] != "L-B1.1" {
		t.Fatalf("seed = %#v", got.Seed)
	}
}

func TestResolveQRIneligibleWhenPalletMissingOrWeighed(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	_, loadID, _ := commitIntakeThroughLotsClosed(t, c)
	_ = commitFirstWeigh(t, c, loadID) // weighs .1
	cfg := mustActiveConfig(t, c)
	domain := mustDomain(t, c)
	op := OperatorIdentity{UserID: "log", Org: "feragame", Roles: []string{"logistic"}}

	missing := ResolveQR(cfg, domain, op, "missing-pallet")
	if missing.Error == nil || missing.Error.Code != "ineligible" {
		t.Fatalf("missing = %#v", missing)
	}
	if missing.Error.Message != cfg.QR.Rules[0].Messages.OnIneligible {
		t.Fatalf("missing message = %q", missing.Error.Message)
	}

	weighed := ResolveQR(cfg, domain, op, loadID+".1")
	if weighed.Error == nil || weighed.Error.Code != "ineligible" {
		t.Fatalf("weighed = %#v", weighed)
	}
}

func TestResolveQRZeroWhenViewerCannotActOnWeigh(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	_, loadID, _ := commitIntakeThroughLotsClosed(t, c)
	_ = commitFirstWeigh(t, c, loadID)
	cfg := mustActiveConfig(t, c)
	domain := mustDomain(t, c)
	// administration is eligible on Domain but cannot Commit weigh (logistic role).
	op := OperatorIdentity{UserID: "admin", Org: "feragame", Roles: []string{"administration"}}

	got := ResolveQR(cfg, domain, op, loadID+".2")
	if got.Error == nil || got.Error.Code != "zero" {
		t.Fatalf("got = %#v", got)
	}
	if got.Error.Message != cfg.QR.Rules[0].Messages.OnZero {
		t.Fatalf("message = %q", got.Error.Message)
	}
}

func TestResolveQROpenLotIsSoleCandidate(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	_, load1, load2 := plantIntakeTwoLots(t, c)
	_ = commitFirstWeigh(t, c, load1)
	cfg := mustActiveConfig(t, c)
	domain := mustDomain(t, c)
	op := OperatorIdentity{UserID: "log", Org: "feragame", Roles: []string{"logistic"}}

	got := ResolveQR(cfg, domain, op, load1+".2")
	if got.Error != nil || got.Navigate == nil {
		t.Fatalf("got = %#v", got)
	}
	if got.Navigate.JobInstanceID != load1 {
		t.Fatalf("navigate = %#v, want open lot %s", got.Navigate, load1)
	}
	closedPallet := ResolveQR(cfg, domain, op, load2+".1")
	if closedPallet.Error == nil || closedPallet.Error.Code != "ineligible" {
		t.Fatalf("unopened lot pallet must be ineligible: %#v", closedPallet)
	}
}

func TestResolveQRIneligibleWhenLineBusy(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	_, load1, load2 := plantIntakeTwoLots(t, c)
	_ = commitFirstWeigh(t, c, load1) // opens load1 → line busy for load2
	cfg := mustActiveConfig(t, c)
	domain := mustDomain(t, c)
	op := OperatorIdentity{UserID: "log", Org: "feragame", Roles: []string{"logistic"}}

	got := ResolveQR(cfg, domain, op, load2+".1")
	if got.Error == nil || got.Error.Code != "ineligible" {
		t.Fatalf("not-yet-open lot while line busy: %#v", got)
	}
	msg := got.Error.Message
	if msg != cfg.QR.Rules[0].Messages.OnIneligible {
		t.Fatalf("message = %q, want authored onIneligible", msg)
	}
	if !strings.Contains(strings.ToLower(msg), "linea occupata") {
		t.Fatalf("message = %q, want line-busy wording", msg)
	}
}

func TestResolveQRProvisionalStartWhenLotNotYetOpen(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID, loadID, _ := commitIntakeThroughLotsClosed(t, c)
	cfg := mustActiveConfig(t, c)
	domain := mustDomain(t, c)
	op := OperatorIdentity{UserID: "log", Org: "feragame", Roles: []string{"logistic"}}
	palletID := loadID + ".1"

	// Unfiltered Worklist must already expose the seed-bound provisional todo.
	wl := ProjectWorklistAll(cfg, domain, op)
	lp, ok := worklistJobByID(wl, "lot_processing")
	if !ok {
		t.Fatal("lot_processing missing from Worklist")
	}
	found := false
	for _, p := range lp.ProvisionalStarts {
		if p.TaskID == "weigh" && p.Seed["lotId"] == loadID && p.StreamInstanceID == truckID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("Worklist provisionalStarts = %#v, want weigh seed lotId=%s stream=%s", lp.ProvisionalStarts, loadID, truckID)
	}
	if strings.TrimSpace(cfg.QR.Rules[0].Stream) != "" {
		t.Fatalf("Feragame QR stream hint = %q, want empty (Worklist carries stream)", cfg.QR.Rules[0].Stream)
	}

	got := ResolveQR(cfg, domain, op, palletID)
	if got.Error != nil || got.Navigate == nil {
		t.Fatalf("got = %#v", got)
	}
	if got.Navigate.JobInstanceID != "" {
		t.Fatalf("want provisional start, got %#v", got.Navigate)
	}
	if got.Navigate.JobID != "lot_processing" || got.Navigate.TaskID != "weigh" {
		t.Fatalf("navigate = %#v", got.Navigate)
	}
	if got.Navigate.StreamInstanceID != truckID {
		t.Fatalf("streamInstanceId = %q, want %q", got.Navigate.StreamInstanceID, truckID)
	}
	if got.Seed["palletId"] != palletID {
		t.Fatalf("seed = %#v", got.Seed)
	}
	if got.Navigate.SeedField != "lotId" {
		t.Fatalf("seedField = %q, want lotId", got.Navigate.SeedField)
	}
}

func TestResolveQRWhenSkipsEmptyEntityID(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	_, loadID, _ := commitIntakeThroughLotsClosed(t, c)
	_ = commitFirstWeigh(t, c, loadID)
	cfg := mustActiveConfig(t, c)
	domain := mustDomain(t, c)
	op := OperatorIdentity{UserID: "log", Org: "feragame", Roles: []string{"logistic"}}

	got := ResolveQR(cfg, domain, op, "https://plant.example/app")
	if got.Error == nil || got.Error.Code != "no-rule" {
		t.Fatalf("got = %#v", got)
	}
}

func TestHandleQrResolveHTTPOneAndErrors(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	truckID, loadID, _ := commitIntakeThroughLotsClosed(t, c)
	_ = commitFirstWeigh(t, c, loadID)
	h := &API{
		DomainLoader:  loader,
		TaskCommitter: c,
		Gate: func(w http.ResponseWriter, r *http.Request) (OperatorIdentity, bool) {
			return OperatorIdentity{UserID: "log", Org: "feragame", Roles: []string{"logistic"}}, true
		},
	}
	palletID := loadID + ".2"

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/org/qr-resolve?stream=pv-recovery",
		strings.NewReader(`{"raw":"https://plant.example/app?entityId=`+palletID+`"}`))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("ok status = %d body=%s", rec.Code, rec.Body.String())
	}
	var okWire QrResolveResult
	if err := json.Unmarshal(rec.Body.Bytes(), &okWire); err != nil {
		t.Fatal(err)
	}
	if okWire.Error != nil || okWire.Navigate == nil || okWire.Navigate.JobInstanceID != loadID {
		t.Fatalf("ok wire = %#v", okWire)
	}
	if okWire.Navigate.StreamInstanceID != truckID {
		t.Fatalf("streamInstanceId = %q, want %q", okWire.Navigate.StreamInstanceID, truckID)
	}
	if okWire.Seed["palletId"] != palletID {
		t.Fatalf("seed = %#v", okWire.Seed)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/api/org/qr-resolve?stream=pv-recovery",
		strings.NewReader(`{"raw":"missing-pallet"}`))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("ineligible status = %d body=%s", rec.Code, rec.Body.String())
	}
	var errWire QrResolveResult
	if err := json.Unmarshal(rec.Body.Bytes(), &errWire); err != nil {
		t.Fatal(err)
	}
	if errWire.Error == nil || errWire.Error.Code != "ineligible" || errWire.Error.Message == "" {
		t.Fatalf("err wire = %#v", errWire)
	}
}

func TestResolveQRSynthStartHonoursJobStartGate(t *testing.T) {
	job := func(id, taskID string) Job {
		return Job{Tasks: []TaskConfig{{"id": taskID, "roles": []any{"ops"}}}}
	}
	gated := job("check", "open")
	gated.StartsWhen = &StartsWhen{Task: StartsWhenRef{JobID: "intake", TaskID: "arrive"}}
	cfg := OrgConfig{
		Jobs: OrderedObject{
			Keys:   []string{"intake", "check"},
			Values: map[string]any{"intake": job("intake", "arrive"), "check": gated},
		},
		QR: &QrConfig{Rules: []QrRule{{
			ID:       "check",
			Match:    QrMatch{JobID: "check", TaskID: "open"},
			Messages: QrMessages{OnIneligible: "Not yet"},
		}}},
	}
	op := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}

	refused := ResolveQR(cfg, Domain{}, op, "x")
	if refused.Navigate != nil || refused.Error == nil || *refused.Error != (QrResolveError{Code: "ineligible", Message: "Not yet"}) {
		t.Fatalf("unmet startsWhen = %#v %#v", refused.Navigate, refused.Error)
	}

	met := ResolveQR(cfg, Domain{
		JobInstances: []JobInstance{{JobID: "intake", ID: "i1"}},
		Submissions:  []Submission{{JobID: "intake", TaskID: "arrive", JobInstanceID: "i1"}},
	}, op, "x")
	if met.Error != nil || met.Navigate == nil || met.Navigate.JobID != "check" || met.Navigate.TaskID != "open" {
		t.Fatalf("met startsWhen = %#v %#v", met.Navigate, met.Error)
	}
}

func TestResolveQRSynthStartHonoursAnchorSuppression(t *testing.T) {
	cfg := OrgConfig{
		Stream: &StreamConfig{Key: "synth", Instance: StreamInstance{Job: "intake"}},
		Jobs: OrderedObject{
			Keys:   []string{"intake"},
			Values: map[string]any{"intake": Job{Repeatable: true, Tasks: []TaskConfig{{"id": "arrive", "roles": []any{"ops"}}}}},
		},
		QR: &QrConfig{Rules: []QrRule{{
			ID:       "arrive",
			Match:    QrMatch{JobID: "intake", TaskID: "arrive"},
			Messages: QrMessages{OnIneligible: "Use Play"},
		}}},
	}
	domain := Domain{
		JobInstances: []JobInstance{{JobID: "intake", ID: "i1"}},
		Submissions:  []Submission{{JobID: "intake", TaskID: "arrive", JobInstanceID: "i1"}},
	}
	op := OperatorIdentity{UserID: "u", Org: "synth", Roles: []string{"ops"}}

	cold := ResolveQR(cfg, domain, op, "x")
	if cold.Error != nil || cold.Navigate == nil || cold.Navigate.StreamInstanceID != "" {
		t.Fatalf("no stream value = %#v %#v", cold.Navigate, cold.Error)
	}

	cfg.QR.Rules[0].Stream = `"i1"`
	inside := ResolveQR(cfg, domain, op, "x")
	if inside.Navigate != nil || inside.Error == nil || *inside.Error != (QrResolveError{Code: "ineligible", Message: "Use Play"}) {
		t.Fatalf("anchor start inside an instance = %#v %#v", inside.Navigate, inside.Error)
	}
}
