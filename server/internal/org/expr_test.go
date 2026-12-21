package org

import (
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"
)

func inParallel(t *testing.T, workers, rounds int, fn func(worker int) error) {
	t.Helper()
	var wg sync.WaitGroup
	for w := range workers {
		wg.Go(func() {
			for range rounds {
				if err := fn(w); err != nil {
					t.Error(err)
					return
				}
			}
		})
	}
	wg.Wait()
}

// A built-in called without its argument reads the evaluation context. The library keeps
// that context on the function, so a shared function answers with another evaluation's data.
func TestExprImpliedContextStaysWithItsEvaluation(t *testing.T) {
	inParallel(t, 8, 2000, func(worker int) error {
		facts := map[string]any{"v": fmt.Sprintf("w%d", worker)}
		got, err := evaluateExpr(`v.$uppercase()`, facts, nil)
		if want := fmt.Sprintf("W%d", worker); err != nil || got != want {
			return fmt.Errorf("worker %d: got %v, %v; want %s", worker, got, err, want)
		}
		return nil
	})
}

func TestExprParallelEvaluation(t *testing.T) {
	exprs := map[string]any{
		`$count(items[n > 1])`:                                     2,
		`($f := $sum; $f(items.n))`:                                float64(6),
		`$map(items, function($i){ $string($i.n) })`:               []any{"1", "2", "3"},
		`$join($map(items.n, $string), "-")`:                       "1-2-3",
		`items.n ~> $sum()`:                                        float64(6),
		`$exists($now()) and $exists($millis())`:                   true,
		`$sort(items, function($a, $b){ $a.n < $b.n })[0].n = 3`:   true,
		`$lookup($sift({"a": $k}, function($v){ $v = "x" }), "a")`: "x",
	}
	facts := map[string]any{"items": []any{
		map[string]any{"n": 1.0}, map[string]any{"n": 2.0}, map[string]any{"n": 3.0},
	}}
	inParallel(t, 8, 50, func(int) error {
		for expr, want := range exprs {
			got, err := evaluateExpr(expr, facts, ExprBindings{"k": "x"})
			if err != nil || !reflect.DeepEqual(got, want) {
				return fmt.Errorf("%s = %#v, %v; want %#v", expr, got, err, want)
			}
		}
		return nil
	})
}

func TestExprBindingWinsOverBuiltin(t *testing.T) {
	got, err := evaluateExpr(`$count & $string(1)`, nil, ExprBindings{"count": "mine"})
	if err != nil || got != "mine1" {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestCompiledExprAppliesFunctionOnEveryEval(t *testing.T) {
	for expr, want := range map[string]any{
		`n ~> $sum()`: float64(3),
		`$join(["x", "y"] ~> $append(tag), "-") & $sep`: "x-y-t!",
	} {
		c, err := compileExpr(expr, ExprBindings{"sep": "!"})
		if err != nil {
			t.Fatal(err)
		}
		for i := range 3 {
			got, err := c.eval(map[string]any{"n": []any{1.0, 2.0}, "tag": "t"})
			if err != nil || got != want {
				t.Fatalf("%s, eval %d = %v, %v; want %v", expr, i+1, got, err, want)
			}
		}
	}
}

func TestExprClockIsReadAtEachEvaluation(t *testing.T) {
	for _, expr := range []string{`$millis()`, `$now()`} {
		first, err := evaluateExpr(expr, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
		if second, err := evaluateExpr(expr, nil, nil); err != nil || second == first {
			t.Fatalf("%s stood still: %v then %v, %v", expr, first, second, err)
		}
	}
}

func TestExprIsParsedOnce(t *testing.T) {
	const expr = `$k & "-parsed-once"`
	first, err := parseExpr(expr)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := parseExpr(expr); err != nil || again != first {
		t.Fatalf("parsed again: %p then %p, %v", first, again, err)
	}
	for _, bad := range []string{`$k &`, `$k &`} {
		if _, err := parseExpr(bad); err == nil {
			t.Fatalf("%q compiled", bad)
		}
	}
}

func TestExprVariableDoesNotOutliveItsEvaluation(t *testing.T) {
	const expr = `$exists($kept) ? $kept : "unbound"`
	for _, step := range []struct {
		bindings ExprBindings
		want     string
	}{
		{ExprBindings{"kept": "a"}, "a"},
		{nil, "unbound"},
		{ExprBindings{"kept": "b"}, "b"},
		{ExprBindings{"other": "c"}, "unbound"},
	} {
		got, err := evaluateExpr(expr, nil, step.bindings)
		if err != nil || got != step.want {
			t.Fatalf("with %v: got %v, %v; want %s", step.bindings, got, err, step.want)
		}
	}
}

// A block assigns its own variables; the next evaluation of the shared parse must not see them.
func TestExprAssignmentDoesNotOutliveItsEvaluation(t *testing.T) {
	const expr = `($before := $exists($mine); $mine := v; {"before": $before, "v": $mine})`
	for _, v := range []string{"a", "b"} {
		got, err := evaluateExpr(expr, map[string]any{"v": v}, nil)
		if want := map[string]any{"before": false, "v": v}; err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("got %#v, %v; want %#v", got, err, want)
		}
	}
}
