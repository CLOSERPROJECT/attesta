package org

import (
	"context"
	"fmt"
	"time"
)

// Deterministic Job instance ids for the parallel-truck matrix fixture
// (StageParallelTruckMatrix). SeedDemo no longer stages these; tests that need
// fixed topology (role worklists, Linea occupata, history zoom) call the fixture.
//
//	Truck A (SeedTruckID): intake finished (fullyUnloaded); SeedLoadCOID finished+DPP; SeedLoadDAID open with some pallets weighed.
//	Truck B (SeedTruckBID): intake with SeedTruckBLotID registered, weightCheck still open.
const (
	SeedTruckID     = "261102-1"
	SeedTruckBID    = "261102-2"
	SeedLoadCOID    = "CO-261102-1"
	SeedLoadDAID    = "DA-261102-1"
	SeedTruckBLotID = "DI-261102-1"
)

// StageParallelTruckMatrix wipes then Commits the two-truck demo matrix.
// Test-only topology — not the product SeedDemo / plan-driver path.
func StageParallelTruckMatrix(ctx context.Context, domains DomainStore, configs ConfigStore, passports DPPStore) error {
	scope, err := FeragameScope().Normalize()
	if err != nil {
		return err
	}
	orgID := scope.Org
	if passports != nil {
		if err := passports.DeleteByOrg(ctx, orgID); err != nil {
			return err
		}
	}
	if err := domains.Put(ctx, scope, EmptyDomain()); err != nil {
		return err
	}
	dppStore := passports
	if dppStore == nil {
		dppStore = NewMemoryDPPStore()
	}
	c := &TaskCommitter{
		Domains:    domains,
		Configs:    configs,
		Authorizer: AllowAllAuthorizer{},
		DPPs:       dppStore,
		Now:        func() time.Time { return time.Date(2026, 11, 2, 12, 0, 0, 0, time.UTC) },
	}
	admin := OperatorIdentity{UserID: "seed-admin", Org: orgID, Roles: []string{"administration"}}
	logistic := OperatorIdentity{UserID: "seed-logistic", Org: orgID, Roles: []string{"logistic"}}
	lineOp := OperatorIdentity{UserID: "seed-line", Org: orgID, Roles: []string{"line"}}

	arriveA, err := seedCommit(ctx, c, scope, admin, CommitRequest{
		TaskPath: "intake/truckArrive",
		Value:    map[string]any{"truckWeight": 1000.0},
		Mint:     startingNewMint(),
	})
	if err != nil {
		return err
	}
	if arriveA.JobInstanceID != SeedTruckID {
		return fmt.Errorf("org matrix fixture: truck A id %q, want %q", arriveA.JobInstanceID, SeedTruckID)
	}

	for _, lot := range []struct {
		client, fir string
		pallets     float64
		after       float64
		wantLot     string
	}{
		{"CO", "FIR-SEED-CO", 2, 700, SeedLoadCOID},
		{"DA", "FIR-SEED-DA", 2, 400, SeedLoadDAID},
	} {
		res, err := seedCommit(ctx, c, scope, admin, CommitRequest{
			TaskPath:      "intake/register",
			JobInstanceID: SeedTruckID,
			Value:         seedLotRegisterValue(lot.client, lot.fir, lot.pallets, lot.after),
		})
		if err != nil {
			return err
		}
		if _, ok := res.Domain.Kind("lot")[lot.wantLot]; !ok {
			return fmt.Errorf("org matrix fixture: expected lot %q, got %#v", lot.wantLot, res.Domain.Kind("lot"))
		}
	}

	if _, err := seedCommit(ctx, c, scope, admin, CommitRequest{
		TaskPath:      "intake/weightCheck",
		JobInstanceID: SeedTruckID,
		Value:         map[string]any{},
	}); err != nil {
		return err
	}

	if err := matrixFinishLotWithDPP(ctx, c, scope, logistic, lineOp, admin, SeedLoadCOID, []struct {
		id     string
		weight float64
	}{{SeedLoadCOID + ".1", 125.0}, {SeedLoadCOID + ".2", 100.0}}); err != nil {
		return err
	}

	startedDA, err := seedCommit(ctx, c, scope, logistic, CommitRequest{
		TaskPath:         "lot_processing/startLot",
		Value:            map[string]any{"lotId": SeedLoadDAID},
		Mint:             startingNewMint(),
		StreamInstanceID: SeedTruckID,
	})
	if err != nil {
		return err
	}
	if startedDA.JobInstanceID != SeedLoadDAID {
		return fmt.Errorf("org matrix fixture: lot_processing id %q, want %q", startedDA.JobInstanceID, SeedLoadDAID)
	}
	if _, err := seedCommit(ctx, c, scope, logistic, CommitRequest{
		TaskPath:      "lot_processing/weigh",
		JobInstanceID: SeedLoadDAID,
		Value:         weighValue(SeedLoadDAID+".1", 90.0),
	}); err != nil {
		return err
	}

	arriveB, err := seedCommit(ctx, c, scope, admin, CommitRequest{
		TaskPath: "intake/truckArrive",
		Value:    map[string]any{"truckWeight": 1000.0},
		Mint:     startingNewMint(),
	})
	if err != nil {
		return err
	}
	if arriveB.JobInstanceID != SeedTruckBID {
		return fmt.Errorf("org matrix fixture: truck B id %q, want %q", arriveB.JobInstanceID, SeedTruckBID)
	}
	resB, err := seedCommit(ctx, c, scope, admin, CommitRequest{
		TaskPath:      "intake/register",
		JobInstanceID: SeedTruckBID,
		Value:         seedLotRegisterValue("DI", "FIR-SEED-B-DI", 2, 700),
	})
	if err != nil {
		return err
	}
	if _, ok := resB.Domain.Kind("lot")[SeedTruckBLotID]; !ok {
		return fmt.Errorf("org matrix fixture: expected lot %q, got %#v", SeedTruckBLotID, resB.Domain.Kind("lot"))
	}
	return nil
}

