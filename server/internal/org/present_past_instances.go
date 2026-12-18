package org

import (
	"context"
	"errors"
	"strings"
	"time"
)

const pastInstancesPageSize = 10

// PastInstances is one page of an Org stream's closed anchor instances for the
// stream page's Past instances tab.
type PastInstances struct {
	// Noun is the anchor instance entity's singular label (e.g. Camion), one per page.
	Noun       string
	Rows       []PastInstance
	Page       int
	TotalPages int
}

// PastInstance is one closed anchor Job instance. ClosedAt is the Closing stamp
// (ADR-0020).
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

// ClosedJobInstancePager is the store port PresentPastInstances needs: paged
// closed Job instance records. DomainStore satisfies it.
type ClosedJobInstancePager interface {
	ListClosedJobInstances(ctx context.Context, scope Scope, jobID string, offset, limit int) (page []JobInstance, total int, err error)
}

// PresentPastInstances lists page (1-based, clamped to the last page) of the
// anchor Job's closed instances, newest first. It reads closed Job instance
// records only, never the Open Domain or the Worklist. Rows are projected lean
// here; the pager still returns storage-shaped instances.
func PresentPastInstances(ctx context.Context, pager ClosedJobInstancePager, cfg OrgConfig, scope Scope, q PastInstancesQuery) (PastInstances, error) {
	out := PastInstances{Page: 1, TotalPages: 1}
	pageSize := q.PageSize
	if pageSize <= 0 {
		pageSize = pastInstancesPageSize
	}
	if pager == nil || cfg.Stream == nil {
		return out, nil
	}
	out.Noun = EntityNouns(cfg, cfg.Stream.Instance.Entity).One
	anchorJob := strings.TrimSpace(cfg.Stream.Instance.Job)
	if anchorJob == "" {
		return out, nil
	}
	page := max(q.Page, 1)
	insts, total, err := pager.ListClosedJobInstances(ctx, scope, anchorJob, (page-1)*pageSize, pageSize)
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
		insts, _, err = pager.ListClosedJobInstances(ctx, scope, anchorJob, (page-1)*pageSize, pageSize)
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
