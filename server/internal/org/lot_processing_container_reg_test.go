package org

import (
	"strings"
	"testing"
)

func commitMarkProgressAllDone(t *testing.T, c *TaskCommitter, lotID, loadID string) {
	t.Helper()
	_ = commitMarkProgress(t, c, lotID, map[string]any{
		loadID + ".1": "done",
		loadID + ".2": "done",
	})
}

func containerRegValue(material string, weight float64, incomplete ...bool) map[string]any {
	v := map[string]any{
		"material": material,
		"weight":   weight,
	}
	if len(incomplete) > 0 && incomplete[0] {
		v["incomplete"] = true
	}
	return v
}

func commitContainerReg(t *testing.T, c *TaskCommitter, lotID string, value map[string]any) CommitResult {
	t.Helper()
	op := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"logistic"}}
	result, err := c.Commit(t.Context(), FeragameScope(), op, CommitRequest{
		TaskPath:      "lot_processing/containerReg",
		JobInstanceID: lotID,
		Value:         value,
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func seedSecondSULoad(t *testing.T, c *TaskCommitter) string {
	t.Helper()
	truckID := commitTruckArrive(t, c)
	val := registerLotValue()
	val["client"] = "DA"
	val["palletCount"] = 1.0
	val["truckWeightAfter"] = 650.0
	result := commitLotRegister(t, c, truckID, val)
	for id, facts := range result.Domain.Kind("lot") {
		if facts["client"] == "DA" {
			return id
		}
	}
	return firstLoadID(result.Domain)
}

func TestContainerRegTodoOnOpenLotWithoutMarkProgress(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	_, lotID := seedLotReadyAfterWeigh(t, c)
	domain := mustDomain(t, c)

	cfg := mustActiveConfig(t, c)
	wl := projectWorklistUnfiltered(cfg, domain, OperatorIdentity{UserID: "log", Org: "feragame", Roles: []string{"logistic"}})
	inst, ok := worklistInstance(worklistMustJob(t, wl, "lot_processing"), lotID)
	if !ok {
		t.Fatal("missing lot_processing")
	}
	if inst.Tasks["containerReg"] != TaskStatusTodo {
		t.Fatalf("containerReg = %q, want todo on open lot", inst.Tasks["containerReg"])
	}
}

func TestCommitContainerRegMintsContainersLeavesLotOpen(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	loadID, lotID := seedLotReadyAfterWeigh(t, c)
	result := commitContainerReg(t, c, lotID, containerRegValue("polvereDiVetro", 80.0))
	if result.Domain.Kind("lot")[loadID]["status"] != "open" {
		t.Fatalf("lot status = %#v, want open", result.Domain.Kind("lot")[loadID])
	}
	if len(result.Domain.Kind("container")) == 0 {
		t.Fatal("expected containers")
	}
	for id, facts := range result.Domain.Kind("container") {
		if facts["material"] != "polvereDiVetro" {
			t.Fatalf("container %s material = %#v, want catalog key polvereDiVetro", id, facts["material"])
		}
	}
	last := result.Domain.Submissions[len(result.Domain.Submissions)-1]
	if last.TaskID != "containerReg" || last.JobInstanceID != lotID {
		t.Fatalf("submission = %#v", last)
	}
}

func TestContainerRegManySubmitSameOpenLot(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	loadID, lotID := seedLotReadyAfterWeigh(t, c)
	_ = commitContainerReg(t, c, lotID, containerRegValue("polvereDiVetro", 40.0))
	second := commitContainerReg(t, c, lotID, containerRegValue("plastica", 20.0))
	var n int
	for _, s := range second.Domain.Submissions {
		if s.JobID == "lot_processing" && s.TaskID == "containerReg" && s.JobInstanceID == lotID {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("containerReg submissions = %d, want 2", n)
	}
	if second.Domain.Kind("lot")[loadID]["status"] != "open" {
		t.Fatalf("lot must stay open across many containerReg: %#v", second.Domain.Kind("lot")[loadID])
	}
}

func TestContainerRegIncompleteContinuationPrefill(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	_, lotID := seedLotReadyAfterWeigh(t, c)
	first := commitContainerReg(t, c, lotID, containerRegValue("polvereDiVetro", 50.0, true))
	var contID string
	for id, facts := range first.Domain.Kind("container") {
		if facts["incomplete"] == true {
			if facts["material"] != "polvereDiVetro" {
				t.Fatalf("incomplete container material = %#v, want catalog key polvereDiVetro", facts["material"])
			}
			if facts["binWeight"] != 50.0 || facts["weight"] != 50.0 {
				t.Fatalf("incomplete first hop facts = %#v, want weight=binWeight=50", facts)
			}
			contID = id
			break
		}
	}
	if contID == "" {
		t.Fatal("expected incomplete container")
	}
	op := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"logistic"}}
	bundle, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), op, "lot_processing", "containerReg", lotID)
	if err != nil {
		t.Fatal(err)
	}
	rule, ok := bundle.Derived["continuesContainerId"]
	if !ok || rule.Expr == "" {
		t.Fatalf("derived continuesContainerId = %#v", bundle.Derived)
	}
	priorBinRule, ok := bundle.Derived["priorBinWeight"]
	if !ok || priorBinRule.Expr == "" {
		t.Fatalf("derived priorBinWeight = %#v", bundle.Derived)
	}
	var priorChrome ChromeRule
	var foundPrior bool
	for _, ch := range bundle.Chrome {
		if ch.ID == "priorWeight" && ch.HideIfNull {
			priorChrome = ch
			foundPrior = true
			break
		}
	}
	if !foundPrior {
		t.Fatalf("chrome priorWeight hideIfNull missing: %#v", bundle.Chrome)
	}

	cfg := mustActiveConfig(t, c)
	base := newExprDomain(first.Domain, cfg.Catalogs, "").bindings(lotID, nil)
	dataBindings := mergeBindings(base, ExprBindings{
		"data": map[string]any{"material": "polvereDiVetro"},
	})
	gotID, err := evaluateExpr(rule.Expr, map[string]any{}, dataBindings)
	if err != nil {
		t.Fatal(err)
	}
	if gotID != contID {
		t.Fatalf("continuesContainerId by key = %#v, want %q", gotID, contID)
	}
	priorData := mergeBindings(base, ExprBindings{
		"data": map[string]any{
			"material":             "polvereDiVetro",
			"continuesContainerId": contID,
		},
	})
	gotPriorBin, err := evaluateExpr(priorBinRule.Expr, map[string]any{}, priorData)
	if err != nil {
		t.Fatal(err)
	}
	if gotPriorBin != 50.0 {
		t.Fatalf("priorBinWeight by key = %#v, want 50", gotPriorBin)
	}
	gotWeight, err := evaluateExpr(priorChrome.Expr, map[string]any{
		"material":             "polvereDiVetro",
		"continuesContainerId": contID,
		"priorBinWeight":       50.0,
	}, base)
	if err != nil {
		t.Fatal(err)
	}
	if gotWeight != 50.0 {
		t.Fatalf("priorWeight by key = %#v, want 50", gotWeight)
	}

	continued := commitContainerReg(t, c, lotID, map[string]any{
		"material":             "polvereDiVetro",
		"weight":               120.0,
		"continuesContainerId": contID,
	})
	prior := continued.Domain.Kind("container")[contID]
	if prior["incomplete"] != false {
		t.Fatalf("prior incomplete = %#v, want false (superseded)", prior["incomplete"])
	}
	var foundNew bool
	for id, facts := range continued.Domain.Kind("container") {
		if id == contID {
			continue
		}
		if facts["weight"] == 70.0 && facts["binWeight"] == 120.0 && facts["secondarySourceLotId"] == lotID {
			if facts["material"] != "polvereDiVetro" {
				t.Fatalf("continuation material = %#v, want catalog key polvereDiVetro", facts["material"])
			}
			foundNew = true
			break
		}
	}
	if !foundNew {
		t.Fatalf("expected continuation mint weight 70 binWeight 120 with secondarySourceLotId: %#v", continued.Domain.Kind("container"))
	}
}

