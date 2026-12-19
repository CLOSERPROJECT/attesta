package org

import (
	"math"
	"testing"
)

func measureDomain() Domain {
	d := EmptyDomain()
	d.Entities["lot"] = EntityMap{
		"L1": {"truckId": "T1", "netWeight": 1000.0, "palletCount": 5.0},
		"L2": {"truckId": "T1", "netWeight": 500.0, "palletCount": 2.0},
		"L3": {"truckId": "T2", "netWeight": "n/a"},
	}
	d.Entities["pallet"] = EntityMap{
		"P1": {"lotId": "L1", "weight": 10.0},
		"P2": {"lotId": "L1", "weight": 12.0},
		"P3": {"lotId": "L1"}, // not weighed yet
		"P4": {"lotId": "L2", "weight": 9.0},
		"P5": {"lotId": "ghost", "weight": 1.0},
	}
	d.Entities["container"] = EntityMap{
		"C1": {"sourceLotId": "L1", "weight": 300.0, "material": "alu"},
		"C2": {"sourceLotId": "L1", "weight": 100.0, "material": "glass"},
		"C3": {"sourceLotId": "L1", "secondarySourceLotId": "L2", "weight": 50.0, "material": "mystery"},
		"C4": {"sourceLotId": "L2", "weight": 200.0, "material": "glass"},
		"C5": {"sourceLotId": "L3", "secondarySourceLotId": "L1", "weight": 7.0, "material": "glass"},
	}
	return d
}

