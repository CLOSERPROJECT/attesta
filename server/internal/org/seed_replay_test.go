package org

import (
	"testing"
	"time"
)

func TestReplayBoundSeedCommitsClocksWithoutPlantBind(t *testing.T) {
	c, domains, _ := testTaskCommitter(t, AllowAllAuthorizer{})
	scope := FeragameScope()
	rome := mustLoc("Europe/Rome")
	at := time.Date(2026, 11, 17, 10, 0, 0, 0, rome)

	results, err := replayBoundSeedCommits(t.Context(), c, scope, []BoundSeedCommit{{
		At: at,
		Op: OperatorIdentity{UserID: "seed-admin", Org: scope.Org, Roles: []string{"administration"}},
		Req: CommitRequest{
			TaskPath: "intake/truckArrive",
			Value:    map[string]any{"truckWeight": 16000.0},
			Mint:     startingNewMint(),
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 || results[0].JobInstanceID == "" {
		t.Fatalf("results = %#v, want one minted truck", results)
	}
	// Numbering uses the commit's plant day (ADR-0021).
	wantPrefix := "261117-"
	if id := results[0].JobInstanceID; len(id) < len(wantPrefix) || id[:len(wantPrefix)] != wantPrefix {
		t.Fatalf("truck id = %q, want prefix %q (clocked Now)", id, wantPrefix)
	}
	open, err := domains.GetOpen(t.Context(), scope)
	if err != nil {
		t.Fatal(err)
	}
	if len(open.Kind("truck")) != 1 {
		t.Fatalf("trucks = %#v", open.Kind("truck"))
	}
}
