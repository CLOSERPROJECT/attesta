package org

import (
	"fmt"
	"reflect"
	"testing"
	"time"
)

func planDays(t *testing.T, from, to string, rng uint64) []FeragameSeedEvent {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatal(err)
	}
	f, err := time.ParseInLocation(time.DateOnly, from, loc)
	if err != nil {
		t.Fatal(err)
	}
	tt, err := time.ParseInLocation(time.DateOnly, to, loc)
	if err != nil {
		t.Fatal(err)
	}
	events, err := planFeragame(FeragameSeedPlanParams{From: f, To: tt, RNG: rng})
	if err != nil {
		t.Fatal(err)
	}
	return events
}

type replayTruck struct {
	checked bool
	lots    []int
}

type replayLot struct {
	truck, pallets    int
	weighed           map[int]bool
	progress          map[int]string
	status            string
	locked            bool
	registered, start time.Time
	booked            int
}

type replayContainer struct {
	lot        int
	material   string
	reading    float64
	booked     float64
	incomplete bool
	// continued: a later booking of the same physical bin superseded this one.
	continued bool
}

// planReplay plays events the way the fixture's readyWhen gates would accept
// them, tracking refs instead of Domain ids.
type planReplay struct {
	trucks     map[int]*replayTruck
	lots       map[int]*replayLot
	containers map[int]*replayContainer
	open       int
}

func replayPlan(t *testing.T, events []FeragameSeedEvent) *planReplay {
	t.Helper()
	r := &planReplay{trucks: map[int]*replayTruck{}, lots: map[int]*replayLot{}, containers: map[int]*replayContainer{}}
	hasRole := func(ev FeragameSeedEvent, role string) bool {
		for _, have := range ev.Op.Roles {
			if have == role {
				return true
			}
		}
		return false
	}
	for i, ev := range events {
		b := ev.Bind
		v := ev.Request.Value
		fail := func(format string, args ...any) {
			t.Helper()
			t.Fatalf("event %d %s at %v: %s", i, ev.Request.TaskPath, ev.At, fmt.Sprintf(format, args...))
		}
		if ev.Request.JobInstanceID != "" || ev.Request.StreamInstanceID != "" {
			fail("planner set Domain ids %q/%q", ev.Request.JobInstanceID, ev.Request.StreamInstanceID)
		}
		lot := r.lots[b.Lot]
		switch ev.Request.TaskPath {
		case "intake/truckArrive":
			if !hasRole(ev, "administration") || r.trucks[b.Truck] != nil {
				fail("bad arrive")
			}
			r.trucks[b.Truck] = &replayTruck{}
		case "intake/register":
			tr := r.trucks[b.Truck]
			if !hasRole(ev, "administration") || tr == nil || tr.checked || lot != nil {
				fail("bad register")
			}
			tr.lots = append(tr.lots, b.Lot)
			r.lots[b.Lot] = &replayLot{truck: b.Truck, pallets: int(v["palletCount"].(float64)), weighed: map[int]bool{}, progress: map[int]string{}, registered: ev.At}
		case "intake/weightCheck":
			tr := r.trucks[b.Truck]
			if !hasRole(ev, "administration") || tr == nil || tr.checked || len(tr.lots) == 0 {
				fail("bad weightCheck")
			}
			tr.checked = true
		case "lot_processing/startLot":
			if !hasRole(ev, "logistic") || r.open != 0 || lot == nil || lot.status != "" || lot.truck != b.Truck {
				fail("line busy (open %d) or lot %d not waiting on truck %d", r.open, b.Lot, b.Truck)
			}
			lot.status, lot.start, r.open = "open", ev.At, b.Lot
		case "lot_processing/weigh":
			if !hasRole(ev, "logistic") || lot == nil || lot.status != "open" || b.Pallet < 1 || b.Pallet > lot.pallets || lot.weighed[b.Pallet] {
				fail("bad weigh of pallet %d", b.Pallet)
			}
			if w := v["weight"].(float64); w < 460 || w > 860 {
				fail("pallet weight %v", w)
			}
			lot.weighed[b.Pallet] = true
		case "lot_processing/markProgress":
			if !hasRole(ev, "line") || lot == nil || lot.status != "open" || len(b.Progress) == 0 {
				fail("bad markProgress")
			}
			for pos, p := range b.Progress {
				if !lot.weighed[pos] || lot.progress[pos] == "done" {
					fail("progress on pallet %d (weighed %v, was %q)", pos, lot.weighed[pos], lot.progress[pos])
				}
				lot.progress[pos] = p
			}
		case "lot_processing/containerReg":
			if !hasRole(ev, "logistic") || lot == nil || lot.status != "open" || r.containers[b.Container] != nil {
				fail("bad containerReg")
			}
			c := &replayContainer{lot: b.Lot, material: v["material"].(string), reading: v["weight"].(float64), incomplete: v["incomplete"].(bool)}
			c.booked = c.reading
			if b.Continues != 0 {
				prior := r.containers[b.Continues]
				if prior == nil || !prior.incomplete || prior.material != c.material {
					fail("continues %d: %#v", b.Continues, prior)
				}
				prior.incomplete, prior.continued = false, true
				c.booked -= prior.reading
			}
			if c.booked <= 0 {
				fail("container books %v kg", c.booked)
			}
			r.containers[b.Container] = c
			if !c.incomplete {
				lot.booked++
			}
		case "lot_processing/closeLot":
			if !hasRole(ev, "logistic") || lot == nil || lot.status != "open" || len(lot.progress) != lot.pallets {
				fail("closing lot with %d/%d pallets marked", len(lot.progress), lot.pallets)
			}
			for pos, p := range lot.progress {
				if p != "done" || !lot.weighed[pos] {
					fail("closing with pallet %d %q", pos, p)
				}
			}
			lot.status, r.open = "fullyProcessed", 0
		case "lot_processing/lock":
			if !hasRole(ev, "administration") || lot == nil || lot.status != "fullyProcessed" || lot.locked {
				fail("bad lock")
			}
			lot.locked = true
		default:
			fail("unexpected task")
		}
	}
	return r
}

