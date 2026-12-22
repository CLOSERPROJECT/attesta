package main

import (
	"math"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/palette"
)

func mapMeasureValues(values []org.MeasureValue, locale string) []StreamMeasureView {
	out := make([]StreamMeasureView, 0, len(values))
	for _, m := range values {
		view := StreamMeasureView{Key: m.Key, Label: m.Label, Value: org.UndefinedMeasure}
		if m.Defined {
			view.Value = org.FormatQuantity(m.Value, m.Unit, locale, org.QuantityCompact)
		}
		for _, s := range m.Slices {
			hue := s.Palette
			if hue == "" && !s.Rest {
				hue = palette.Fallback
			}
			view.Slices = append(view.Slices, StreamMeasureSliceView{
				Label:   s.Label,
				Palette: hue,
				Value:   org.FormatQuantity(s.Value, m.Unit, locale, org.QuantityCompact),
				Share:   org.FormatQuantity(s.Share, org.MeasureUnitPercent, locale, org.QuantityCompact),
				Width:   math.Round(s.Share*1000) / 10,
				Rest:    s.Rest,
			})
		}
		out = append(out, view)
	}
	return out
}

func formatProgress(p org.MeasureProgress, locale string) string {
	return org.FormatQuantity(p.Done, "", locale, org.QuantityCompact) + "/" + org.FormatQuantity(p.Total, "", locale, org.QuantityCompact) + " " + p.Label
}

// StreamMeasureView is one measure, formatted for the viewer's locale. Slices split a
// `by` measure; Noun names what one slice is, set on breakdown headings only.
type StreamMeasureView struct {
	Key    string
	Label  string
	Value  string
	Noun   string
	Slices []StreamMeasureSliceView
}

// StreamMeasureSliceView is one stacked-bar segment. Width is its percent of the bar;
// Share is the same figure formatted for the viewer.
type StreamMeasureSliceView struct {
	Label   string
	Palette string
	Value   string
	Share   string
	Width   float64
	// Rest is the neutral remainder slice, which has no palette.
	Rest bool
}
