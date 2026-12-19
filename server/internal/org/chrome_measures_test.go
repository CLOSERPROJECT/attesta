package org

import "testing"

func TestChromeMeasureReadsIgnoresCommentApostrophe(t *testing.T) {
	got := chromeMeasureReads("/* the lot's total */ $measures.netto")
	if len(got) != 1 || got[0] != "netto" {
		t.Fatalf("reads = %v, want [netto]", got)
	}
}