func (r *planReplay) waiting() (lots []int, pallets int) {
	for ref, l := range r.lots {
		if l.status == "" {
			lots = append(lots, ref)
			pallets += l.pallets
		}
	}
	return lots, pallets
}

func assertPausedFloor(t *testing.T, r *planReplay) {
	t.Helper()
	for ref, tr := range r.trucks {
		if !tr.checked {
			t.Errorf("truck %d still mid-intake", ref)
		}
	}
	open := r.lots[r.open]
	if open == nil {
		t.Fatal("no lot open at To")
	}
	done := 0
	for _, p := range open.progress {
		if p == "done" || p == "partial" {
			done++
		}
	}
	if len(open.weighed) == 0 || len(open.weighed) == open.pallets || done == 0 || open.booked == 0 {
		t.Errorf("open lot not partway: %d/%d weighed, %d marked, %d containers", len(open.weighed), open.pallets, done, open.booked)
	}
	waiting, pallets := r.waiting()
	if days := float64(pallets) / feragameSeedProfile.meanDailyCapacity(); days < 1 || days > 2 {
		t.Errorf("waiting queue = %d pallets (%.2f days), want 1–2 days", pallets, days)
	}
	for _, ref := range waiting {
		if r.lots[ref].registered.Before(open.registered) {
			t.Errorf("waiting lot %d registered before the open lot", ref)
		}
	}
	for ref, l := range r.lots {
		if ref != r.open && l.status != "" && !(l.status == "fullyProcessed" && l.locked) {
			t.Errorf("lot %d is %q locked=%v, want processed and locked", ref, l.status, l.locked)
		}
	}
	carried := map[string]int{}
	for _, c := range r.containers {
		if c.incomplete {
			carried[c.material]++
		}
	}
	for m, n := range carried {
		if n > 1 {
			t.Errorf("%d incomplete %s containers carried, want ≤ 1", n, m)
		}
	}
}

const planTestRNG = 13

func planMonth(t *testing.T) []FeragameSeedEvent {
	return planDays(t, "2026-11-16", "2026-12-15", planTestRNG)
}

func workingDaysBetween(from, to time.Time) int {
	n := 0
	for d := plantMidnight(from, from.Location()).AddDate(0, 0, 1); !d.After(to); d = d.AddDate(0, 0, 1) {
		if !isWeekend(d) {
			n++
		}
	}
	return n
}

func TestPlanFeragameEndsOnAPausedFloor(t *testing.T) {
	assertPausedFloor(t, replayPlan(t, planMonth(t)))
}