func matrixFinishLotWithDPP(ctx context.Context, c *TaskCommitter, scope Scope, logistic, lineOp, admin OperatorIdentity, lotID string, pallets []struct {
	id     string
	weight float64
}) error {
	started, err := seedCommit(ctx, c, scope, logistic, CommitRequest{
		TaskPath:         "lot_processing/startLot",
		Value:            map[string]any{"lotId": lotID},
		Mint:             startingNewMint(),
		StreamInstanceID: SeedTruckID,
	})
	if err != nil {
		return err
	}
	if started.JobInstanceID != lotID {
		return fmt.Errorf("org matrix fixture: lot_processing id %q, want %q", started.JobInstanceID, lotID)
	}
	progress := map[string]any{}
	for _, row := range pallets {
		if _, err := seedCommit(ctx, c, scope, logistic, CommitRequest{
			TaskPath:      "lot_processing/weigh",
			JobInstanceID: lotID,
			Value:         weighValue(row.id, row.weight),
		}); err != nil {
			return err
		}
		progress[row.id] = "done"
	}
	if _, err := seedCommit(ctx, c, scope, lineOp, CommitRequest{
		TaskPath:      "lot_processing/markProgress",
		JobInstanceID: lotID,
		Value:         map[string]any{"progress": progress},
	}); err != nil {
		return err
	}
	if _, err := seedCommit(ctx, c, scope, logistic, CommitRequest{
		TaskPath:      "lot_processing/containerReg",
		JobInstanceID: lotID,
		Value: map[string]any{
			"material": "polvereDiVetro",
			"weight":   100.0,
		},
	}); err != nil {
		return err
	}
	if _, err := seedCommit(ctx, c, scope, logistic, CommitRequest{
		TaskPath:      "lot_processing/closeLot",
		JobInstanceID: lotID,
		Value:         map[string]any{},
	}); err != nil {
		return err
	}
	if _, err := seedCommit(ctx, c, scope, admin, CommitRequest{
		TaskPath:      "lot_processing/lock",
		JobInstanceID: lotID,
		Value:         map[string]any{"ack": true},
	}); err != nil {
		return err
	}
	return nil
}
