package org

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"time"
)

// FeragameSeedPlanParams selects the plant days and randomness of a planned Feragame seed.
type FeragameSeedPlanParams struct {
	// From and To are inclusive plant days; only their date in plant time counts.
	From, To time.Time
	// RNG seeds the simulation: equal params plan equal events.
	RNG uint64
}

// DefaultSeedRNG is the fixed seed the CLI and prepare use, so a default seed
// stages the same month every run.
const DefaultSeedRNG uint64 = 20261102

// FeragameSeedPlan is the plan for the `days` plant days ending on the plant
// day of `to`. days < 1 is rejected (there is no matrix fallback).
func FeragameSeedPlan(days int, to time.Time, rng uint64) (*FeragameSeedPlanParams, error) {
	if days < 1 {
		return nil, fmt.Errorf("org seed plan: days %d must be at least 1", days)
	}
	loc, err := loadPlantLocation(feragameSeedProfile.Timezone)
	if err != nil {
		return nil, fmt.Errorf("org seed plan: %w", err)
	}
	last := plantMidnight(to, loc)
	return &FeragameSeedPlanParams{From: last.AddDate(0, 0, 1-days), To: last, RNG: rng}, nil
}

// FeragameSeedEvent is one planned Task commit at plant time At.
type FeragameSeedEvent struct {
	At      time.Time
	Op      OperatorIdentity
	Request CommitRequest
	Bind    FeragameSeedBind
}

// FeragameSeedBind stands in for Domain ids with planner refs (1-based, 0 = unused).
// Truck, lot, pallet and container ids come from Config numbering (ADR-0021),
// so the driver reads them back from earlier CommitResults and fills Request.
type FeragameSeedBind struct {
	// Truck is minted by intake/truckArrive: JobInstanceID of later intake
	// Tasks, StreamInstanceID of the opening first weigh.
	Truck int
	// Lot is minted by intake/register: JobInstanceID of later lot_processing
	// Tasks (after the opening first weigh).
	Lot int
	// Pallet is weigh's palletId, as a position among the lot's pallets.
	Pallet int
	// Progress is markProgress's progress, keyed by pallet position.
	Progress map[int]string
	// Container is minted by containerReg; Continues is its continuesContainerId.
	Container, Continues int
}

// planFeragame simulates plant days From..To (docs/plans/feragame-month-seed.md §3)
// and returns the Task commits that stage them, ordered by At.
func planFeragame(params FeragameSeedPlanParams) ([]FeragameSeedEvent, error) {
	return planSeed(feragameSeedProfile, params)
}

// lookaheadDays extends the calendar past To so the queue controller can
// check that a truck admitted near the end still clears within the week.
const lookaheadDays = 21

func planSeed(p seedProfile, params FeragameSeedPlanParams) ([]FeragameSeedEvent, error) {
	loc, err := loadPlantLocation(p.Timezone)
	if err != nil {
		return nil, fmt.Errorf("org seed plan: %w", err)
	}
	from, to := plantMidnight(params.From, loc), plantMidnight(params.To, loc)
	if to.Before(from) {
		return nil, fmt.Errorf("org seed plan: To %s is before From %s", to.Format(time.DateOnly), from.Format(time.DateOnly))
	}
	last := to
	for isWeekend(last) {
		last = last.AddDate(0, 0, -1)
	}
	if last.Before(from) {
		return nil, fmt.Errorf("org seed plan: no weekday between %s and %s", from.Format(time.DateOnly), to.Format(time.DateOnly))
	}

	org := FeragameScope().Org
	pl := &seedPlanner{
		p:        p,
		rng:      rand.New(rand.NewPCG(params.RNG, 0x5eed)),
		loc:      loc,
		capacity: p.meanDailyCapacity(),
		admin:    OperatorIdentity{UserID: "seed-admin", Org: org, Roles: []string{"administration"}},
		logistic: OperatorIdentity{UserID: "seed-logistic", Org: org, Roles: []string{"logistic"}},
		line:     OperatorIdentity{UserID: "seed-line", Org: org, Roles: []string{"line"}},
		bins:     map[string]*seedBin{},
	}
	for _, m := range p.Materials {
		pl.bins[m.Key] = &seedBin{full: pl.drawBin(m)}
	}
	pl.drawCalendar(from, last)
	for i := 0; i < pl.lastDay; i++ {
		pl.runDay(i)
	}
	if err := pl.runLastDay(); err != nil {
		return nil, err
	}
	sort.SliceStable(pl.events, func(a, b int) bool { return pl.events[a].At.Before(pl.events[b].At) })
	return pl.events, nil
}

