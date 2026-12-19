package org

import (
	"math"

	"golang.org/x/text/language"
	"golang.org/x/text/message"
	"golang.org/x/text/number"
)

type QuantityPrecision int

const (
	QuantityCompact QuantityPrecision = iota
	QuantityExact
)

// massKgFloor keeps a legend from showing 0.0 t.
const massKgFloor = 100

const UndefinedMeasure = "—"

// FormatQuantity prints a measure's value for a locale. Compact reads mass in tonnes
// from massKgFloor kilograms up; Exact always prints kilograms and never tonnes.
func FormatQuantity(v float64, unit MeasureUnit, locale string, p QuantityPrecision) string {
	pr := message.NewPrinter(language.Make(locale))
	switch unit {
	case MeasureUnitPercent:
		return pr.Sprint(number.Percent(v, number.MaxFractionDigits(0)))
	case MeasureUnitKg, MeasureUnitTonne:
		kg := v
		if unit == MeasureUnitTonne {
			kg = v * 1000
		}
		if p == QuantityExact || math.Abs(kg) < massKgFloor {
			return pr.Sprint(number.Decimal(kg, number.MaxFractionDigits(1))) + " kg"
		}
		return pr.Sprint(number.Decimal(kg/1000, number.MinFractionDigits(1), number.MaxFractionDigits(1))) + " t"
	}
	return pr.Sprint(number.Decimal(v, number.MaxFractionDigits(2)))
}
