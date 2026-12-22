package org

import (
	"context"
	"fmt"
	"log"
	"time"
)

const fileCleanupBatch = 200

// FileCleanup deletes the uploads that no Submission took (ADR-0027). That includes the
// files of a stream whose Domain was wiped.
type FileCleanup struct {
	Files       FileStore
	Submissions SubmissionFileReader
	Now         func() time.Time
}

// Run makes a pass at once and then every interval, until ctx ends.
func (c FileCleanup) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		deleted, err := c.Pass(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			log.Printf("org: file clean-up stopped, the next one tries again: %v", err)
		}
		if deleted > 0 {
			log.Printf("org: file clean-up deleted %d uploads that no submission took", deleted)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Pass stops at the first error: what cannot be looked up may be in use.
func (c FileCleanup) Pass(ctx context.Context) (deleted int, err error) {
	now := time.Now
	if c.Now != nil {
		now = c.Now
	}
	before := now().Add(-uploadKeptFor)
	var after UploadCursor
	for {
		batch, err := c.Files.ListUploadedBefore(ctx, before, after, fileCleanupBatch)
		if err != nil {
			return deleted, err
		}
		if len(batch) == 0 {
			return deleted, nil
		}
		after = batch[len(batch)-1].cursor()

		idsByScope := map[Scope][]string{}
		for _, u := range batch {
			idsByScope[u.scope()] = append(idsByScope[u.scope()], u.ID)
		}
		for scope, ids := range idsByScope {
			used, err := c.Submissions.FilesInSubmissions(ctx, scope, ids)
			if err != nil {
				return deleted, fmt.Errorf("files in use of %s/%s: %w", scope.Org, scope.Stream, err)
			}
			for _, id := range ids {
				if used[id] {
					continue
				}
				if err := c.Files.Delete(ctx, id); err != nil {
					return deleted, err
				}
				deleted++
			}
		}
	}
}
