package demo

import "testing"

func TestCategoriesSeedPathFromArgs(t *testing.T) {
	for want, args := range map[string][]string{
		"":                 nil,
		"/tmp/custom.yaml": {"--file", "/tmp/custom.yaml"},
		"/tmp/eq.yaml":     {"--file=/tmp/eq.yaml"},
	} {
		if got := categoriesSeedPathFromArgs(args); got != want {
			t.Fatalf("%v gives %q, want %q", args, got, want)
		}
	}
}