func commitContainerRegErr(t *testing.T, c *TaskCommitter, lotID string, value map[string]any) error {
	t.Helper()
	op := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"logistic"}}
	_, err := c.Commit(t.Context(), FeragameScope(), op, CommitRequest{
		TaskPath:      "lot_processing/containerReg",
		JobInstanceID: lotID,
		Value:         value,
	})
	return err
}

func TestContainerRegRejectsWeightAtOrBelowPriorBinWeight(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	_, lotID := seedLotReadyAfterWeigh(t, c)
	first := commitContainerReg(t, c, lotID, containerRegValue("polvereDiVetro", 199.0, true))
	var contID string
	containersBefore := len(first.Domain.Kind("container"))
	for id, facts := range first.Domain.Kind("container") {
		if facts["incomplete"] == true {
			contID = id
			break
		}
	}
	if contID == "" {
		t.Fatal("expected incomplete container")
	}

	for _, entered := range []float64{1.0, 199.0} {
		err := commitContainerRegErr(t, c, lotID, map[string]any{
			"material":             "polvereDiVetro",
			"weight":               entered,
			"continuesContainerId": contID,
		})
		var ce *CommitError
		if err == nil || !asCommitError(err, &ce) || ce.Kind != "prep" {
			t.Fatalf("entered %#v: err = %v, want prep CommitError", entered, err)
		}
		if !strings.Contains(ce.Message, "maggiore del peso precedente") {
			t.Fatalf("entered %#v: message = %q, want prior-weight guard", entered, ce.Message)
		}
		domain := mustDomain(t, c)
		if len(domain.Kind("container")) != containersBefore {
			t.Fatalf("entered %#v: Domain containers = %d, want unchanged %d", entered, len(domain.Kind("container")), containersBefore)
		}
		if domain.Kind("container")[contID]["incomplete"] != true {
			t.Fatalf("entered %#v: prior must stay incomplete: %#v", entered, domain.Kind("container")[contID])
		}
	}
}

