package org

// seedProfile holds the plant calibration of docs/plans/feragame-month-seed.md §2.
// Values marked "assumed" are not in the production data and are meant to be retuned.
type seedProfile struct {
	Timezone string

	// Weekday mix (§3.1); a multi-day stop is a run of intake-only days.
	NormalDay, IntakeOnlyDay, ProcessingOnlyDay float64
	MultiDayStopChance                          float64
	MultiDayStopDays                            [2]int

	// Shifts: start hours (assumed), length, how many run on a processing day,
	// and the sheet quantiles of pallets per shift.
	ShiftStartHours   []int
	ShiftHours        int
	ShiftCountWeights []float64
	PalletsPerShift   []seedQuantile

	// Office hours for intake and lock (assumed).
	OfficeOpenMinute, OfficeCloseMinute int
	// Last minute of office hours a truck may arrive at.
	LastArrivalMinute int

	MaxTrucksPerDay   int
	LotsPerTruck      []seedWeighted[int]
	PalletsPerLot     [2]int
	TruckTare         [2]float64
	ScaleNoise        float64
	PalletWeightMean  float64
	PalletWeightSD    float64
	PalletWeightRange [2]float64
	PanelWeight       [2]float64
	TareKinds         []seedTare
	CustomTare        [2]float64
	IRShare           float64
	Clients           []seedWeighted[string]
	WasteCode         string

	// Queue controller (§3.2): the backlog left after a day's processing
	// lands in QueueDays of mean capacity; nothing waits past WeeklyClearDays.
	QueueDays       [2]float64
	WeeklyClearDays int

	Materials []seedMaterial
}

type seedQuantile struct{ P, Value float64 }

// seedTare mirrors the fixture's tareKinds catalog; Kg 0 draws a custom tare.
type seedTare struct {
	Key        string
	Chance, Kg float64
}

type seedWeighted[T any] struct {
	Value  T
	Weight float64
}

// seedMaterial: Share is of all output by mass; Presence is how often the
// material shows up at all; a bin is booked full at a reading in Bin.
type seedMaterial struct {
	Key      string
	Share    float64
	Presence float64
	Bin      [2]float64
}

var feragameSeedProfile = seedProfile{
	Timezone: "Europe/Rome",

	NormalDay:          0.80,
	IntakeOnlyDay:      0.10,
	ProcessingOnlyDay:  0.10,
	MultiDayStopChance: 0.01,
	// The sheet's 5- and 8-day stops would break the weekly clear; kept short.
	MultiDayStopDays: [2]int{2, 3},

	ShiftStartHours:   []int{6, 14, 22},
	ShiftHours:        8,
	ShiftCountWeights: []float64{0.11, 0.35, 0.54},
	PalletsPerShift: []seedQuantile{
		{0, 4}, {0.05, 7}, {0.25, 13}, {0.5, 18}, {0.75, 21}, {0.95, 26}, {1, 30},
	},

	OfficeOpenMinute:  8*60 + 30,
	OfficeCloseMinute: 17*60 + 30,
	LastArrivalMinute: 16 * 60,

	MaxTrucksPerDay: 3,
	LotsPerTruck: []seedWeighted[int]{
		{2, 0.05}, {3, 0.40}, {4, 0.45}, {5, 0.10},
	},
	PalletsPerLot:     [2]int{5, 13},
	TruckTare:         [2]float64{14000, 15000},
	ScaleNoise:        0.01,
	PalletWeightMean:  690,
	PalletWeightSD:    110,
	PalletWeightRange: [2]float64{460, 860},
	PanelWeight:       [2]float64{18, 22},
	TareKinds: []seedTare{
		{"industrial", 0.70, 25}, {"euro", 0.27, 20}, {"custom", 0.03, 0},
	},
	CustomTare: [2]float64{15, 35},
	IRShare:    0.10,
	Clients: []seedWeighted[string]{
		{"CO", 0.22}, {"DA", 0.18}, {"DI", 0.14}, {"EC", 0.08}, {"EF", 0.06},
		{"EM", 0.05}, {"ER", 0.04}, {"HI", 0.04}, {"MI", 0.04}, {"MO", 0.03},
		{"NI", 0.03}, {"PR", 0.03}, {"RE", 0.02}, {"SA", 0.02}, {"SK", 0.02},
	},
	WasteCode: "160214",

	QueueDays:       [2]float64{1, 2},
	WeeklyClearDays: 5,

	Materials: []seedMaterial{
		{"granellaDiVetro2", 0.314, 0.95, [2]float64{1100, 1300}},
		{"plastica", 0.175, 0.95, [2]float64{380, 420}},
		{"granellaDiVetro", 0.162, 0.80, [2]float64{1100, 1300}},
		{"alluminio", 0.146, 0.95, [2]float64{700, 800}},
		{"polvereDiVetro", 0.110, 0.71, [2]float64{1100, 1300}},
		{"polvereDiSilicio", 0.047, 0.50, [2]float64{1150, 1250}},
		{"vetroGrosso", 0.026, 0.08, [2]float64{1100, 1300}},
		{"polvereDiAspirazione", 0.017, 0.21, [2]float64{1100, 1200}},
		{"cavi", 0.005, 0.09, [2]float64{600, 700}},
	},
}

// meanPalletsPerShift integrates the piecewise-linear quantile curve.
func (p seedProfile) meanPalletsPerShift() float64 {
	var mean float64
	for i := 1; i < len(p.PalletsPerShift); i++ {
		a, b := p.PalletsPerShift[i-1], p.PalletsPerShift[i]
		mean += (b.P - a.P) * (a.Value + b.Value) / 2
	}
	return mean
}

func (p seedProfile) meanShiftsPerDay() float64 {
	var total, mean float64
	for i, w := range p.ShiftCountWeights {
		total += w
		mean += w * float64(i+1)
	}
	return mean / total
}

// meanDailyCapacity is pallets per processing day.
func (p seedProfile) meanDailyCapacity() float64 {
	return p.meanShiftsPerDay() * p.meanPalletsPerShift()
}