type seedDayKind int

const (
	seedWeekend seedDayKind = iota
	seedNormal
	seedIntakeOnly
	seedProcessingOnly
)

type seedDay struct {
	date time.Time
	kind seedDayKind
	// shifts are pallet budgets, drawn up front so the queue controller can plan on them.
	shifts []float64
}

func (d seedDay) capacity() float64 {
	var c float64
	for _, b := range d.shifts {
		c += b
	}
	return c
}

type seedPallet struct {
	weight, tare, customTare float64
	tareKind, idoneita       string
	weighed                  bool
	// done is the processed fraction.
	done float64
}

type seedLot struct {
	ref, truck  int
	client      string
	pallets     []seedPallet
	net         float64
	panelWeight float64
	shares      map[string]float64
	readyAt     time.Time
	next        int
	// unmarked is progress since the last markProgress, by pallet index.
	unmarked map[int]string
	booked   int
}

func (l *seedLot) remaining() float64 {
	var r float64
	for _, p := range l.pallets[l.next:] {
		r += 1 - p.done
	}
	return r
}

type seedTruck struct {
	tare float64
	lots []*seedLot
}

func (t seedTruck) pallets() float64 {
	var n float64
	for _, l := range t.lots {
		n += float64(len(l.pallets))
	}
	return n
}

// seedBin is one material's physical bin. reading accumulates until the bin
// is booked full; carried is the incomplete container it continues, booked at
// lastReading.
type seedBin struct {
	reading, full, lastReading float64
	carried, touchedBy         int
}

type seedPlanner struct {
	p        seedProfile
	rng      *rand.Rand
	loc      *time.Location
	days     []seedDay
	lastDay  int
	capacity float64

	admin, logistic, line OperatorIdentity
	events                []FeragameSeedEvent

	trucks, lots, containers int
	queue                    []*seedLot
	open                     *seedLot
	bins                     map[string]*seedBin
	lineAt, intakeEnd        time.Time
	cut                      bool
}

func (pl *seedPlanner) drawCalendar(from, last time.Time) {
	prev := last.AddDate(0, 0, -1)
	for isWeekend(prev) {
		prev = prev.AddDate(0, 0, -1)
	}
	stop := 0
	for d := from; !d.After(last.AddDate(0, 0, lookaheadDays)); d = d.AddDate(0, 0, 1) {
		day := seedDay{date: d}
		if d.Equal(last) {
			pl.lastDay = len(pl.days)
		}
		// An intake-only eve would leave ~3 days waiting at the cut (§3.5 wants 1–2).
		forceNormal := d.Equal(prev)
		switch {
		case isWeekend(d):
			day.kind = seedWeekend
		case stop > 0:
			day.kind = seedIntakeOnly
			stop--
		case pl.rng.Float64() < pl.p.MultiDayStopChance:
			day.kind = seedIntakeOnly
			stop = pl.intIn(pl.p.MultiDayStopDays) - 1
		default:
			day.kind = pl.drawDayKind()
		}
		if forceNormal {
			day.kind = seedNormal
		}
		if day.kind == seedNormal || day.kind == seedProcessingOnly {
			day.shifts = pl.drawShifts()
		}
		if d.Equal(last) {
			// The cut needs a working line, however the day was drawn.
			day.kind = seedNormal
			day.shifts = []float64{pl.drawShift(), pl.drawShift(), pl.drawShift()}
		}
		if d.After(last) {
			// Past To nothing is staged; a drawn stop there would only stop the
			// trucks admitted at the cut from clearing and starve the queue.
			day.kind = seedNormal
			day.shifts = pl.typicalShifts()
		}
		pl.days = append(pl.days, day)
	}
}

