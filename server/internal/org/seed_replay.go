package org

import (
	"context"
	"fmt"
	"time"
)

// BoundSeedCommit is one Task Commit whose Request is already fully resolved
// (JobInstanceID, StreamInstanceID, and Value ids filled). Plant binders that
// need Config-minted ids between steps call commitAt one event at a time.
type BoundSeedCommit struct {
	At  time.Time
	Op  OperatorIdentity
	Req CommitRequest
}

// replayBoundSeedCommits runs bound commits in order with each At as TaskCommitter.Now.
// It does not resolve planner refs — that stays with the plant seed adapter.
func replayBoundSeedCommits(ctx context.Context, c *TaskCommitter, scope Scope, steps []BoundSeedCommit) ([]CommitResult, error) {
	out := make([]CommitResult, 0, len(steps))
	for i, step := range steps {
		res, err := commitAt(ctx, c, scope, step.At, step.Op, step.Req)
		if err != nil {
			return out, fmt.Errorf("org seed replay step %d: %w", i, err)
		}
		out = append(out, res)
	}
	return out, nil
}

// commitAt sets TaskCommitter.Now to at for one seedCommit.
func commitAt(ctx context.Context, c *TaskCommitter, scope Scope, at time.Time, op OperatorIdentity, req CommitRequest) (CommitResult, error) {
	c.Now = func() time.Time { return at }
	return seedCommit(ctx, c, scope, op, req)
}
