package org

import (
	"context"
	"errors"
	"testing"
)

// snapshotDomainStore isolates domainSnapshot's read ordering from the full stores.
type snapshotDomainStore struct {
	DomainStore
	revision    int64
	revisionErr error
	getErr      error
}

func (s snapshotDomainStore) Revision(context.Context, Scope) (int64, error) {
	return s.revision, s.revisionErr
}

func (s snapshotDomainStore) GetOpen(context.Context, Scope) (Domain, error) {
	return Domain{}, s.getErr
}

func TestDomainSnapshotReadErrors(t *testing.T) {
	scope := Scope{Org: "acme", Stream: "main"}
	boom := errors.New("boom")

	if _, _, err := domainSnapshot(t.Context(), snapshotDomainStore{revisionErr: boom}, scope); !errors.Is(err, boom) {
		t.Fatalf("revision error = %v, want boom", err)
	}
	if _, _, err := domainSnapshot(t.Context(), snapshotDomainStore{getErr: boom}, scope); !errors.Is(err, boom) {
		t.Fatalf("get error = %v, want boom", err)
	}

	domain, revision, err := domainSnapshot(t.Context(), snapshotDomainStore{
		revisionErr: ErrNotFound,
		getErr:      ErrNotFound,
	}, scope)
	if err != nil || revision != 0 || len(domain.Entities) != 0 {
		t.Fatalf("missing snapshot = %#v revision=%d err=%v, want empty domain and 0", domain, revision, err)
	}
}