// typicalShifts is a day's budget without drawing, for days the plan only projects.
func (pl *seedPlanner) typicalShifts() []float64 {
	shifts := make([]float64, int(math.Round(pl.p.meanShiftsPerDay())))
	for i := range shifts {
		shifts[i] = pl.quantile(pl.p.PalletsPerShift, 0.5)
	}
	return shifts
}

func (pl *seedPlanner) drawDayKind() seedDayKind {
	u := pl.rng.Float64() * (pl.p.NormalDay + pl.p.IntakeOnlyDay + pl.p.ProcessingOnlyDay)
	switch {
	case u < pl.p.NormalDay:
		return seedNormal
	case u < pl.p.NormalDay+pl.p.IntakeOnlyDay:
		return seedIntakeOnly
	default:
		return seedProcessingOnly
	}
}

func (pl *seedPlanner) drawShifts() []float64 {
	n := pickWeighted(pl.rng, pl.p.ShiftCountWeights) + 1
	shifts := make([]float64, n)
	for i := range shifts {
		shifts[i] = pl.drawShift()
	}
	return shifts
}

func (pl *seedPlanner) drawShift() float64 {
	return pl.quantile(pl.p.PalletsPerShift, pl.rng.Float64())
}

func (pl *seedPlanner) runDay(i int) {
	day := pl.days[i]
	switch day.kind {
	case seedNormal:
		pl.intake(i, day.capacity())
		pl.process(i, false)
	case seedIntakeOnly:
		// A machine stop is not known to the trucks: they come as on a normal day.
		pl.intake(i, pl.capacity)
	case seedProcessingOnly:
		pl.process(i, false)
	}
}

// runLastDay cuts the plan at To (§3.5): the line runs only until one lot is
// partway with a container booked. How much that takes is unknown up front,
// so trucks arriving after the cut top the queue back up to QueueDays.
func (pl *seedPlanner) runLastDay() error {
	day := pl.days[pl.lastDay]
	before := pl.trucks
	pl.intake(pl.lastDay, 0)
	pl.process(pl.lastDay, true)
	if !pl.cut {
		return fmt.Errorf("org seed plan: no lot left partway on %s", day.date.Format(time.DateOnly))
	}
	at := day.date.Add(time.Duration(pl.p.OfficeOpenMinute) * time.Minute)
	for _, after := range []time.Time{pl.lineAt, pl.intakeEnd} {
		if after.After(at) {
			at = after
		}
	}
	latest := day.date.Add(time.Duration(pl.p.LastArrivalMinute) * time.Minute)
	for _, tr := range pl.admit(pl.lastDay, 0, pl.p.MaxTrucksPerDay-(pl.trucks-before)) {
		at = at.Add(time.Duration(20+pl.rng.IntN(20)) * time.Minute)
		if at.After(latest) {
			break
		}
		pl.arrive(at, tr)
		at = pl.intakeEnd
	}
	return nil
}

func (pl *seedPlanner) backlog() float64 {
	var n float64
	if pl.open != nil {
		n += pl.open.remaining()
	}
	for _, l := range pl.queue {
		n += float64(len(l.pallets))
	}
	return n
}

func (pl *seedPlanner) intake(i int, expected float64) {
	admitted := pl.admit(i, expected, pl.p.MaxTrucksPerDay)
	if len(admitted) == 0 {
		return
	}
	window := float64(pl.p.LastArrivalMinute - pl.p.OfficeOpenMinute)
	slot := window / float64(len(admitted))
	for k, tr := range admitted {
		minute := float64(pl.p.OfficeOpenMinute) + slot*(float64(k)+0.6*pl.rng.Float64())
		pl.arrive(pl.days[i].date.Add(time.Duration(minute)*time.Minute), tr)
	}
}