func TestPlanFeragameClearsArrivalsWithinTheWeek(t *testing.T) {
	events := planMonth(t)
	r := replayPlan(t, events)
	end := events[len(events)-1].At
	for ref, l := range r.lots {
		started := l.start
		if started.IsZero() {
			started = end
		}
		if wait := workingDaysBetween(l.registered, started); wait > 5 {
			t.Errorf("lot %d registered %v waited %d working days", ref, l.registered, wait)
		}
	}
}

func TestPlanFeragameFollowsThePlantWeek(t *testing.T) {
	events := planDays(t, "2026-10-17", "2026-12-15", planTestRNG)
	intakeDays, lineDays := map[string]bool{}, map[string]bool{}
	for _, ev := range events {
		day := ev.At.Format(time.DateOnly)
		minute := ev.At.Hour()*60 + ev.At.Minute()
		switch ev.Request.TaskPath {
		case "intake/truckArrive", "intake/register", "intake/weightCheck":
			if isWeekend(ev.At) || minute < 8*60+30 || minute >= 17*60+30 {
				t.Errorf("%s at %v outside office hours", ev.Request.TaskPath, ev.At)
			}
			intakeDays[day] = true
		case "lot_processing/lock":
		default:
			// Friday's 22–06 shift ends on Saturday, its bookkeeping a minute or two later.
			if ev.At.Weekday() == time.Sunday || ev.At.Weekday() == time.Saturday && ev.At.Hour() >= 7 {
				t.Errorf("%s at %v on a weekend", ev.Request.TaskPath, ev.At)
			}
			if ev.At.Hour() >= 7 {
				lineDays[day] = true
			}
		}
	}
	intakeOnly, processingOnly := 0, 0
	for day := range intakeDays {
		if !lineDays[day] {
			intakeOnly++
		}
	}
	for day := range lineDays {
		if !intakeDays[day] {
			processingOnly++
		}
	}
	if intakeOnly == 0 || processingOnly == 0 {
		t.Errorf("over 60 days: %d intake-only and %d processing-only days, want some of each", intakeOnly, processingOnly)
	}
}

// physicalContainers counts bins that left or sit on the floor: a chain of
// continued bookings is one container.
func (r *planReplay) physicalContainers() int {
	n := 0
	for _, c := range r.containers {
		if !c.continued {
			n++
		}
	}
	return n
}

func TestPlanFeragameMonthHitsCalibratedVolume(t *testing.T) {
	r := replayPlan(t, planMonth(t))
	pallets := 0
	for _, l := range r.lots {
		pallets += l.pallets
	}
	// §2 derived bands for a 30-day range, held for the locked demo seed only.
	for _, band := range []struct {
		name   string
		got    int
		lo, hi int
	}{
		{"trucks", len(r.trucks), 22, 28},
		{"lots", len(r.lots), 80, 110},
		{"pallets", pallets, 800, 1000},
		{"containers", r.physicalContainers(), 600, 900},
	} {
		if band.got < band.lo || band.got > band.hi {
			t.Errorf("%s = %d, want %d–%d", band.name, band.got, band.lo, band.hi)
		}
	}
}

func TestPlanFeragameMaterialShareMatchesSheet(t *testing.T) {
	r := replayPlan(t, planMonth(t))
	booked := map[string]float64{}
	var total float64
	for _, c := range r.containers {
		booked[c.material] += c.booked
		total += c.booked
	}
	sheet := map[string]float64{
		"granellaDiVetro2": 0.314, "plastica": 0.175, "granellaDiVetro": 0.162,
		"alluminio": 0.146, "polvereDiVetro": 0.110, "polvereDiSilicio": 0.047,
		"vetroGrosso": 0.026, "polvereDiAspirazione": 0.017, "cavi": 0.005,
	}
	for m, want := range sheet {
		if got := booked[m] / total; got < want-0.03 || got > want+0.03 {
			t.Errorf("%s share = %.3f, sheet %.3f", m, got, want)
		}
	}
	for m := range booked {
		if _, ok := sheet[m]; !ok {
			t.Errorf("unexpected material %q", m)
		}
	}
}

func TestPlanFeragameScalesWithRange(t *testing.T) {
	for _, tc := range []struct {
		from     string
		weekdays int
	}{
		{"2026-12-09", 5},
		{"2026-11-16", 22},
		{"2026-10-17", 42},
	} {
		t.Run(tc.from, func(t *testing.T) {
			r := replayPlan(t, planDays(t, tc.from, "2026-12-15", planTestRNG))
			assertPausedFloor(t, r)
			pallets := 0
			for _, l := range r.lots {
				pallets += l.pallets
			}
			// ~40 pallets per processing day, ~90% of weekdays processing (§2, §3.1).
			if per := float64(pallets) / float64(tc.weekdays); per < 30 || per > 50 {
				t.Errorf("%d pallets over %d weekdays = %.1f per day, want 30–50", pallets, tc.weekdays, per)
			}
		})
	}
}

