package org

import "testing"

func TestFormatQuantity(t *testing.T) {
	cases := []struct {
		name      string
		v         float64
		unit      MeasureUnit
		locale    string
		precision QuantityPrecision
		want      string
	}{
		{"kg over the floor shows tonnes", 4800, MeasureUnitKg, "en", QuantityCompact, "4.8 t"},
		{"a few hundred kg is a fraction of a tonne", 412, MeasureUnitKg, "en", QuantityCompact, "0.4 t"},
		{"under 100 kg stays in kg", 85, MeasureUnitKg, "en", QuantityCompact, "85 kg"},
		{"kg keeps one decimal below the floor", 85.46, MeasureUnitKg, "en", QuantityCompact, "85.5 kg"},
		{"the floor itself is tonnes", 100, MeasureUnitKg, "en", QuantityCompact, "0.1 t"},
		{"zero is kg", 0, MeasureUnitKg, "en", QuantityCompact, "0 kg"},
		{"thousands group in en", 1234500, MeasureUnitKg, "en", QuantityCompact, "1,234.5 t"},
		{"thousands group in it", 1234500, MeasureUnitKg, "it", QuantityCompact, "1.234,5 t"},
		{"it decimal comma", 412, MeasureUnitKg, "it", QuantityCompact, "0,4 t"},
		{"tonne units convert for the floor", 0.05, MeasureUnitTonne, "en", QuantityCompact, "50 kg"},
		{"tonne units over the floor", 4.8, MeasureUnitTonne, "en", QuantityCompact, "4.8 t"},
		{"ratio is a whole percent", 0.734, MeasureUnitPercent, "en", QuantityCompact, "73%"},
		{"ratio rounds", 0.8149, MeasureUnitPercent, "it", QuantityCompact, "81%"},
		{"a count has no unit", 3, "", "en", QuantityCompact, "3"},
		{"a fractional count keeps two decimals", 2.456, "", "en", QuantityCompact, "2.46"},

		{"exact kg never prints tonnes", 4850, MeasureUnitKg, "it", QuantityExact, "4.850 kg"},
		{"exact tonnes convert to kg", 1.2, MeasureUnitTonne, "en", QuantityExact, "1,200 kg"},
		{"exact kg keeps one decimal", 85.46, MeasureUnitKg, "en", QuantityExact, "85.5 kg"},
		{"exact ratio is a whole percent", 0.853, MeasureUnitPercent, "it", QuantityExact, "85%"},
		{"exact count has no unit", 3, "", "en", QuantityExact, "3"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := FormatQuantity(tc.v, tc.unit, tc.locale, tc.precision); got != tc.want {
				t.Fatalf("FormatQuantity(%v, %q, %q, %d) = %q, want %q", tc.v, tc.unit, tc.locale, tc.precision, got, tc.want)
			}
		})
	}
}