// admit is the queue controller (§3.2): trucks until the queue left waiting
// after the day's expected processing reaches the low end of QueueDays (a
// truck is ~0.8 days, so the last one lands inside the band), and only trucks
// whose last lot is projected to start within the week. The high end also
// holds at the §3.5 cut: a stop or a short shift on the eve cannot clear
// what was admitted before it, so the shifts already drawn for the days up to
// the cut count, not the mean.
func (pl *seedPlanner) admit(i int, expected float64, limit int) []seedTruck {
	lo, hi := pl.p.QueueDays[0]*pl.capacity, pl.p.QueueDays[1]*pl.capacity
	target := lo * (1.05 + 0.2*pl.rng.Float64())
	ahead := pl.backlog()
	waiting := ahead - expected
	if pl.open != nil {
		waiting = ahead - math.Max(expected, pl.open.remaining())
	}
	atCut := ahead - pl.capacityBeforeCut(i, ahead)
	var admitted []seedTruck
	for len(admitted) < limit && waiting < target {
		tr := pl.drawTruck()
		for len(tr.lots) > 2 && (waiting+tr.pallets() > hi || atCut+tr.pallets() > hi) {
			tr.lots = tr.lots[:len(tr.lots)-1]
		}
		lastLot := float64(len(tr.lots[len(tr.lots)-1].pallets))
		if waiting+tr.pallets() > hi || atCut+tr.pallets() > hi || !pl.startsWithinWeek(i, ahead+tr.pallets()-lastLot) {
			break
		}
		admitted = append(admitted, tr)
		ahead += tr.pallets()
		waiting += tr.pallets()
		atCut += tr.pallets()
	}
	return admitted
}

// capacityBeforeCut is the pallet budget of day i through the eve of the last
// day. The first shift of day i starts before today's trucks are in, so it
// cannot work off more than what already waits.
func (pl *seedPlanner) capacityBeforeCut(i int, onHand float64) float64 {
	var c float64
	for j := i; j < pl.lastDay; j++ {
		c += pl.days[j].capacity()
	}
	if i < pl.lastDay && len(pl.days[i].shifts) > 0 {
		c -= math.Max(0, pl.days[i].shifts[0]-onHand)
	}
	return c
}

// startsWithinWeek reports whether ahead pallets are processed before the
// weekly-clear limit, counting working days from day i.
func (pl *seedPlanner) startsWithinWeek(i int, ahead float64) bool {
	var done float64
	worked := 0
	for j := i; j < len(pl.days); j++ {
		if pl.days[j].kind == seedWeekend {
			continue
		}
		if j > i {
			worked++
		}
		if worked >= pl.p.WeeklyClearDays {
			return false
		}
		done += pl.days[j].capacity()
		if done > ahead {
			return true
		}
	}
	return false
}

func (pl *seedPlanner) drawTruck() seedTruck {
	tr := seedTruck{tare: math.Round(pl.floatIn(pl.p.TruckTare)/10) * 10}
	n := pl.p.LotsPerTruck[pickWeighted(pl.rng, weightsOf(pl.p.LotsPerTruck))].Value
	for range n {
		tr.lots = append(tr.lots, pl.drawLot())
	}
	return tr
}

func (pl *seedPlanner) drawLot() *seedLot {
	lot := &seedLot{
		client:      pl.p.Clients[pickWeighted(pl.rng, weightsOf(pl.p.Clients))].Value,
		panelWeight: math.Round(pl.floatIn(pl.p.PanelWeight)*2) / 2,
		unmarked:    map[int]string{},
	}
	var gross float64
	for range pl.intIn(pl.p.PalletsPerLot) {
		p := seedPallet{
			weight:   math.Round(clamp(pl.p.PalletWeightMean+pl.rng.NormFloat64()*pl.p.PalletWeightSD, pl.p.PalletWeightRange)),
			idoneita: "NIR",
		}
		tare := pl.p.TareKinds[pickWeighted(pl.rng, tareChances(pl.p.TareKinds))]
		p.tareKind, p.tare = tare.Key, tare.Kg
		if tare.Kg == 0 {
			p.customTare = math.Round(pl.floatIn(pl.p.CustomTare))
			p.tare = p.customTare
		}
		if pl.rng.Float64() < pl.p.IRShare {
			p.idoneita = "IR"
		}
		gross += p.weight
		lot.pallets = append(lot.pallets, p)
	}
	noise := clamp(pl.rng.NormFloat64()*pl.p.ScaleNoise/2, [2]float64{-pl.p.ScaleNoise, pl.p.ScaleNoise})
	lot.net = math.Round(gross * (1 + noise))
	lot.shares = pl.drawShares()
	return lot
}

