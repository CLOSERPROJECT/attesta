package org

import (
	"context"
	"strings"
	"testing"
)

// TestEmbeddedChainTraces walks every shipped demo's Passport DAG with the
// trace the public page and /chain route use. It reads chain shape from the
// replayed data only, so a new chain demo is covered without editing it.
func TestEmbeddedChainTraces(t *testing.T) {
	ctx := context.Background()
	set, dpps := seedEmbeddedChains(t)
	for _, demo := range set.Demos {
		t.Run(demo.File, func(t *testing.T) {
			if len(demo.Steps) == 0 {
				t.Skip("no steps")
			}
			assertDemoTraces(t, ctx, dpps, demo)
		})
	}
}

func assertDemoTraces(t *testing.T, ctx context.Context, dpps DPPStore, demo ChainDemo) {
	t.Helper()
	var sources []PassportSource
	seenSource := map[PassportSource]bool{}
	for _, s := range demo.Steps {
		src := PassportSource{Org: s.Org, Stream: s.Stream}
		if !seenSource[src] {
			seenSource[src] = true
			sources = append(sources, src)
		}
	}
	issued := listAllPassports(t, ctx, dpps, sources)
	if len(issued) == 0 {
		t.Fatal("demo issued no Passport")
	}
	last := demo.Steps[len(demo.Steps)-1]
	lastPage, err := dpps.List(ctx, PassportQuery{Sources: []PassportSource{{Org: last.Org, Stream: last.Stream}}, Limit: 1})
	if err != nil || len(lastPage.Items) == 0 {
		t.Fatalf("last step's stream %s/%s issued no Passport (%v)", last.Org, last.Stream, err)
	}
	root := lastPage.Items[0]

	// A Passport nothing in the demo consumes is a chain end: the root, or a
	// branch the chain deliberately leaves open (a retained sample, an older
	// device). Tracing from each end covers every branch the demo wrote.
	consumed := map[string]bool{}
	for _, rec := range issued {
		for _, in := range rec.Inputs {
			consumed[traceKey(summarizeInput(in))] = true
		}
	}
	ends := []DPPRecord{root}
	for _, rec := range issued {
		if rec.DigitalLink != root.DigitalLink && !consumed[traceKey(summarizePassport(rec, ""))] {
			ends = append(ends, rec)
		}
	}

	reached := map[string]PassportSummary{}
	for _, end := range ends {
		tree, err := TracePassports(ctx, dpps, end, TraceUp, TraceLimits{}, nil)
		if err != nil {
			t.Fatalf("trace up from %s: %v", end.SubjectID, err)
		}
		expanded := map[string]int{}
		walkTrace(&tree, func(n *PassportNode) {
			if n.Missing {
				t.Errorf("trace from %s: missing upstream %s", end.SubjectID, n.Passport.DigitalLink)
			}
			if n.Truncated {
				t.Errorf("trace from %s: cap truncated below %s", end.SubjectID, n.Passport.DigitalLink)
			}
			reached[traceKey(n.Passport)] = n.Passport
			if !n.Seen {
				expanded[traceKey(n.Passport)]++
			}
		})
		for link, n := range expanded {
			if n > 1 {
				t.Errorf("trace from %s: %s expanded %d times, want once plus Seen refs", end.SubjectID, link, n)
			}
		}
	}
	for _, rec := range issued {
		if _, ok := reached[traceKey(summarizePassport(rec, ""))]; !ok {
			t.Errorf("issued Passport %s/%s %s is on no upstream trace of the demo", rec.Org, rec.Stream, rec.SubjectID)
		}
	}

	for _, src := range demoPassportFromSources(demo) {
		found := false
		for _, p := range reached {
			if p.Org == src.Org && p.Stream == src.Stream {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("passportFrom %s/%s: no Passport of that stream on the trace", src.Org, src.Stream)
		}
	}

	first := issued[0]
	for _, rec := range issued {
		if rec.IssuedAt < first.IssuedAt {
			first = rec
		}
	}
	if !downstreamReaches(t, ctx, dpps, first, root) {
		t.Errorf("downstream trace from first Passport %s never reaches root %s", first.SubjectID, root.SubjectID)
	}
}

func listAllPassports(t *testing.T, ctx context.Context, dpps DPPStore, sources []PassportSource) []DPPRecord {
	t.Helper()
	var all []DPPRecord
	cursor := ""
	for {
		page, err := dpps.List(ctx, PassportQuery{Sources: sources, Cursor: cursor, Limit: 200})
		if err != nil {
			t.Fatal(err)
		}
		all = append(all, page.Items...)
		if page.Next == "" {
			return all
		}
		cursor = page.Next
	}
}

func walkTrace(n *PassportNode, visit func(*PassportNode)) {
	visit(n)
	for _, c := range n.Children {
		walkTrace(c, visit)
	}
}

// downstreamReaches follows consumers past the default depth cap by re-rooting
// at every node the cap truncated, so deep chains are checked end to end.
func downstreamReaches(t *testing.T, ctx context.Context, dpps DPPStore, from, target DPPRecord) bool {
	t.Helper()
	queue := []DPPRecord{from}
	started := map[string]bool{}
	for len(queue) > 0 {
		start := queue[0]
		queue = queue[1:]
		if started[start.DigitalLink] {
			continue
		}
		started[start.DigitalLink] = true
		tree, err := TracePassports(ctx, dpps, start, TraceDown, TraceLimits{}, showAllUsedIn)
		if err != nil {
			t.Fatalf("trace down from %s: %v", start.SubjectID, err)
		}
		found := false
		walkTrace(&tree, func(n *PassportNode) {
			if n.Passport.DigitalLink == target.DigitalLink {
				found = true
			}
			if n.Truncated {
				rec, err := dpps.Get(ctx, Scope{Org: n.Passport.Org, Stream: n.Passport.Stream}, n.Passport.SubjectID)
				if err != nil {
					t.Fatalf("resolve truncated %s: %v", n.Passport.SubjectID, err)
				}
				queue = append(queue, rec)
			}
		})
		if found {
			return true
		}
	}
	return false
}

// demoPassportFromSources lists the streams a demo takes inputs from via
// {passportFrom: "<org>/<stream>[/<kind>]"}, wherever the ref sits in a value.
func demoPassportFromSources(demo ChainDemo) []PassportSource {
	var out []PassportSource
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			if ref, ok := x["passportFrom"].(string); ok {
				if parts := strings.Split(ref, "/"); len(parts) >= 2 {
					out = append(out, PassportSource{Org: parts[0], Stream: parts[1]})
				}
			}
			for _, e := range x {
				walk(e)
			}
		case []any:
			for _, e := range x {
				walk(e)
			}
		}
	}
	for _, s := range demo.Steps {
		walk(s.Values)
	}
	return out
}
