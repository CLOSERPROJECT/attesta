package org

import (
	"context"
	"errors"
	"time"
)

// Board is Act now plus History for one Org stream present page.
type Board struct {
	ActNow  ActNow
	History History
}

// PresentBoard is the Org stream present-board entry: load the Open Domain once,
// project Act now, and present History for the query. Path and observer policy
// stay with the caller (op.RoleBlind → observer Act now).
// Passport DigitalLinks are not loaded here — callers may EnrichHistoryDigitalLinks after.
func PresentBoard(ctx context.Context, store DomainStore, cfg OrgConfig, scope Scope, op OperatorIdentity, now time.Time, q HistoryQuery) (Board, error) {
	domain := EmptyDomain()
	var openErr error
	if store != nil {
		loaded, err := store.GetOpen(ctx, scope)
		switch {
		case err == nil:
			domain = loaded
		case errors.Is(err, ErrNotFound):
			// empty Act now
		default:
			openErr = err
		}
	}
	out := Board{ActNow: ProjectActNow(cfg, domain, op)}
	hist, histErr := PresentHistory(ctx, store, cfg, scope, q, now)
	out.History = hist
	if openErr != nil {
		return out, openErr
	}
	return out, histErr
}