// drawShares picks the materials this lot yields; an intermittent material's
// share is scaled by 1/Presence so its expected output matches the sheet.
func (pl *seedPlanner) drawShares() map[string]float64 {
	shares := map[string]float64{}
	var total float64
	for _, m := range pl.p.Materials {
		if pl.rng.Float64() < m.Presence {
			shares[m.Key] = m.Share / m.Presence
			total += shares[m.Key]
		}
	}
	for k := range shares {
		shares[k] /= total
	}
	return shares
}

func (pl *seedPlanner) arrive(at time.Time, tr seedTruck) {
	pl.trucks++
	truck := pl.trucks
	reading := tr.tare
	for _, l := range tr.lots {
		reading += l.net
	}
	pl.emit(at, pl.admin, CommitRequest{
		TaskPath: "intake/truckArrive",
		Value:    map[string]any{"truckWeight": reading},
		Mint:     startingNewMint(),
	}, FeragameSeedBind{Truck: truck})
	for k, l := range tr.lots {
		pl.lots++
		l.ref, l.truck = pl.lots, truck
		reading -= l.net
		at = at.Add(time.Duration(4+pl.rng.IntN(3)) * time.Minute)
		pl.emit(at, pl.admin, CommitRequest{
			TaskPath: "intake/register",
			Value: map[string]any{
				"client":           l.client,
				"wasteCode":        pl.p.WasteCode,
				"numeroFir":        fmt.Sprintf("FIR%s%02d%d", at.Format("060102"), truck%100, k+1),
				"palletCount":      float64(len(l.pallets)),
				"truckWeightAfter": reading,
				"notes":            "",
			},
		}, FeragameSeedBind{Truck: truck, Lot: l.ref})
	}
	at = at.Add(5 * time.Minute)
	pl.intakeEnd = at
	pl.emit(at, pl.admin, CommitRequest{TaskPath: "intake/weightCheck", Value: map[string]any{}}, FeragameSeedBind{Truck: truck})
	for _, l := range tr.lots {
		l.readyAt = at.Add(time.Minute)
		pl.queue = append(pl.queue, l)
	}
}

// process runs day i's shifts: one lot at a time plant-wide, oldest first.
// On the last day the line stops as soon as the open lot is partway.
func (pl *seedPlanner) process(i int, last bool) {
	day := pl.days[i]
	for s, budget := range day.shifts {
		start := day.date.Add(time.Duration(pl.p.ShiftStartHours[s]) * time.Hour)
		pl.runShift(start, start.Add(time.Duration(pl.p.ShiftHours)*time.Hour), budget, last)
		if pl.cut {
			return
		}
	}
}

func (pl *seedPlanner) runShift(start, end time.Time, budget float64, last bool) {
	perPallet := float64(end.Sub(start)) / budget
	t := start
	for t.Before(end) {
		if last && pl.partway() {
			pl.cutLine(t)
			return
		}
		if pl.open == nil {
			if len(pl.queue) == 0 || !pl.queue[0].readyAt.Before(end) {
				break
			}
			if t.Before(pl.queue[0].readyAt) {
				t = pl.queue[0].readyAt
			}
			pl.takeNextLot()
		}
		lot := pl.open
		p := &lot.pallets[lot.next]
		if !p.weighed {
			pl.weigh(t, lot, lot.next)
		}
		need := time.Duration(perPallet * (1 - p.done))
		if t.Add(need).After(end) {
			frac := float64(end.Sub(t)) / perPallet
			pl.produce(end, lot, *p, frac)
			p.done += frac
			lot.unmarked[lot.next] = "partial"
			t = end
			break
		}
		t = t.Add(need)
		pl.produce(t, lot, *p, 1-p.done)
		p.done = 1
		lot.unmarked[lot.next] = "done"
		lot.next++
		if lot.next == len(lot.pallets) {
			pl.closeLot(t)
		}
	}
	if pl.open != nil && len(pl.open.unmarked) > 0 {
		pl.markProgress(end, pl.open)
	}
}

