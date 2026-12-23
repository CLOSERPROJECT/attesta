package stages

import (
	"testing"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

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