func compiled(t *testing.T, cfg OrgConfig, keys ...string) *measureSet {
	t.Helper()
	ms, err := compileMeasures(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return ms.need(keys...)
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestCompileMeasuresSumCountRatioExpr(t *testing.T) {
	cfg := validHistoryCfg()
	cfg.Stream.Measures["both"] = StreamMeasure{Label: "Both", Expr: "$count($refs.pallet) + $count($refs.container) * 100 + $length($id)"}
	ms := compiled(t, cfg, "netto", "bancali", "recuperato", "resa", "both")
	ev := newExprDomain(measureDomain(), nil, "")
	keys := []string{"netto", "bancali", "recuperato", "resa", "both"}
	got := ms.values(ms.row(ev, "L1"), keys)
	if len(got) != len(keys) {
		t.Fatalf("values = %+v", got)
	}
	if !near(got[0].Value, 1000) || got[0].Unit != MeasureUnitKg || got[0].Label != "Netto" || got[0].Key != "netto" {
		t.Fatalf("netto = %+v", got[0])
	}
	if !near(got[1].Value, 2) || got[1].Unit != "" {
		t.Fatalf("bancali counts the weighed pallets only: %+v", got[1])
	}
	// C1, C2 and C3 name L1 as source; C5 names it second, which `via` ignores.
	if !near(got[2].Value, 450) {
		t.Fatalf("recuperato = %v, want 450 through sourceLotId", got[2].Value)
	}
	if !near(got[3].Value, 0.45) || got[3].Unit != MeasureUnitPercent || !got[3].Defined {
		t.Fatalf("resa = %+v", got[3])
	}
	// L1: 3 pallets, containers C1 C2 C3 (source) and C5 (second), id length 2.
	if !near(got[4].Value, 3+400+2) {
		t.Fatalf("both = %v", got[4].Value)
	}
}

func TestMeasureViaPicksTheRef(t *testing.T) {
	cfg := validHistoryCfg()
	cfg.Stream.Measures["second"] = StreamMeasure{Label: "Second", Sum: "container.weight", Via: "secondarySourceLotId"}
	ms := compiled(t, cfg, "second")
	got := ms.values(ms.row(newExprDomain(measureDomain(), nil, ""), "L1"), []string{"second"})
	if !near(got[0].Value, 7) {
		t.Fatalf("second = %v, want only C5", got[0].Value)
	}
}

func TestMeasureCountOfTheRootIsOnePerRowAndHonoursWhere(t *testing.T) {
	cfg := validHistoryCfg()
	cfg.Stream.Measures["lots"] = StreamMeasure{Label: "lotti", Count: "lot"}
	cfg.Stream.Measures["heavy"] = StreamMeasure{Label: "pesanti", Count: "lot", Where: "netWeight > 600"}
	ms := compiled(t, cfg, "lots", "heavy")
	ev := newExprDomain(measureDomain(), nil, "")
	rows := []measureRow{ms.row(ev, "L1"), ms.row(ev, "L2"), ms.row(ev, "L3")}
	total := ms.values(ms.sum(rows), []string{"lots", "heavy"})
	if !near(total[0].Value, 3) || !near(total[1].Value, 1) {
		t.Fatalf("lots = %v heavy = %v, want 3 and 1", total[0].Value, total[1].Value)
	}
}

func TestMeasureWhereFiltersJoined(t *testing.T) {
	ms := compiled(t, validHistoryCfg(), "bancali")
	ev := newExprDomain(measureDomain(), nil, "")
	if got := ms.values(ms.row(ev, "L1"), []string{"bancali"})[0].Value; !near(got, 2) {
		t.Fatalf("L1 weighed pallets = %v, want 2 of 3", got)
	}
	if got := ms.values(ms.row(ev, "L2"), []string{"bancali"})[0].Value; !near(got, 1) {
		t.Fatalf("L2 weighed pallets = %v, want 1", got)
	}
}

func TestMeasureSlicesCatalogOrderUnknownLast(t *testing.T) {
	ms := compiled(t, validHistoryCfg(), "recuperato")
	got := ms.values(ms.row(newExprDomain(measureDomain(), nil, ""), "L1"), []string{"recuperato"})[0]
	if len(got.Slices) != 3 {
		t.Fatalf("slices = %+v", got.Slices)
	}
	glass, alu, mystery := got.Slices[0], got.Slices[1], got.Slices[2]
	if glass.Key != "glass" || glass.Label != "Glass" || glass.Palette != "cyan" || !near(glass.Value, 100) || !near(glass.Share, 100.0/450) {
		t.Fatalf("glass = %+v", glass)
	}
	if alu.Key != "alu" || alu.Palette != "teal" || !near(alu.Value, 300) {
		t.Fatalf("alu = %+v", alu)
	}
	if mystery.Key != "mystery" || mystery.Label != "mystery" || mystery.Palette != "" || !near(mystery.Value, 50) {
		t.Fatalf("an unknown key sorts last, labelled by its key: %+v", mystery)
	}
}

func TestMeasureSlicesDropZeroBuckets(t *testing.T) {
	d := measureDomain()
	d.Entities["container"]["C1"]["weight"] = 0.0
	ms := compiled(t, validHistoryCfg(), "recuperato")
	got := ms.values(ms.row(newExprDomain(d, nil, ""), "L1"), []string{"recuperato"})[0]
	for _, s := range got.Slices {
		if s.Key == "alu" {
			t.Fatalf("a zero bucket is not a slice: %+v", got.Slices)
		}
	}
}

func TestMeasureRatioIsComputedAfterSum(t *testing.T) {
	ms := compiled(t, validHistoryCfg(), "resa", "netto", "recuperato")
	ev := newExprDomain(measureDomain(), nil, "")
	r1, r2 := ms.row(ev, "L1"), ms.row(ev, "L2")
	resa1 := ms.values(r1, []string{"resa"})[0] // 450 / 1000
	resa2 := ms.values(r2, []string{"resa"})[0] // 200 / 500
	total := ms.values(ms.sum([]measureRow{r1, r2}), []string{"resa"})[0]
	if !near(resa1.Value, 0.45) || !near(resa2.Value, 0.4) {
		t.Fatalf("row ratios %+v %+v", resa1, resa2)
	}
	if !near(total.Value, 650.0/1500) || near(total.Value, resa1.Value+resa2.Value) || near(total.Value, (resa1.Value+resa2.Value)/2) {
		t.Fatalf("total ratio = %v, want the ratio of the sums", total.Value)
	}
}

func TestMeasureRatioZeroDenominatorUndefined(t *testing.T) {
	ms := compiled(t, validHistoryCfg(), "resa")
	ev := newExprDomain(measureDomain(), nil, "")
	// L3's netWeight is not a number, so it counts as 0.
	got := ms.values(ms.row(ev, "L3"), []string{"resa"})[0]
	if got.Defined || got.Value != 0 {
		t.Fatalf("resa over 0 netto = %+v, want undefined", got)
	}
}

func TestMeasureNonNumericAndMissingTargetsCountZero(t *testing.T) {
	ms := compiled(t, validHistoryCfg(), "netto", "bancali")
	ev := newExprDomain(measureDomain(), nil, "")
	got := ms.values(ms.row(ev, "L3"), []string{"netto", "bancali"})
	if got[0].Value != 0 || got[1].Value != 0 {
		t.Fatalf("L3 = %+v", got)
	}
	if v := ms.values(ms.row(ev, "no-such-lot"), []string{"netto"})[0]; v.Value != 0 {
		t.Fatalf("missing root = %v", v)
	}
}

func TestMeasureExprBindsRefsNotDomain(t *testing.T) {
	cfg := validHistoryCfg()
	cfg.Stream.Measures["both"] = StreamMeasure{Label: "Both", Expr: "$count($refs.pallet) + $count($refs.container) * 100 + $length($id)"}
	cfg.Stream.Measures["bad"] = StreamMeasure{Label: "Bad", Expr: "'text'"}
	cfg.Stream.Measures["boom"] = StreamMeasure{Label: "Boom", Expr: "$number('x')"}
	ms := compiled(t, cfg, "both", "bad", "boom")
	ev := newExprDomain(measureDomain(), nil, "")
	got := ms.values(ms.row(ev, "L1"), []string{"both", "bad", "boom"})
	if !near(got[0].Value, 3+400+2) {
		t.Fatalf("both = %v", got[0].Value)
	}
	// The set re-binds per root: L2 must not see L1's refs.
	if l2 := ms.values(ms.row(ev, "L2"), []string{"both"}); !near(l2[0].Value, 1+200+2) {
		t.Fatalf("L2 both = %v, want 1 pallet, C3 and C4", l2[0].Value)
	}
	if got[1].Value != 0 || got[2].Value != 0 {
		t.Fatalf("non-numeric and failing exprs count 0: %+v", got)
	}
}

func TestMeasureNeedNarrowsJoins(t *testing.T) {
	cfg := validHistoryCfg()
	ms := compiled(t, cfg, "netto", "bancali", "recuperato")
	if got, want := ms.joins(), []measureJoin{{"pallet", "lotId"}, {"container", "sourceLotId"}}; len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("joins = %v, want %v", got, want)
	}
	if got := compiled(t, cfg, "netto").joins(); len(got) != 0 {
		t.Fatalf("an own-field measure needs no join: %v", got)
	}
	cfg.Stream.Measures["e"] = StreamMeasure{Label: "E", Expr: "$count($refs.container)"}
	got := compiled(t, cfg, "e").joins()
	if len(got) != 2 || got[0] != (measureJoin{"container", "secondarySourceLotId"}) || got[1] != (measureJoin{"container", "sourceLotId"}) {
		t.Fatalf("an expr reads every ref of its kinds: %v", got)
	}
}

func TestMeasureProgressPerMember(t *testing.T) {
	ms := compiled(t, validHistoryCfg())
	ms = ms.need(ms.progressKeys()...)
	ev := newExprDomain(measureDomain(), nil, "")
	p, ok := ms.progress(ms.row(ev, "L1"))
	if !ok || !near(p.Done, 2) || !near(p.Total, 5) || p.Label != "bancali" {
		t.Fatalf("progress = %+v ok = %v", p, ok)
	}
	if _, ok := ms.progress(ms.row(ev, "L3")); ok {
		t.Fatal("a member with no total has no progress")
	}
}

func TestMeasureSumOfNoRowsIsZero(t *testing.T) {
	ms := compiled(t, validHistoryCfg(), "netto", "resa")
	got := ms.values(ms.sum(nil), []string{"netto", "resa"})
	if got[0].Value != 0 || got[1].Defined {
		t.Fatalf("empty sum = %+v", got)
	}
}

func TestMeasurePlan(t *testing.T) {
	cfg := validHistoryCfg()
	m := cfg.Stream.Measures["netto"]
	m.Label = "  Netto  "
	cfg.Stream.Measures["netto"] = m
	plan := MeasurePlan(cfg, []string{"recuperato", " netto ", "ghost", "", "resa"})
	if len(plan) != 3 || plan[0].Key != "recuperato" || plan[1].Key != "netto" || plan[2].Key != "resa" {
		t.Fatalf("plan keeps show order and skips blank and undeclared keys: %+v", plan)
	}
	if plan[1].Label != "Netto" {
		t.Fatalf("label is trimmed: %q", plan[1].Label)
	}
	split := plan[0].Split
	if split == nil || len(split.Rows) != 2 || split.Rows[0].Key != "glass" || split.Rows[0].Palette != "cyan" || split.Noun != nil {
		t.Fatalf("recuperato split = %+v", split)
	}
	if plan[1].Split != nil || plan[2].Split != nil {
		t.Fatalf("scalar and ratio do not split: %+v", plan)
	}
	spec := cfg.Domain.Entities["container"]
	spec.Catalogs = map[string]CatalogBinding{"material": {Catalog: "materials", Label: &EntityLabel{One: "materiale", Other: "materiali"}}}
	cfg.Domain.Entities["container"] = spec
	if got := MeasurePlan(cfg, []string{"recuperato"}); got[0].Split == nil || got[0].Split.Noun == nil || got[0].Split.Noun.One != "materiale" {
		t.Fatalf("a binding label is the split's noun: %+v", got)
	}
	cfg.Stream = nil
	if got := MeasurePlan(cfg, []string{"recuperato"}); got != nil {
		t.Fatalf("no stream, no plan: %+v", got)
	}
}

func ofRestCfg(rest string) OrgConfig {
	cfg := validHistoryCfg()
	m := cfg.Stream.Measures["recuperato"]
	m.Of = "netto"
	if rest != "" {
		m.Rest = &StreamMeasureRest{Label: rest}
	}
	cfg.Stream.Measures["recuperato"] = m
	return cfg
}

func TestMeasureOfSharesAgainstBaseAndRestLast(t *testing.T) {
	// Asking only for the split must still compute netto.
	ms := compiled(t, ofRestCfg("Non recuperato"), "recuperato")
	got := ms.values(ms.row(newExprDomain(measureDomain(), nil, ""), "L1"), []string{"recuperato"})[0]
	if len(got.Slices) != 4 {
		t.Fatalf("slices = %+v", got.Slices)
	}
	if glass := got.Slices[0]; !near(glass.Share, 0.1) || glass.Rest {
		t.Fatalf("glass share is of netto 1000: %+v", glass)
	}
	rest := got.Slices[3]
	if !rest.Rest || rest.Label != "Non recuperato" || !near(rest.Value, 550) || !near(rest.Share, 0.55) || rest.Key != "" {
		t.Fatalf("rest = %+v", rest)
	}
	if !near(got.Value, 450) {
		t.Fatalf("the measure value stays the split total: %v", got.Value)
	}
}

func TestMeasureOfWithoutRestAddsNoSlice(t *testing.T) {
	ms := compiled(t, ofRestCfg(""), "recuperato")
	got := ms.values(ms.row(newExprDomain(measureDomain(), nil, ""), "L1"), []string{"recuperato"})[0]
	if len(got.Slices) != 3 || !near(got.Slices[1].Share, 0.3) {
		t.Fatalf("slices = %+v", got.Slices)
	}
}

func TestMeasureOfOverRecoveryHasNoRest(t *testing.T) {
	d := measureDomain()
	d.Entities["lot"]["L1"]["netWeight"] = 400.0
	ms := compiled(t, ofRestCfg("Non recuperato"), "recuperato")
	got := ms.values(ms.row(newExprDomain(d, nil, ""), "L1"), []string{"recuperato"})[0]
	if len(got.Slices) != 3 {
		t.Fatalf("no remainder past the base: %+v", got.Slices)
	}
	var sum float64
	for _, s := range got.Slices {
		sum += s.Share
	}
	if !near(sum, 1) {
		t.Fatalf("shares of the split total sum to %v", sum)
	}
}

func TestMeasureOfSummedRows(t *testing.T) {
	ms := compiled(t, ofRestCfg("Non recuperato"), "recuperato")
	ev := newExprDomain(measureDomain(), nil, "")
	total := ms.sum([]measureRow{ms.row(ev, "L1"), ms.row(ev, "L2")})
	got := ms.values(total, []string{"recuperato"})[0]
	// netto 1500, recuperato 450 + 200.
	rest := got.Slices[len(got.Slices)-1]
	if !rest.Rest || !near(rest.Value, 850) || !near(rest.Share, 850.0/1500) {
		t.Fatalf("summed rest = %+v", rest)
	}
}

func TestMeasureOfZeroBaseHasNoShare(t *testing.T) {
	d := measureDomain()
	d.Entities["lot"]["L1"]["netWeight"] = 0.0
	d.Entities["container"] = EntityMap{"C1": {"sourceLotId": "L1", "weight": 0.0, "material": "alu"}}
	ms := compiled(t, ofRestCfg("Non recuperato"), "recuperato")
	for _, s := range ms.values(ms.row(newExprDomain(d, nil, ""), "L1"), []string{"recuperato"})[0].Slices {
		if s.Share != 0 {
			t.Fatalf("share over a zero base: %+v", s)
		}
	}
}

func feragameMeasureRow(t *testing.T, jobID, instanceID string, d Domain, keys ...string) (measureRow, *measureSet, bool) {
	t.Helper()
	cfg := configWithParkedLoadedExtracted(t)
	ms := compiled(t, cfg, keys...)
	ev := newExprDomain(d, nil, "")
	row, ok := ms.jobInstanceRow(cfg, ev, jobID, instanceID)
	return row, ms, ok
}

func TestJobInstanceRowAnchorSumsMembersLikeActNow(t *testing.T) {
	d := dataReportProbeDomain()
	d.JobInstances = append(d.JobInstances,
		JobInstance{JobID: "intake", ID: "T1", Label: "T1"},
		JobInstance{JobID: "lot_processing", ID: "L1", Label: "L1"},
		JobInstance{JobID: "lot_processing", ID: "L2", Label: "L2"},
	)
	row, ms, ok := feragameMeasureRow(t, "intake", "T1", d, "netto")
	if !ok {
		t.Fatal("intake/T1 has a path to the lot root")
	}
	if got := ms.values(row, []string{"netto"})[0].Value; !near(got, 800) {
		t.Fatalf("netto = %v, want 800", got)
	}

	domains := NewMemoryDomainStore()
	if err := domains.Put(t.Context(), FeragameScope(), d); err != nil {
		t.Fatal(err)
	}
	board, err := PresentActNow(t.Context(), domains, configWithParkedLoadedExtracted(t), FeragameScope(), actViewer)
	if err != nil {
		t.Fatal(err)
	}
	_, card, found := actNowCard(board, "T1")
	if !found {
		t.Fatal("Act now has no card for T1")
	}
	var cardNetto float64
	for _, v := range card.Totals {
		if v.Key == "netto" {
			cardNetto = v.Value
		}
	}
	if !near(cardNetto, 800) {
		t.Fatalf("Act now netto = %v, want the same 800", cardNetto)
	}
}

func TestJobInstanceRowEachInstanceIsItsRoot(t *testing.T) {
	row, ms, ok := feragameMeasureRow(t, "lot_processing", "L1", dataReportProbeDomain(), "netto")
	if !ok {
		t.Fatal("lot_processing/L1 is a lot")
	}
	if got := ms.values(row, []string{"netto"})[0].Value; !near(got, 500) {
		t.Fatalf("netto = %v, want L1 netWeight 500", got)
	}
}

func TestJobInstanceRowNoInstance(t *testing.T) {
	if _, _, ok := feragameMeasureRow(t, "intake", "", dataReportProbeDomain(), "netto"); ok {
		t.Fatal("an empty instance has no row")
	}
}

func TestMeasureRootPathRejectsJobOffStream(t *testing.T) {
	if _, err := measureRootPath(validHistoryCfg(), "lot", "ghost"); err == nil {
		t.Fatal("a Job outside stream.steps has no path to the root")
	}
}

func TestMeasureRootPathPrefersCardStep(t *testing.T) {
	cfg := validHistoryCfg()
	cfg.Stream.Steps = []StreamStep{
		{Job: "intake"},
		{Job: "early_lots", Each: &StreamEach{Kind: "lot"}},
		{Job: "lot_processing", Each: &StreamEach{Kind: "lot"}},
	}
	got, err := measureRootPath(cfg, "lot", "intake")
	if err != nil {
		t.Fatal(err)
	}
	if got.step.Job != "lot_processing" {
		t.Fatalf("step = %q, want the card's lot_processing", got.step.Job)
	}
}

func TestMeasureRootPathRejectsAmbiguousEachSteps(t *testing.T) {
	cfg := validHistoryCfg()
	cfg.Stream.Card = nil
	cfg.Stream.Steps = []StreamStep{
		{Job: "intake"},
		{Job: "early_lots", Each: &StreamEach{Kind: "lot"}},
		{Job: "lot_processing", Each: &StreamEach{Kind: "lot"}},
	}
	if _, err := measureRootPath(cfg, "lot", "intake"); err == nil {
		t.Fatal("two each steps of the root kind and no card step are ambiguous")
	}
}

func TestAddFractionFactOperand(t *testing.T) {
	cfg := validHistoryCfg()
	d := measureDomain()
	d.Entities["lot"]["L1"]["palletCount"] = 2.0
	ms, err := compileMeasures(cfg)
	if err != nil {
		t.Fatal(err)
	}
	num, den, err := ms.addFraction(cfg, "test", "bancali / palletCount")
	if err != nil {
		t.Fatal(err)
	}
	ms = ms.need(num.key, den.key)
	got := ms.fraction(ms.row(newExprDomain(d, nil, ""), "L1"), num, den)
	if got.Done != 2 || got.Total != 2 || got.Label != "bancali" {
		t.Fatalf("fraction = %+v, want 2/2 bancali", got)
	}
}
