package org

import (
	"context"
	"time"
)

// commitAt sets TaskCommitter.Now to at for one seedCommit.
func commitAt(ctx context.Context, c *TaskCommitter, scope Scope, at time.Time, op OperatorIdentity, req CommitRequest) (CommitResult, error) {
	c.Now = func() time.Time { return at }
	return seedCommit(ctx, c, scope, op, req)
}
