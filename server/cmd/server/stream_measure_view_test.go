package main

import (
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

func TestFormatQuantity(t *testing.T) {
	cases := []struct {
		name   string
		v      float64
		unit   org.MeasureUnit
		locale string
		want   string
	}{
		{"kg over the floor shows tonnes", 4800, org.MeasureUnitKg, "en", "4.8 t"},
		{"a few hundred kg is a fraction of a tonne", 412, org.MeasureUnitKg, "en", "0.4 t"},
		{"under 100 kg stays in kg", 85, org.MeasureUnitKg, "en", "85 kg"},
		{"kg keeps one decimal below the floor", 85.46, org.MeasureUnitKg, "en", "85.5 kg"},
		{"the floor itself is tonnes", 100, org.MeasureUnitKg, "en", "0.1 t"},
		{"zero is kg", 0, org.MeasureUnitKg, "en", "0 kg"},
		{"thousands group in en", 1234500, org.MeasureUnitKg, "en", "1,234.5 t"},
		{"thousands group in it", 1234500, org.MeasureUnitKg, "it", "1.234,5 t"},
		{"it decimal comma", 412, org.MeasureUnitKg, "it", "0,4 t"},
		{"tonne units convert for the floor", 0.05, org.MeasureUnitTonne, "en", "50 kg"},
		{"tonne units over the floor", 4.8, org.MeasureUnitTonne, "en", "4.8 t"},
		{"ratio is a whole percent", 0.734, org.MeasureUnitPercent, "en", "73%"},
		{"ratio rounds", 0.8149, org.MeasureUnitPercent, "it", "81%"},
		{"a count has no unit", 3, "", "en", "3"},
		{"a fractional count keeps two decimals", 2.456, "", "en", "2.46"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatQuantity(tc.v, tc.unit, tc.locale); got != tc.want {
				t.Fatalf("formatQuantity(%v, %q, %q) = %q, want %q", tc.v, tc.unit, tc.locale, got, tc.want)
			}
		})
	}
}

func TestMapMeasureValuesUndefinedDashAndSlices(t *testing.T) {
	got := mapMeasureValues([]org.MeasureValue{
		{Key: "resa", Label: "Resa", Unit: org.MeasureUnitPercent, Defined: false},
		{
			Key: "recuperato", Label: "Recuperato", Unit: org.MeasureUnitKg, Value: 450, Defined: true,
			Slices: []org.MeasureSlice{
				{Key: "glass", Label: "Glass", Palette: "cyan", Value: 300, Share: 2.0 / 3},
				{Key: "mystery", Label: "mystery", Value: 150, Share: 1.0 / 3},
			},
		},
	}, "en")
	if got[0].Value != "—" || len(got[0].Slices) != 0 || got[0].Key != "resa" {
		t.Fatalf("undefined ratio = %#v", got[0])
	}
	slices := got[1].Slices
	if got[1].Value != "0.5 t" || len(slices) != 2 {
		t.Fatalf("recuperato = %#v", got[1])
	}
	if slices[0].Palette != "cyan" || slices[0].Value != "0.3 t" || slices[0].Share != "67%" || slices[0].Width != 66.7 {
		t.Fatalf("glass slice = %#v", slices[0])
	}
	if slices[1].Palette != "fallback" || slices[1].Width != 33.3 {
		t.Fatalf("a slice without a catalog color falls back, got %#v", slices[1])
	}
}

func TestMapMeasureValuesRestSliceKeepsNoPalette(t *testing.T) {
	got := mapMeasureValues([]org.MeasureValue{{
		Key: "recuperato", Unit: org.MeasureUnitKg, Value: 300, Defined: true,
		Slices: []org.MeasureSlice{{Label: "Non recuperato", Value: 700, Share: 0.7, Rest: true}},
	}}, "en")
	if s := got[0].Slices[0]; !s.Rest || s.Palette != "" || s.Width != 70 {
		t.Fatalf("rest slice = %#v", s)
	}
}
