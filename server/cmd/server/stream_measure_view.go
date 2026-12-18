package main

import (
	"math"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/palette"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"golang.org/x/text/number"
)

// massKgFloor is where a mass reads in tonnes: under it the figure keeps its kilograms,
// so a legend never shows 0.0 t.
const massKgFloor = 100

const undefinedMeasure = "—"

// formatQuantity prints a measure's value for a locale. Mass shows tonnes with one
// decimal, or kilograms below massKgFloor; a ratio shows a whole percent.
func formatQuantity(v float64, unit org.MeasureUnit, locale string) string {
	p := message.NewPrinter(language.Make(locale))
	switch unit {
	case org.MeasureUnitPercent:
		return p.Sprint(number.Percent(v, number.MaxFractionDigits(0)))
	case org.MeasureUnitKg, org.MeasureUnitTonne:
		kg := v
		if unit == org.MeasureUnitTonne {
			kg = v * 1000
		}
		if math.Abs(kg) < massKgFloor {
			return p.Sprint(number.Decimal(kg, number.MaxFractionDigits(1))) + " kg"
		}
		return p.Sprint(number.Decimal(kg/1000, number.MinFractionDigits(1), number.MaxFractionDigits(1))) + " t"
	}
	return p.Sprint(number.Decimal(v, number.MaxFractionDigits(2)))
}

func mapMeasureValues(values []org.MeasureValue, locale string) []StreamMeasureView {
	out := make([]StreamMeasureView, 0, len(values))
	for _, m := range values {
		view := StreamMeasureView{Key: m.Key, Label: m.Label, Value: undefinedMeasure}
		if m.Defined {
			view.Value = formatQuantity(m.Value, m.Unit, locale)
		}
		for _, s := range m.Slices {
			hue := s.Palette
			if hue == "" && !s.Rest {
				hue = palette.Fallback
			}
			view.Slices = append(view.Slices, StreamMeasureSliceView{
				Label:   s.Label,
				Palette: hue,
				Value:   formatQuantity(s.Value, m.Unit, locale),
				Share:   formatQuantity(s.Share, org.MeasureUnitPercent, locale),
				Width:   math.Round(s.Share*1000) / 10,
				Rest:    s.Rest,
			})
		}
		out = append(out, view)
	}
	return out
}

// formatProgress prints a member's "done/total label".
func formatProgress(p org.MeasureProgress, locale string) string {
	return formatQuantity(p.Done, "", locale) + "/" + formatQuantity(p.Total, "", locale) + " " + p.Label
}