func TestContainerRegAcceptsWeightAbovePriorBinWeight(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	_, lotID := seedLotReadyAfterWeigh(t, c)
	first := commitContainerReg(t, c, lotID, containerRegValue("polvereDiVetro", 199.0, true))
	var contID string
	for id, facts := range first.Domain.Kind("container") {
		if facts["incomplete"] == true {
			contID = id
			break
		}
	}
	continued := commitContainerReg(t, c, lotID, map[string]any{
		"material":             "polvereDiVetro",
		"weight":               200.0,
		"continuesContainerId": contID,
	})
	if continued.Domain.Kind("container")[contID]["incomplete"] != false {
		t.Fatalf("prior incomplete = %#v", continued.Domain.Kind("container")[contID])
	}
	var found bool
	for id, facts := range continued.Domain.Kind("container") {
		if id == contID {
			continue
		}
		if facts["weight"] == 1.0 && facts["binWeight"] == 200.0 {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected booked delta 1 / binWeight 200: %#v", continued.Domain.Kind("container"))
	}
}

func TestContainerRegChainedIncompleteKeepsCumulativeBinWeight(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	_, lotID := seedLotReadyAfterWeigh(t, c)
	first := commitContainerReg(t, c, lotID, containerRegValue("polvereDiVetro", 199.0, true))
	var firstID string
	for id, facts := range first.Domain.Kind("container") {
		if facts["incomplete"] == true {
			firstID = id
			break
		}
	}
	second := commitContainerReg(t, c, lotID, map[string]any{
		"material":             "polvereDiVetro",
		"weight":               250.0,
		"incomplete":           true,
		"continuesContainerId": firstID,
	})
	var secondID string
	for id, facts := range second.Domain.Kind("container") {
		if id == firstID {
			continue
		}
		if facts["incomplete"] == true {
			if facts["weight"] != 51.0 || facts["binWeight"] != 250.0 {
				t.Fatalf("second hop facts = %#v, want weight=51 binWeight=250", facts)
			}
			secondID = id
			break
		}
	}
	if secondID == "" {
		t.Fatal("expected second incomplete container")
	}
	if second.Domain.Kind("container")[firstID]["incomplete"] != false {
		t.Fatalf("first hop must be superseded: %#v", second.Domain.Kind("container")[firstID])
	}

	op := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"logistic"}}
	bundle, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), op, "lot_processing", "containerReg", lotID)
	if err != nil {
		t.Fatal(err)
	}
	cfg := mustActiveConfig(t, c)
	base := newExprDomain(second.Domain, cfg.Catalogs, "").bindings(lotID, nil)
	priorData := mergeBindings(base, ExprBindings{
		"data": map[string]any{
			"material":             "polvereDiVetro",
			"continuesContainerId": secondID,
		},
	})
	gotPriorBin, err := evaluateExpr(bundle.Derived["priorBinWeight"].Expr, map[string]any{}, priorData)
	if err != nil {
		t.Fatal(err)
	}
	if gotPriorBin != 250.0 {
		t.Fatalf("priorBinWeight after chain = %#v, want 250 (not delta 51)", gotPriorBin)
	}
	var priorChrome ChromeRule
	for _, ch := range bundle.Chrome {
		if ch.ID == "priorWeight" {
			priorChrome = ch
			break
		}
	}
	gotChrome, err := evaluateExpr(priorChrome.Expr, map[string]any{
		"material":             "polvereDiVetro",
		"continuesContainerId": secondID,
		"priorBinWeight":       250.0,
	}, base)
	if err != nil {
		t.Fatal(err)
	}
	if gotChrome != 250.0 {
		t.Fatalf("priorWeight chrome after chain = %#v, want 250", gotChrome)
	}

	err = commitContainerRegErr(t, c, lotID, map[string]any{
		"material":             "polvereDiVetro",
		"weight":               250.0,
		"continuesContainerId": secondID,
	})
	var ce *CommitError
	if err == nil || !asCommitError(err, &ce) || ce.Kind != "prep" {
		t.Fatalf("equal to chained cumulative must reject: %v", err)
	}
}

