package stages

import (
	"math"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/palette"
)

// measureView is one measure, formatted for the viewer's locale. Slices split a
// `by` measure; Noun names what one slice is, set on breakdown headings only.
type measureView struct {
	Key    string
	Label  string
	Value  string
	Noun   string
	Slices []measureSliceView
}

// measureSliceView is one stacked-bar segment. Width is its percent of the bar;
// Share is the same figure formatted for the viewer.
type measureSliceView struct {
	Label   string
	Palette string
	Value   string
	Share   string
	Width   float64
	// Rest is the neutral remainder slice, which has no palette.
	Rest bool
}

func mapMeasureValues(values []org.MeasureValue, locale string) []measureView {
	out := make([]measureView, 0, len(values))
	for _, m := range values {
		view := measureView{Key: m.Key, Label: m.Label, Value: org.UndefinedMeasure}
		if m.Defined {
			view.Value = org.FormatQuantity(m.Value, m.Unit, locale, org.QuantityCompact)
		}
		for _, s := range m.Slices {
			hue := s.Palette
			if hue == "" && !s.Rest {
				hue = palette.Fallback
			}
			view.Slices = append(view.Slices, measureSliceView{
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
