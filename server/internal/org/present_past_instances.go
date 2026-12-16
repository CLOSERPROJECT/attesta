package org

import (
	"context"
	"errors"
	"strings"
	"time"
)

const pastInstancesPageSize = 10

// PastInstances is one page of an Org stream's instances, open and closed, for
// the stream page's Past instances tab.
type PastInstances struct {
	Rows       []PastInstance
	Page       int
	TotalPages int
}

// PastInstance is one anchor Job instance. ClosedAt is the Closing stamp
// (ADR-0020); zero while the instance is open.
type PastInstance struct {
	ID       string
	Label    string
	ClosedAt time.Time
}

// PastInstancesQuery selects a page of Past instances. Page is 1-based; page
// size defaults inside PresentPastInstances so callers only pass the URL page.
type PastInstancesQuery struct {
	Page int
	// PageSize overrides the default when > 0 (tests); cmd leaves it zero.
	PageSize int
}

// PresentPastInstances lists page (1-based, clamped to the last page) of the
// anchor Job's instances, newest first. It reads Job instance records only,
// never the Open Domain or the Worklist, so open vs closed is the stored stamp.
func PresentPastInstances(ctx context.Context, store DomainStore, cfg OrgConfig, scope Scope, q PastInstancesQuery) (PastInstances, error) {
	out := PastInstances{Page: 1, TotalPages: 1}
	pageSize := q.PageSize
	if pageSize <= 0 {
		pageSize = pastInstancesPageSize
	}
	if store == nil || cfg.Stream == nil {
		return out, nil
	}
	anchorJob := strings.TrimSpace(cfg.Stream.Instance.Job)
	if anchorJob == "" {
		return out, nil
	}
	page := max(q.Page, 1)
	insts, total, err := store.ListJobInstances(ctx, scope, anchorJob, (page-1)*pageSize, pageSize)
	if errors.Is(err, ErrNotFound) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if total > 0 {
		out.TotalPages = (total + pageSize - 1) / pageSize
	}
	if page > out.TotalPages {
		page = out.TotalPages
		insts, _, err = store.ListJobInstances(ctx, scope, anchorJob, (page-1)*pageSize, pageSize)
		if err != nil {
			return out, err
		}
	}
	out.Page = page
	out.Rows = make([]PastInstance, 0, len(insts))
	for _, inst := range insts {
		out.Rows = append(out.Rows, PastInstance{ID: inst.ID, Label: inst.Label, ClosedAt: inst.Closing.At})
	}
	return out, nil
}
