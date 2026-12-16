package org

import (
	"context"
	"fmt"
)

// driveFeragameSeed binds FeragameSeedEvents then commits each via commitAt.
// Bind and learn stay plant-local (feragame_seed_bind.go): Config numbering
// (ADR-0021) mints ids between steps, so the plant cannot hand a fully bound
// list to replayBoundSeedCommits up front.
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

// stageFeragamePlannedDomain is the Feragame plant seed entry: plan then drive.
func stageFeragamePlannedDomain(ctx context.Context, c *TaskCommitter, scope Scope, plan FeragameSeedPlanParams) error {
	events, err := planFeragame(plan)
	if err != nil {
		return err
	}
	return driveFeragameSeed(ctx, c, scope, events)
}