func TestContainerRegRejectsSecondIncompleteWithoutContinuing(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	_, lotID := seedLotReadyAfterWeigh(t, c)
	first := commitContainerReg(t, c, lotID, containerRegValue("polvereDiVetro", 50.0, true))
	containersBefore := len(first.Domain.Kind("container"))
	err := commitContainerRegErr(t, c, lotID, map[string]any{
		"material":   "polvereDiVetro",
		"weight":     80.0,
		"incomplete": true,
	})
	var ce *CommitError
	if err == nil || !asCommitError(err, &ce) || ce.Kind != "prep" {
		t.Fatalf("err = %v, want prep CommitError", err)
	}
	if !strings.Contains(ce.Message, "contenitore incompleto") {
		t.Fatalf("message = %q, want uniqueness guard", ce.Message)
	}
	domain := mustDomain(t, c)
	if len(domain.Kind("container")) != containersBefore {
		t.Fatalf("Domain containers = %d, want unchanged %d", len(domain.Kind("container")), containersBefore)
	}
}

func TestContainerRegChainBooksDeltaOfBinReading(t *testing.T) {
	c, _, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	_, lotID := seedLotReadyAfterWeigh(t, c)
	op := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"logistic"}}
	cfg := mustActiveConfig(t, c)
	bundle, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), op, "lot_processing", "containerReg", lotID)
	if err != nil {
		t.Fatal(err)
	}
	var priorExpr string
	for _, ch := range bundle.Chrome {
		if ch.ID == "priorWeight" {
			priorExpr = ch.Expr
		}
	}

	incompleteID := func(d Domain) string {
		for id, facts := range d.Kind("container") {
			if facts["incomplete"] == true {
				return id
			}
		}
		t.Fatal("expected an incomplete container")
		return ""
	}
	continueBin := func(d Domain, reading float64, incomplete bool) CommitResult {
		v := map[string]any{"material": "polvereDiVetro", "weight": reading, "continuesContainerId": incompleteID(d)}
		if incomplete {
			v["incomplete"] = true
		}
		return commitContainerReg(t, c, lotID, v)
	}

	first := commitContainerReg(t, c, lotID, containerRegValue("polvereDiVetro", 50.0, true))
	second := continueBin(first.Domain, 120.0, true)
	// Chrome reads draft $.priorBinWeight (derived peer), not a Domain sift.
	shown, err := evaluateExpr(priorExpr, map[string]any{
		"material":       "polvereDiVetro",
		"priorBinWeight": 120.0,
	}, newExprDomain(second.Domain, cfg.Catalogs, "").bindings(lotID, nil))
	if err != nil {
		t.Fatal(err)
	}
	if shown != 120.0 {
		t.Fatalf("priorWeight = %#v, want bin reading 120", shown)
	}
	third := continueBin(second.Domain, 200.0, false)

	var booked []float64
	for _, facts := range third.Domain.Kind("container") {
		booked = append(booked, facts["weight"].(float64))
	}
	var total float64
	for _, w := range booked {
		total += w
	}
	if len(booked) != 3 || total != 200.0 {
		t.Fatalf("booked weights = %v (sum %v), want three summing to the final bin reading 200", booked, total)
	}
}

