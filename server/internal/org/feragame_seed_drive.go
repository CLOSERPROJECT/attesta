package org

import (
	"context"
	"fmt"
	"maps"
)

// driveFeragameSeed binds FeragameSeedEvents then commits each via commitAt.
// Bind and learn stay plant-local: Config numbering (ADR-0021) mints ids between steps,
// so the plant cannot hand a fully bound list to replayBoundSeedCommits up front.
func driveFeragameSeed(ctx context.Context, c *TaskCommitter, scope Scope, events []FeragameSeedEvent) error {
	d := &feragameSeedDriver{
		trucks:     map[int]string{},
		lots:       map[int]string{},
		containers: map[int]string{},
	}
	for i, ev := range events {
		req, err := d.bindRequest(ev)
		if err != nil {
			return fmt.Errorf("org seed drive event %d %s: %w", i, ev.Request.TaskPath, err)
		}
		res, err := commitAt(ctx, c, scope, ev.At, ev.Op, req)
		if err != nil {
			return fmt.Errorf("org seed drive event %d: %w", i, err)
		}
		if err := d.learn(ev, res); err != nil {
			return fmt.Errorf("org seed drive event %d %s: %w", i, ev.Request.TaskPath, err)
		}
	}
	return nil
}

type feragameSeedDriver struct {
	trucks, lots, containers map[int]string
}

func (d *feragameSeedDriver) bindRequest(ev FeragameSeedEvent) (CommitRequest, error) {
	req := ev.Request
	b := ev.Bind
	if req.Value != nil {
		req.Value = maps.Clone(req.Value)
	} else {
		req.Value = map[string]any{}
	}

	truckID := ""
	if b.Truck != 0 {
		truckID = d.trucks[b.Truck]
	}
	lotID := ""
	if b.Lot != 0 {
		lotID = d.lots[b.Lot]
	}

	switch req.TaskPath {
	case "intake/truckArrive":
		// JobInstanceID minted on commit.
	case "intake/register", "intake/weightCheck":
		if truckID == "" {
			return CommitRequest{}, fmt.Errorf("truck ref %d unknown", b.Truck)
		}
		req.JobInstanceID = truckID
	case "lot_processing/startLot":
		if truckID == "" {
			return CommitRequest{}, fmt.Errorf("truck ref %d unknown", b.Truck)
		}
		if lotID == "" {
			return CommitRequest{}, fmt.Errorf("lot ref %d unknown", b.Lot)
		}
		req.StreamInstanceID = truckID
		req.Value["lotId"] = lotID
	case "lot_processing/weigh":
		if lotID == "" {
			return CommitRequest{}, fmt.Errorf("lot ref %d unknown", b.Lot)
		}
		if b.Pallet < 1 {
			return CommitRequest{}, fmt.Errorf("pallet position %d", b.Pallet)
		}
		req.JobInstanceID = lotID
		req.Value["palletId"] = fmt.Sprintf("%s.%d", lotID, b.Pallet)
	case "lot_processing/markProgress":
		if lotID == "" {
			return CommitRequest{}, fmt.Errorf("lot ref %d unknown", b.Lot)
		}
		req.JobInstanceID = lotID
		progress := map[string]any{}
		for pos, status := range b.Progress {
			progress[fmt.Sprintf("%s.%d", lotID, pos)] = status
		}
		req.Value["progress"] = progress
	case "lot_processing/containerReg":
		if lotID == "" {
			return CommitRequest{}, fmt.Errorf("lot ref %d unknown", b.Lot)
		}
		req.JobInstanceID = lotID
		if b.Continues != 0 {
			prior := d.containers[b.Continues]
			if prior == "" {
				return CommitRequest{}, fmt.Errorf("continues container ref %d unknown", b.Continues)
			}
			req.Value["continuesContainerId"] = prior
		}
	case "lot_processing/closeLot", "lot_processing/lock":
		if lotID == "" {
			return CommitRequest{}, fmt.Errorf("lot ref %d unknown", b.Lot)
		}
		req.JobInstanceID = lotID
	default:
		return CommitRequest{}, fmt.Errorf("unexpected task %q", req.TaskPath)
	}
	return req, nil
}

func (d *feragameSeedDriver) learn(ev FeragameSeedEvent, res CommitResult) error {
	b := ev.Bind
	switch ev.Request.TaskPath {
	case "intake/truckArrive":
		if b.Truck == 0 || res.JobInstanceID == "" {
			return fmt.Errorf("truckArrive minted empty id")
		}
		d.trucks[b.Truck] = res.JobInstanceID
	case "intake/register":
		if b.Lot == 0 {
			return fmt.Errorf("register missing lot bind")
		}
		id, err := d.newEntityID(res.Domain.Kind("lot"), d.lots)
		if err != nil {
			return fmt.Errorf("register lot: %w", err)
		}
		d.lots[b.Lot] = id
	case "lot_processing/containerReg":
		if b.Container == 0 {
			return fmt.Errorf("containerReg missing container bind")
		}
		id, err := d.newEntityID(res.Domain.Kind("container"), d.containers)
		if err != nil {
			return fmt.Errorf("containerReg: %w", err)
		}
		d.containers[b.Container] = id
	}
	return nil
}

func (d *feragameSeedDriver) newEntityID(kind EntityMap, known map[int]string) (string, error) {
	seen := map[string]struct{}{}
	for _, id := range known {
		seen[id] = struct{}{}
	}
	var found string
	for id := range kind {
		if _, ok := seen[id]; ok {
			continue
		}
		if found != "" {
			return "", fmt.Errorf("multiple new ids %q and %q", found, id)
		}
		found = id
	}
	if found == "" {
		return "", fmt.Errorf("no new entity id in Domain")
	}
	return found, nil
}