// partway is the §3.5 open lot: some pallets done, a container booked, and
// pallets still unweighed after the one cutLine puts on the line.
func (pl *seedPlanner) partway() bool {
	return pl.open != nil && pl.open.next > 0 && pl.open.booked > 0 && pl.open.next < len(pl.open.pallets)-1
}

func (pl *seedPlanner) cutLine(t time.Time) {
	lot := pl.open
	if !lot.pallets[lot.next].weighed {
		pl.weigh(t, lot, lot.next)
	}
	lot.unmarked[lot.next] = "partial"
	pl.markProgress(t, lot)
	pl.cut = true
}

// takeNextLot dequeues onto the planner line. Domain open happens on the first weigh.
func (pl *seedPlanner) takeNextLot() {
	lot := pl.queue[0]
	pl.queue = pl.queue[1:]
	pl.open = lot
}

func (pl *seedPlanner) weigh(t time.Time, lot *seedLot, i int) {
	opening := true
	for _, pp := range lot.pallets {
		if pp.weighed {
			opening = false
			break
		}
	}
	p := &lot.pallets[i]
	p.weighed = true
	v := map[string]any{
		"averagePanelWeight": lot.panelWeight,
		"tareKind":           p.tareKind,
		"weight":             p.weight,
		"idoneita":           p.idoneita,
		"panelCount":         math.Floor((p.weight - p.tare) / lot.panelWeight),
	}
	if p.customTare > 0 {
		v["customTareWeight"] = p.customTare
	}
	req := CommitRequest{TaskPath: "lot_processing/weigh", Value: v}
	bind := FeragameSeedBind{Lot: lot.ref, Pallet: i + 1}
	if opening {
		req.Mint = startingNewMint()
		bind.Truck = lot.truck
	}
	pl.emitLine(t, pl.logistic, req, bind)
}

func (pl *seedPlanner) markProgress(t time.Time, lot *seedLot) {
	progress := map[int]string{}
	for i, v := range lot.unmarked {
		progress[i+1] = v
	}
	lot.unmarked = map[int]string{}
	pl.emitLine(t, pl.line, CommitRequest{TaskPath: "lot_processing/markProgress", Value: map[string]any{}}, FeragameSeedBind{Lot: lot.ref, Progress: progress})
}

// produce feeds a processed pallet fraction into the bins; every bin that
// fills is booked as a container of this lot.
func (pl *seedPlanner) produce(t time.Time, lot *seedLot, p seedPallet, frac float64) {
	net := (p.weight - p.tare) * frac
	for _, m := range pl.p.Materials {
		share := lot.shares[m.Key]
		if share == 0 {
			continue
		}
		bin := pl.bins[m.Key]
		bin.reading += net * share
		bin.touchedBy = lot.ref
		for bin.reading >= bin.full {
			pl.bookContainer(t, lot, m.Key, bin, bin.full, false)
			bin.reading -= bin.full
			bin.full = pl.drawBin(m)
		}
	}
}

func (pl *seedPlanner) bookContainer(t time.Time, lot *seedLot, material string, bin *seedBin, reading float64, incomplete bool) {
	pl.containers++
	pl.emitLine(t, pl.logistic, CommitRequest{
		TaskPath: "lot_processing/containerReg",
		Value:    map[string]any{"material": material, "weight": reading, "incomplete": incomplete},
	}, FeragameSeedBind{Lot: lot.ref, Container: pl.containers, Continues: bin.carried})
	if incomplete {
		bin.carried, bin.lastReading = pl.containers, reading
		return
	}
	lot.booked++
	bin.carried, bin.lastReading = 0, 0
}