// Without binWeight, prior chrome / exclusiveMinimum must not fall back to booked weight.
func TestContainerRegContinuationOmitsPriorWhenBinWeightAbsent(t *testing.T) {
	c, domains, loader := testTaskCommitter(t, AllowAllAuthorizer{})
	_, lotID := seedLotReadyAfterWeigh(t, c)
	op := OperatorIdentity{UserID: "ada", Org: "feragame", Roles: []string{"logistic"}}
	cfg := mustActiveConfig(t, c)
	bundle, err := loader.LoadTaskBundle(t.Context(), FeragameScope(), op, "lot_processing", "containerReg", lotID)
	if err != nil {
		t.Fatal(err)
	}
	priorBinRule, ok := bundle.Derived["priorBinWeight"]
	if !ok || priorBinRule.Expr == "" {
		t.Fatalf("derived priorBinWeight = %#v", bundle.Derived)
	}
	var priorExpr string
	for _, ch := range bundle.Chrome {
		if ch.ID == "priorWeight" {
			priorExpr = ch.Expr
		}
	}

	first := commitContainerReg(t, c, lotID, containerRegValue("polvereDiVetro", 50.0, true))
	var firstID string
	for id, facts := range first.Domain.Kind("container") {
		if facts["incomplete"] == true {
			firstID = id
			break
		}
	}
	if firstID == "" {
		t.Fatal("expected incomplete container")
	}
	second := commitContainerReg(t, c, lotID, map[string]any{
		"material":             "polvereDiVetro",
		"weight":               120.0,
		"incomplete":           true,
		"continuesContainerId": firstID,
	})
	var priorID string
	for id, facts := range second.Domain.Kind("container") {
		if facts["incomplete"] == true {
			priorID = id
			break
		}
	}
	if priorID == "" {
		t.Fatal("expected incomplete continuation")
	}
	if second.Domain.Kind("container")[priorID]["weight"] != 70.0 {
		t.Fatalf("prior booked weight = %#v, want 70", second.Domain.Kind("container")[priorID]["weight"])
	}

	open, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	delete(open.Kind("container")[priorID], "binWeight")
	if err := domains.Put(t.Context(), FeragameScope(), open); err != nil {
		t.Fatal(err)
	}
	stripped, err := domains.GetOpen(t.Context(), FeragameScope())
	if err != nil {
		t.Fatal(err)
	}
	if _, has := stripped.Kind("container")[priorID]["binWeight"]; has {
		t.Fatal("binWeight still present after strip")
	}

	base := newExprDomain(stripped, cfg.Catalogs, "").bindings(lotID, nil)
	priorData := mergeBindings(base, ExprBindings{
		"data": map[string]any{
			"material":             "polvereDiVetro",
			"continuesContainerId": priorID,
		},
	})
	gotPriorBin, err := evaluateExpr(priorBinRule.Expr, map[string]any{}, priorData)
	if err != nil {
		t.Fatal(err)
	}
	if gotPriorBin != 0.0 {
		t.Fatalf("priorBinWeight = %#v, want 0 when binWeight absent (no booked-weight fallback)", gotPriorBin)
	}
	shown, err := evaluateExpr(priorExpr, map[string]any{
		"material":             "polvereDiVetro",
		"continuesContainerId": priorID,
		"priorBinWeight":       0.0,
	}, base)
	if err != nil {
		t.Fatal(err)
	}
	if shown != nil {
		t.Fatalf("priorWeight chrome = %#v, want null when priorBinWeight is 0", shown)
	}

	continued := commitContainerReg(t, c, lotID, map[string]any{
		"material":             "polvereDiVetro",
		"weight":               200.0,
		"continuesContainerId": priorID,
	})
	var found bool
	for id, facts := range continued.Domain.Kind("container") {
		if id == priorID || id == firstID {
			continue
		}
		// No binWeight → no delta; bind books the entered reading as weight.
		if facts["weight"] == 200.0 {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected continuation to book entered 200 without weight fallback: %#v", continued.Domain.Kind("container"))
	}
}

func TestContainerRegThenCloseLotPath(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	loadID, lotID := seedLotReadyAfterWeigh(t, c)
	commitMarkProgressAllDone(t, c, lotID, loadID)
	_ = commitContainerReg(t, c, lotID, containerRegValue("polvereDiVetro", 120.0))
	_ = commitContainerReg(t, c, lotID, containerRegValue("plastica", 40.0))
	closed := commitCloseLot(t, c, lotID)
	if closed.Domain.Kind("lot")[loadID]["status"] != "fullyProcessed" {
		t.Fatalf("after closeLot = %#v", closed.Domain.Kind("lot")[loadID])
	}
	var sawMark, sawReg, sawClose bool
	for _, s := range closed.Domain.Submissions {
		if s.JobID != "lot_processing" {
			continue
		}
		switch s.TaskID {
		case "markProgress":
			sawMark = true
		case "containerReg":
			sawReg = true
		case "closeLot":
			sawClose = true
		}
	}
	if !sawMark || !sawReg || !sawClose {
		t.Fatalf("submissions missing mark/reg/close: mark=%v reg=%v close=%v", sawMark, sawReg, sawClose)
	}
}

func loadEnumIDs(t *testing.T, bundle *TaskFormBundle, property string) []string {
	t.Helper()
	props, _ := bundle.Schema["properties"].(map[string]any)
	prop, _ := props[property].(map[string]any)
	raw, ok := prop["enum"]
	if !ok {
		t.Fatalf("%s enum missing: %#v", property, prop)
	}
	switch ids := raw.(type) {
	case []string:
		return ids
	case []any:
		out := make([]string, 0, len(ids))
		for _, v := range ids {
			s, _ := v.(string)
			out = append(out, s)
		}
		return out
	default:
		t.Fatalf("%s enum type = %T", property, raw)
		return nil
	}
}

func TestSecondLotRequiresCloseThenStart(t *testing.T) {
	c, _, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	loadA, lotID := seedLotReadyAfterWeigh(t, c)
	loadB := seedSecondSULoad(t, c)

	commitMarkProgressAllDone(t, c, lotID, loadA)
	_ = commitContainerReg(t, c, lotID, containerRegValue("polvereDiVetro", 10.0))
	_ = commitCloseLot(t, c, lotID)

	started := commitFirstWeigh(t, c, loadB)
	if started.Domain.Kind("lot")[loadB]["status"] != "open" {
		t.Fatalf("second first weigh = %#v", started.Domain.Kind("lot")[loadB])
	}
	if started.Domain.Kind("lot")[loadA]["status"] != "fullyProcessed" {
		t.Fatalf("first lot = %#v", started.Domain.Kind("lot")[loadA])
	}
}