func TestPlanFeragameIsDeterministicAndOrderedInPlantTime(t *testing.T) {
	a := planMonth(t)
	b := planMonth(t)
	if len(a) == 0 {
		t.Fatal("no events planned")
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatal("same RNG seed planned different events")
	}
	if reflect.DeepEqual(a, planDays(t, "2026-11-16", "2026-12-15", planTestRNG+1)) {
		t.Fatal("different RNG seeds planned identical events")
	}
	for i, ev := range a {
		if ev.At.Location().String() != "Europe/Rome" {
			t.Fatalf("event %d at %v, want plant time", i, ev.At)
		}
		if i > 0 && ev.At.Before(a[i-1].At) {
			t.Fatalf("event %d (%s) at %v before event %d at %v", i, ev.Request.TaskPath, ev.At, i-1, a[i-1].At)
		}
	}
}

// §3.5 must hold for any seed and To, not just the locked demo seed: 40 seeds
// × every weekday as To (and a week apart) × 7/30/60-day ranges.
func TestPlanFeragameQueueHoldsAcrossSeedsAndEndDates(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatal(err)
	}
	// 2026-12-07 is a Monday: one To per weekday plus the weekend.
	first := time.Date(2026, 12, 7, 0, 0, 0, 0, loc)
	for _, span := range []int{7, 30, 60} {
		for seed := uint64(1); seed <= 40; seed++ {
			for d := range 7 {
				to := first.AddDate(0, 0, d+7*int(seed%3))
				events, err := planFeragame(FeragameSeedPlanParams{From: to.AddDate(0, 0, 1-span), To: to, RNG: seed})
				if err != nil {
					t.Fatalf("span %d seed %d to %s: %v", span, seed, to.Format(time.DateOnly), err)
				}
				_, pallets := replayPlan(t, events).waiting()
				if days := float64(pallets) / feragameSeedProfile.meanDailyCapacity(); days < 1 || days > 2 {
					t.Errorf("span %d seed %d to %s (%s): waiting %d pallets = %.2f days, want 1–2", span, seed, to.Format(time.DateOnly), to.Weekday(), pallets, days)
				}
			}
		}
	}
}

func TestFeragameSeedPlanSpansDaysInPlantTime(t *testing.T) {
	rome := mustLoc("Europe/Rome")
	day := func(p *FeragameSeedPlanParams) (string, string) {
		return p.From.In(rome).Format(time.DateOnly), p.To.In(rome).Format(time.DateOnly)
	}

	// 23:30 UTC on the 14th is already the 15th in Rome.
	nearMidnight := time.Date(2026, 12, 14, 23, 30, 0, 0, time.UTC)
	cases := []struct {
		name             string
		days             int
		to               time.Time
		wantFrom, wantTo string
	}{
		{"month", 30, nearMidnight, "2026-11-16", "2026-12-15"},
		{"single day", 1, nearMidnight, "2026-12-15", "2026-12-15"},
		{"to at utc midnight", 7, time.Date(2026, 11, 22, 0, 0, 0, 0, time.UTC), "2026-11-16", "2026-11-22"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, err := FeragameSeedPlan(tc.days, tc.to, 9)
			if err != nil || p == nil {
				t.Fatalf("plan = %v, %v", p, err)
			}
			from, to := day(p)
			if from != tc.wantFrom || to != tc.wantTo {
				t.Fatalf("span = %s..%s, want %s..%s", from, to, tc.wantFrom, tc.wantTo)
			}
			if p.RNG != 9 {
				t.Fatalf("RNG = %d, want 9", p.RNG)
			}
		})
	}
}

func TestFeragameSeedPlanZeroDaysIsTheMatrixAndNegativeIsRejected(t *testing.T) {
	if p, err := FeragameSeedPlan(0, time.Now(), DefaultSeedRNG); p != nil || err != nil {
		t.Fatalf("days 0 = %v, %v; want nil, nil", p, err)
	}
	if _, err := FeragameSeedPlan(-1, time.Now(), DefaultSeedRNG); err == nil {
		t.Fatal("negative days must error")
	}
}