// closeLot books each bin this lot left part-filled as incomplete, so the
// next lot yielding that material continues it (§3.4).
func (pl *seedPlanner) closeLot(t time.Time) {
	lot := pl.open
	pl.markProgress(t, lot)
	for _, m := range pl.p.Materials {
		bin := pl.bins[m.Key]
		reading := math.Round(bin.reading)
		switch {
		case bin.touchedBy != lot.ref || reading <= bin.lastReading:
		case reading >= bin.full:
			pl.bookContainer(t, lot, m.Key, bin, bin.full, false)
			bin.reading = math.Max(0, bin.reading-bin.full)
			bin.full = pl.drawBin(m)
		default:
			pl.bookContainer(t, lot, m.Key, bin, reading, true)
		}
	}
	pl.emitLine(t, pl.logistic, CommitRequest{TaskPath: "lot_processing/closeLot", Value: map[string]any{}}, FeragameSeedBind{Lot: lot.ref})
	pl.emit(pl.lockAt(pl.lineAt), pl.admin, CommitRequest{TaskPath: "lot_processing/lock", Value: map[string]any{}}, FeragameSeedBind{Lot: lot.ref})
	pl.open = nil
}

// lockAt is the next office time after a close; on the last day a lock that
// would fall after To happens right after the close.
func (pl *seedPlanner) lockAt(closed time.Time) time.Time {
	t := closed.Add(10 * time.Minute)
	jitter := time.Duration(pl.rng.IntN(30)) * time.Minute
	for {
		day := plantMidnight(t, pl.loc)
		open := day.Add(time.Duration(pl.p.OfficeOpenMinute) * time.Minute)
		shut := day.Add(time.Duration(pl.p.OfficeCloseMinute) * time.Minute)
		switch {
		case isWeekend(day) || !t.Before(shut):
			t = day.AddDate(0, 0, 1)
			continue
		case t.Before(open):
			t = open.Add(jitter)
		default:
			t = t.Add(jitter)
		}
		break
	}
	if !t.Before(pl.days[pl.lastDay].date.AddDate(0, 0, 1)) {
		return closed.Add(10 * time.Minute)
	}
	return t
}

func (pl *seedPlanner) emit(at time.Time, op OperatorIdentity, req CommitRequest, bind FeragameSeedBind) {
	pl.events = append(pl.events, FeragameSeedEvent{At: at.Truncate(time.Minute), Op: op, Request: req, Bind: bind})
}

// emitLine keeps line events strictly ordered even when they share a minute.
func (pl *seedPlanner) emitLine(at time.Time, op OperatorIdentity, req CommitRequest, bind FeragameSeedBind) {
	at = at.Truncate(time.Minute)
	if !at.After(pl.lineAt) {
		at = pl.lineAt.Add(time.Minute)
	}
	pl.lineAt = at
	pl.emit(at, op, req, bind)
}

func (pl *seedPlanner) drawBin(m seedMaterial) float64 {
	return math.Round(pl.floatIn(m.Bin))
}

func (pl *seedPlanner) quantile(qs []seedQuantile, u float64) float64 {
	for i := 1; i < len(qs); i++ {
		if u <= qs[i].P {
			a, b := qs[i-1], qs[i]
			return a.Value + (b.Value-a.Value)*(u-a.P)/(b.P-a.P)
		}
	}
	return qs[len(qs)-1].Value
}

func (pl *seedPlanner) floatIn(r [2]float64) float64 {
	return r[0] + pl.rng.Float64()*(r[1]-r[0])
}

func (pl *seedPlanner) intIn(r [2]int) int {
	return r[0] + pl.rng.IntN(r[1]-r[0]+1)
}

func pickWeighted(rng *rand.Rand, weights []float64) int {
	var total float64
	for _, w := range weights {
		total += w
	}
	u := rng.Float64() * total
	for i, w := range weights {
		if u < w {
			return i
		}
		u -= w
	}
	return len(weights) - 1
}

func weightsOf[T any](ws []seedWeighted[T]) []float64 {
	out := make([]float64, len(ws))
	for i, w := range ws {
		out[i] = w.Weight
	}
	return out
}

func tareChances(ts []seedTare) []float64 {
	out := make([]float64, len(ts))
	for i, t := range ts {
		out[i] = t.Chance
	}
	return out
}

func clamp(v float64, r [2]float64) float64 {
	return math.Min(math.Max(v, r[0]), r[1])
}

func plantMidnight(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}

func isWeekend(t time.Time) bool {
	return t.Weekday() == time.Saturday || t.Weekday() == time.Sunday
}
