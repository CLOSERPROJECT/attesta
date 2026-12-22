package org

import (
	"context"
	"testing"
	"time"
)

func pastInstancesFixture(t *testing.T) (DomainStore, OrgConfig, Scope) {
	t.Helper()
	scope := Scope{Org: "acme", Stream: "main"}
	closedAt := time.Date(2026, 11, 2, 18, 0, 0, 0, time.UTC)
	domain := EmptyDomain()
	domain.JobInstances = []JobInstance{
		{JobID: "intake", ID: "T1", Label: "Truck 1", Closing: Closing{Instance: "T1", At: closedAt}},
		{JobID: "lot_processing", ID: "L1", Label: "Lot 1", Closing: Closing{Instance: "L1", At: closedAt}},
		{JobID: "intake", ID: "T2", Label: "Truck 2", Closing: Closing{Instance: "T2", At: closedAt.Add(time.Hour)}},
		{JobID: "intake", ID: "T3", Label: "Truck 3"},
		{JobID: "intake", ID: "T4", Label: "Truck 4", Closing: Closing{Instance: "T4", At: closedAt.Add(2 * time.Hour)}},
	}
	store := NewMemoryDomainStore()
	if err := store.Put(t.Context(), scope, domain); err != nil {
		t.Fatal(err)
	}
	cfg := OrgConfig{
		Stream: &StreamConfig{Key: "main", Instance: StreamInstance{Job: "intake", Entity: "truck"}},
		Domain: DomainConfig{Entities: map[string]EntityKindSpec{"truck": {Label: &EntityLabel{One: "Camion", Other: "Camion"}}}},
	}
	return store, cfg, scope
}

func pastInstanceIDs(p PastInstances) []string {
	out := make([]string, 0, len(p.Rows))
	for _, row := range p.Rows {
		out = append(out, row.ID)
	}
	return out
}

