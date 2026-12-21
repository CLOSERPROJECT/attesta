package org

import (
	"fmt"
	"strings"
	"testing"
)

func traceRec(org, stream, kind, id string, inputs ...*DPPRecord) DPPRecord {
	rec := DPPRecord{
		Org: org, Stream: stream, Kind: kind, SubjectID: id,
		GTIN: "09506000999012", Lot: id, Serial: id, ProductName: kind + " " + id,
		IssuedAt: "2026-12-19T09:00:00Z", DigitalLink: "/01/09506000999012/10/" + id + "/21/" + id,
	}
	for i, up := range inputs {
		rec.Inputs = append(rec.Inputs, PassportInput{
			Field: fmt.Sprintf("in%d", i), Org: up.Org, Stream: up.Stream, Kind: up.Kind,
			SubjectID: up.SubjectID, DigitalLink: up.DigitalLink, GTIN: up.GTIN, Lot: up.Lot,
			Serial: up.Serial, ProductName: up.ProductName, IssuedAt: up.IssuedAt, Digest: "digest-" + up.SubjectID,
		})
	}
	return rec
}

func traceStore(t *testing.T, recs ...DPPRecord) DPPStore {
	t.Helper()
	store := NewMemoryDPPStore()
	for _, r := range recs {
		if err := store.Create(t.Context(), r); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func showAllUsedIn(DPPRecord) bool { return true }

func ptr(r DPPRecord) *DPPRecord { return &r }

func subjects(nodes []*PassportNode) string {
	var out []string
	for _, n := range nodes {
		s := n.Passport.SubjectID
		if n.Seen {
			s += "(seen)"
		}
		if n.Missing {
			s += "(missing)"
		}
		out = append(out, s)
	}
	return strings.Join(out, ",")
}

func TestTraceUpLinearChain(t *testing.T) {
	a := traceRec("o", "s1", "lot", "A")
	b := traceRec("o", "s2", "sample", "B", &a)
	c := traceRec("o", "s3", "report", "C", &b)
	store := traceStore(t, a, b, c)
	tree, err := TracePassports(t.Context(), store, c, TraceUp, TraceLimits{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if tree.Passport.SubjectID != "C" || subjects(tree.Children) != "B" || subjects(tree.Children[0].Children) != "A" {
		t.Fatalf("tree = %#v", tree)
	}
	if got := tree.Children[0].Field; got != "in0" {
		t.Fatalf("field = %q", got)
	}
	if tree.Children[0].Children[0].Passport.Digest != "digest-A" || tree.Passport.Digest == "" {
		t.Fatalf("digests: %#v", tree)
	}
}

func TestTraceUpManyOfOneKindAndSeveralKinds(t *testing.T) {
	l1 := traceRec("a", "reg", "lot", "L1")
	l2 := traceRec("a", "reg", "lot", "L2")
	cert := traceRec("b", "cert", "certificate", "K1")
	out := traceRec("c", "mix", "batch", "O1", &l1, &l2, &cert)
	store := traceStore(t, l1, l2, cert, out)
	tree, err := TracePassports(t.Context(), store, out, TraceUp, TraceLimits{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := subjects(tree.Children); got != "L1,L2,K1" {
		t.Fatalf("children = %s", got)
	}
	if tree.Children[2].Passport.Kind != "certificate" || tree.Children[2].Passport.Org != "b" {
		t.Fatalf("kind/org lost: %#v", tree.Children[2].Passport)
	}
}

func TestTraceUpDiamondRendersSharedAncestorOnce(t *testing.T) {
	root := traceRec("o", "reg", "entry", "E")
	left := traceRec("o", "req", "request", "R1", &root)
	right := traceRec("o", "req", "request", "R2", &root)
	merged := traceRec("o", "out", "batch", "M", &left, &right)
	store := traceStore(t, root, left, right, merged)
	tree, err := TracePassports(t.Context(), store, merged, TraceUp, TraceLimits{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := subjects(tree.Children); got != "R1,R2" {
		t.Fatalf("children = %s", got)
	}
	if got := subjects(tree.Children[0].Children); got != "E" || tree.Children[0].Children[0].Seen {
		t.Fatalf("first occurrence must expand: %s", got)
	}
	ref := tree.Children[1].Children
	if subjects(ref) != "E(seen)" || len(ref[0].Children) != 0 {
		t.Fatalf("second occurrence must be a reference: %s", subjects(ref))
	}
}

func TestTraceUpSharedAncestorExpandsAtFirstRenderedOccurrence(t *testing.T) {
	lot := traceRec("o", "reg", "lot", "L")
	campaign := traceRec("o", "mix", "campaign", "C", &lot)
	out := traceRec("o", "out", "batch", "O", &campaign, &lot)
	store := traceStore(t, lot, campaign, out)
	tree, err := TracePassports(t.Context(), store, out, TraceUp, TraceLimits{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := subjects(tree.Children); got != "C,L(seen)" {
		t.Fatalf("children = %s", got)
	}
	if got := subjects(tree.Children[0].Children); got != "L" {
		t.Fatalf("first rendered occurrence must expand: %s", got)
	}
	if tree.Children[1].Field != "in1" || tree.Children[0].Children[0].Field != "in0" {
		t.Fatalf("fields must stay with their edges: %q %q", tree.Children[1].Field, tree.Children[0].Children[0].Field)
	}
}

func TestTraceUpMovedExpansionKeepsItsSubtree(t *testing.T) {
	root := traceRec("o", "reg", "entry", "E")
	lot := traceRec("o", "reg", "lot", "L", &root)
	campaign := traceRec("o", "mix", "campaign", "C", &lot)
	out := traceRec("o", "out", "batch", "O", &campaign, &lot)
	store := traceStore(t, root, lot, campaign, out)
	tree, err := TracePassports(t.Context(), store, out, TraceUp, TraceLimits{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	moved := tree.Children[0].Children[0]
	if moved.Seen || subjects(moved.Children) != "E" {
		t.Fatalf("moved expansion lost its subtree: %s / %s", subjects(tree.Children[0].Children), subjects(moved.Children))
	}
	if ref := tree.Children[1]; !ref.Seen || len(ref.Children) != 0 {
		t.Fatalf("later occurrence must be a reference: %s", subjects(tree.Children))
	}
}

func TestTraceUpMissingUpstreamIsPlaceholder(t *testing.T) {
	gone := traceRec("o", "reg", "lot", "GONE")
	out := traceRec("o", "out", "batch", "O", &gone)
	store := traceStore(t, out)
	tree, err := TracePassports(t.Context(), store, out, TraceUp, TraceLimits{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := subjects(tree.Children); got != "GONE(missing)" {
		t.Fatalf("children = %s", got)
	}
	child := tree.Children[0]
	if child.Passport.DigitalLink != gone.DigitalLink || child.Passport.Digest != "digest-GONE" {
		t.Fatalf("placeholder lost frozen identity: %#v", child.Passport)
	}
}

func TestTraceIsCycleSafe(t *testing.T) {
	a := traceRec("o", "s", "k", "A")
	b := traceRec("o", "s", "k", "B", &a)
	a.Inputs = []PassportInput{{Org: "o", Stream: "s", SubjectID: "B", DigitalLink: b.DigitalLink}}
	store := traceStore(t, a, b)
	for _, dir := range []TraceDirection{TraceUp, TraceDown} {
		tree, err := TracePassports(t.Context(), store, a, dir, TraceLimits{Depth: 8}, showAllUsedIn)
		if err != nil {
			t.Fatal(err)
		}
		if n := countNodes(&tree); n > 3 {
			t.Fatalf("%s: %d nodes on a 2-cycle", dir, n)
		}
	}
}

func countNodes(n *PassportNode) int {
	total := 1
	for _, c := range n.Children {
		total += countNodes(c)
	}
	return total
}

func TestTraceDepthCap(t *testing.T) {
	a := traceRec("o", "s", "k", "A")
	b := traceRec("o", "s", "k", "B", &a)
	c := traceRec("o", "s", "k", "C", &b)
	d := traceRec("o", "s", "k", "D", &c)
	store := traceStore(t, a, b, c, d)
	tree, err := TracePassports(t.Context(), store, d, TraceUp, TraceLimits{Depth: 2}, nil)
	if err != nil {
		t.Fatal(err)
	}
	deepest := tree.Children[0].Children[0]
	if deepest.Passport.SubjectID != "B" || !deepest.Truncated || len(deepest.Children) != 0 {
		t.Fatalf("depth cap: %#v", deepest)
	}
	if tree.Truncated || tree.Children[0].Truncated {
		t.Fatal("only the node at the cap is truncated")
	}
}

func TestTraceNodeCap(t *testing.T) {
	var ups []*DPPRecord
	var recs []DPPRecord
	for i := 0; i < 10; i++ {
		u := traceRec("o", "reg", "lot", fmt.Sprintf("L%d", i))
		recs = append(recs, u)
		ups = append(ups, ptr(u))
	}
	out := traceRec("o", "out", "batch", "O", ups...)
	store := traceStore(t, append(recs, out)...)
	tree, err := TracePassports(t.Context(), store, out, TraceUp, TraceLimits{Nodes: 4}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := countNodes(&tree); got != 4 || !tree.Truncated {
		t.Fatalf("nodes = %d truncated = %v, want 4 and truncated", got, tree.Truncated)
	}
	clamped := ClampTraceLimits(TraceUp, TraceLimits{Depth: 99, Nodes: 9999})
	if clamped.Depth != defaultTraceUpDepth || clamped.Nodes != maxTraceNodes {
		t.Fatalf("clamp = %#v", clamped)
	}
}

func TestTraceDownListsConsumersAndDedupes(t *testing.T) {
	reg := traceRec("a", "reg", "entry", "E")
	r1 := traceRec("b", "req", "request", "R1", &reg)
	r2 := traceRec("b", "req", "request", "R2", &reg)
	merged := traceRec("c", "out", "batch", "M", &r1, &r2)
	store := traceStore(t, reg, r1, r2, merged)
	tree, err := TracePassports(t.Context(), store, reg, TraceDown, TraceLimits{Depth: 3}, showAllUsedIn)
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.Children) != 2 {
		t.Fatalf("consumers = %s", subjects(tree.Children))
	}
	if tree.Children[0].Field != "in0" {
		t.Fatalf("field = %q", tree.Children[0].Field)
	}
	seenM, expandedM := 0, 0
	for _, c := range tree.Children {
		for _, g := range c.Children {
			if g.Passport.SubjectID != "M" {
				t.Fatalf("grandchild %s", g.Passport.SubjectID)
			}
			if g.Seen {
				seenM++
			} else {
				expandedM++
			}
		}
	}
	if seenM != 1 || expandedM != 1 {
		t.Fatalf("merged consumer: expanded %d, referenced %d", expandedM, seenM)
	}
	oneLevel, err := TracePassports(t.Context(), store, reg, TraceDown, TraceLimits{Depth: 1}, showAllUsedIn)
	if err != nil {
		t.Fatal(err)
	}
	if !oneLevel.Children[0].Truncated || len(oneLevel.Children[0].Children) != 0 {
		t.Fatalf("depth 1 must stop at direct consumers: %#v", oneLevel.Children[0])
	}
}

func TestTraceDownExpandsOnlyNodesWhoseUsedInIsVisible(t *testing.T) {
	reg := traceRec("a", "reg", "entry", "E")
	req := traceRec("b", "req", "request", "R", &reg)
	out := traceRec("c", "out", "batch", "M", &req)
	store := traceStore(t, reg, req, out)

	onlyOrg := func(slug string) func(DPPRecord) bool {
		return func(rec DPPRecord) bool { return rec.Org == slug }
	}
	tree, err := TracePassports(t.Context(), store, reg, TraceDown, TraceLimits{Depth: 3}, onlyOrg("a"))
	if err != nil {
		t.Fatal(err)
	}
	if got := subjects(tree.Children); got != "R" || len(tree.Children[0].Children) != 0 {
		t.Fatalf("member of a sees R but not R's consumers: %#v", tree.Children)
	}
	tree, err = TracePassports(t.Context(), store, reg, TraceDown, TraceLimits{Depth: 3}, func(rec DPPRecord) bool { return rec.Org != "b" })
	if err != nil {
		t.Fatal(err)
	}
	if len(tree.Children) != 1 || len(tree.Children[0].Children) != 0 {
		t.Fatalf("hidden node must not be expanded: %#v", tree.Children)
	}
	tree, err = TracePassports(t.Context(), store, req, TraceDown, TraceLimits{Depth: 3}, onlyOrg("b"))
	if err != nil {
		t.Fatal(err)
	}
	if got := subjects(tree.Children); got != "M" {
		t.Fatalf("member of b sees M: %s", got)
	}
	none, err := TracePassports(t.Context(), store, reg, TraceDown, TraceLimits{Depth: 3}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(none.Children) != 0 {
		t.Fatal("a nil predicate shows no Used in")
	}
}

// Real Commit path: two Passports consume the same two upstream batches.
func TestTraceOverCommittedChain(t *testing.T) {
	h := newChainHarness(t)
	h.putConfig(chainBlend, readChainYAML(t, chainBlendFile))
	h.issueBatch("B1")
	h.issueBatch("B2")
	if _, err := h.receive(map[string]any{"sampleId": "S1", "sourceBatch": chainLink("B1"), "references": []any{chainLink("B2")}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.commit(chainDownstream, CommitRequest{TaskPath: "sample/relink", JobInstanceID: "S1", Value: map[string]any{"result": "ok"}}); err != nil {
		t.Fatal(err)
	}
	if err := h.lock(chainDownstream, "sample/lock", "S1"); err != nil {
		t.Fatal(err)
	}
	open := map[string]any{"campaignId": "C1", "line": "L2", "lots": []any{chainLink("B1"), chainLink("B2")},
		"allocations": []any{map[string]any{"lot": chainLink("B1"), "netKg": 5.0}, map[string]any{"lot": chainLink("B2"), "netKg": 7.0}}}
	if _, err := h.commit(chainBlend, CommitRequest{TaskPath: "campaign/open", Mint: startingNewMint(), Value: open}); err != nil {
		t.Fatal(err)
	}
	if err := h.lock(chainBlend, "campaign/lock", "C1"); err != nil {
		t.Fatal(err)
	}

	campaign, err := h.passports.Get(t.Context(), chainBlend, "C1")
	if err != nil {
		t.Fatal(err)
	}
	up, err := TracePassports(t.Context(), h.passports, campaign, TraceUp, TraceLimits{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := subjects(up.Children); got != "B1,B2" || up.Children[0].Passport.Kind != "batch" || up.Children[0].Field != "lots" {
		t.Fatalf("up = %s %#v", got, up.Children[0])
	}

	down, err := TracePassports(t.Context(), h.passports, h.upstream("B1"), TraceDown, TraceLimits{Depth: 1}, showAllUsedIn)
	if err != nil {
		t.Fatal(err)
	}
	if got := subjects(down.Children); got != "C1,S1" && got != "S1,C1" {
		t.Fatalf("B1 used in %s, want S1 and C1", got)
	}
}

func TestInstancePassportDTOCarriesInputsAndUsedIn(t *testing.T) {
	up := traceRec("a", "reg", "lot", "L")
	mid := traceRec("b", "req", "request", "M", &up)
	down := traceRec("c", "out", "batch", "D", &mid)
	dto := instancePassportDTO(mid, []DPPRecord{down})
	if len(dto.Inputs) != 1 || dto.Inputs[0].SubjectID != "L" || dto.Inputs[0].Field != "in0" || dto.Inputs[0].Org != "a" {
		t.Fatalf("inputs = %#v", dto.Inputs)
	}
	if len(dto.UsedIn) != 1 || dto.UsedIn[0].SubjectID != "D" || dto.UsedIn[0].Field != "in0" || dto.UsedIn[0].DigitalLink != down.DigitalLink {
		t.Fatalf("usedIn = %#v", dto.UsedIn)
	}
	bare := instancePassportDTO(up, nil)
	if bare.Inputs == nil || bare.UsedIn == nil {
		t.Fatal("empty lists must marshal as [], not null")
	}
}