func TestPresentPastInstancesPagesClosedAnchorInstances(t *testing.T) {
	store, cfg, scope := pastInstancesFixture(t)

	first, err := PresentPastInstances(t.Context(), store, cfg, scope, PastInstancesQuery{Page: 1, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	wantList(t, "first page", pastInstanceIDs(first), "T4", "T2")
	if first.Noun != "Camion" {
		t.Fatalf("Noun = %q, want Camion", first.Noun)
	}
	if first.Page != 1 || first.TotalPages != 2 {
		t.Fatalf("page = %d/%d, want 1/2", first.Page, first.TotalPages)
	}
	if first.Rows[0].ClosedAt.IsZero() || first.Rows[1].ClosedAt.IsZero() {
		t.Fatalf("rows = %+v, want closed stamps only", first.Rows)
	}

	second, err := PresentPastInstances(t.Context(), store, cfg, scope, PastInstancesQuery{Page: 2, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	wantList(t, "second page", pastInstanceIDs(second), "T1")
	if second.Rows[0].Label != "Truck 1" || second.Rows[0].ClosedAt.IsZero() {
		t.Fatalf("closed row = %+v", second.Rows[0])
	}
}

func TestPresentPastInstancesOmitsOpen(t *testing.T) {
	store, cfg, scope := pastInstancesFixture(t)

	got, err := PresentPastInstances(t.Context(), store, cfg, scope, PastInstancesQuery{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range pastInstanceIDs(got) {
		if id == "T3" {
			t.Fatalf("open T3 must be omitted, got %+v", got.Rows)
		}
	}
	if len(got.Rows) != 3 {
		t.Fatalf("got %d rows, want 3 closed intake", len(got.Rows))
	}
}

func TestPresentPastInstancesClampsPage(t *testing.T) {
	store, cfg, scope := pastInstancesFixture(t)

	got, err := PresentPastInstances(t.Context(), store, cfg, scope, PastInstancesQuery{Page: 9, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	if got.Page != 2 {
		t.Fatalf("page = %d, want the last page 2", got.Page)
	}
	wantList(t, "clamped page", pastInstanceIDs(got), "T1")

	got, err = PresentPastInstances(t.Context(), store, cfg, scope, PastInstancesQuery{Page: 0, PageSize: 2})
	if err != nil || got.Page != 1 || len(got.Rows) != 2 {
		t.Fatalf("page 0 = %+v err=%v, want page 1", got, err)
	}
}

func TestPresentPastInstancesDefaultsPageSize(t *testing.T) {
	store, cfg, scope := pastInstancesFixture(t)

	got, err := PresentPastInstances(t.Context(), store, cfg, scope, PastInstancesQuery{Page: 1})
	if err != nil {
		t.Fatal(err)
	}
	if got.Page != 1 || got.TotalPages != 1 || len(got.Rows) != 3 {
		t.Fatalf("default page size = %+v, want all 3 closed intake rows on one page", got)
	}
}

func TestPresentPastInstancesEmptyWithoutDomain(t *testing.T) {
	cfg := OrgConfig{Stream: &StreamConfig{Key: "main", Instance: StreamInstance{Job: "intake"}}}
	got, err := PresentPastInstances(context.Background(), NewMemoryDomainStore(), cfg, Scope{Org: "acme", Stream: "main"}, PastInstancesQuery{Page: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Rows) != 0 || got.Page != 1 || got.TotalPages != 1 {
		t.Fatalf("empty = %+v", got)
	}
	got, err = PresentPastInstances(context.Background(), nil, cfg, Scope{}, PastInstancesQuery{Page: 1})
	if err != nil || len(got.Rows) != 0 {
		t.Fatalf("nil pager = %+v err=%v", got, err)
	}
}

type stubClosedJobInstancePager struct {
	page  []JobInstance
	total int
}

func (s stubClosedJobInstancePager) ListClosedJobInstances(context.Context, Scope, string, int, int) ([]JobInstance, int, error) {
	return s.page, s.total, nil
}

func TestPresentPastInstancesProjectsLeanRowsFromPager(t *testing.T) {
	closedAt := time.Date(2026, 11, 2, 18, 0, 0, 0, time.UTC)
	pager := stubClosedJobInstancePager{
		page: []JobInstance{
			{JobID: "intake", ID: "T9", Label: "Truck 9", Closing: Closing{Instance: "T9", At: closedAt}},
		},
		total: 1,
	}
	cfg := OrgConfig{Stream: &StreamConfig{Key: "main", Instance: StreamInstance{Job: "intake"}}}
	got, err := PresentPastInstances(context.Background(), pager, cfg, Scope{Org: "acme", Stream: "main"}, PastInstancesQuery{Page: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Rows) != 1 || got.Rows[0].ID != "T9" || got.Rows[0].Label != "Truck 9" || !got.Rows[0].ClosedAt.Equal(closedAt) {
		t.Fatalf("lean row = %+v", got.Rows)
	}
}

func TestPresentPastInstancesCarriesHowWorkWasEndedEarly(t *testing.T) {
	closedAt := time.Date(2026, 11, 2, 18, 0, 0, 0, time.UTC)
	pager := stubClosedJobInstancePager{
		page: []JobInstance{
			{JobID: "intake", ID: "T9", Closing: Closing{Instance: "T9", At: closedAt}, Outcome: Outcome{Key: "rejected", Reason: "wet", UserName: "Olga B."}},
			{JobID: "intake", ID: "T8", Closing: Closing{Instance: "T8", At: closedAt}},
		},
		total: 2,
	}
	cfg := OrgConfig{Stream: &StreamConfig{Key: "main", Instance: StreamInstance{Job: "intake"}, Outcomes: map[string]StreamOutcome{"rejected": {Label: "Respinto"}}}}
	got, err := PresentPastInstances(context.Background(), pager, cfg, Scope{Org: "acme", Stream: "main"}, PastInstancesQuery{Page: 1})
	if err != nil {
		t.Fatal(err)
	}
	want := TimelineOutcomeDTO{Label: "Respinto", Reason: "wet", By: "Olga B.", At: "2026-11-02T18:00:00Z", AtHuman: "2 Nov 2026 at 18:00 UTC"}
	if got.Rows[0].Outcome == nil || *got.Rows[0].Outcome != want {
		t.Errorf("ended row outcome = %+v", got.Rows[0].Outcome)
	}
	if got.Rows[1].Outcome != nil {
		t.Errorf("finished row outcome = %+v", got.Rows[1].Outcome)
	}
}
