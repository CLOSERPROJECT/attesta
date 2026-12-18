package main

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
)

const (
	orgStreamTabQueryKey      = "tab"
	orgStreamTabPastInstances = "past-instances"
	orgPastInstancesPageSize  = 10
	orgPastInstancesSectionID = "stream-past-instances"
)

// orgPastInstancesPaths keeps tab and page in the URL so the domain-revision
// refresh, which re-fetches location, lands on the same tab and page.
func orgPastInstancesPaths(workflowPath string) func(page int) string {
	base := strings.TrimSuffix(strings.TrimSpace(workflowPath), "/") + "/"
	return func(page int) string {
		vals := url.Values{}
		vals.Set(orgStreamTabQueryKey, orgStreamTabPastInstances)
		if page > 1 {
			vals.Set("page", strconv.Itoa(page))
		}
		return base + "?" + vals.Encode()
	}
}

func orgPastInstancesTabActive(paths orgStreamPagePaths, q url.Values) bool {
	return paths.PastInstancesHref != nil && q.Get(orgStreamTabQueryKey) == orgStreamTabPastInstances
}

func mapOrgStreamBoardTabs(paths orgStreamPagePaths, pastActive bool) []StreamBoardTabView {
	if paths.PastInstancesHref == nil {
		return nil
	}
	return []StreamBoardTabView{
		{LabelKey: "stream_board_tab_present", Href: paths.BoardHref, Selected: !pastActive},
		{LabelKey: "stream_board_tab_past_instances", Href: paths.PastInstancesHref(1), Selected: pastActive},
	}
}

// mapOrgPastInstancesView maps closed-only Past instances; every row gets the
// closed chip and Closing datetime (no open branch).
func mapOrgPastInstancesView(past org.PastInstances, paths orgStreamPagePaths) *StreamPastInstancesView {
	out := &StreamPastInstancesView{
		HeadingKey: "stream_past_instances_heading",
		EmptyKey:   "stream_past_instances_empty",
		Rows:       make([]StreamPastInstanceRowView, 0, len(past.Rows)),
		TotalPages: past.TotalPages,
		Pagination: buildOrgPastInstancesPagination(paths.PastInstancesHref, past.Page, past.TotalPages),
	}
	for _, row := range past.Rows {
		view := StreamPastInstanceRowView{
			InstanceID:  row.ID,
			Label:       row.Label,
			ClosedAt:    humanReadableTraceabilityTime(row.ClosedAt),
			ClosedAtISO: rfc3339UTC(row.ClosedAt),
		}
		if paths.DetailHref != nil {
			view.DetailHref = paths.DetailHref(row.ID)
		}
		out.Rows = append(out.Rows, view)
	}
	return out
}

// buildOrgPastInstancesPagination swaps only the Past instances panel, like the
// /my home bands, but pushes the URL so live refresh keeps the page.
func buildOrgPastInstancesPagination(href func(page int) string, currentPage, totalPages int) PaginationView {
	totalPages = max(totalPages, 1)
	currentPage = min(max(currentPage, 1), totalPages)
	links := make([]PaginationLink, 0, totalPages)
	for page := 1; page <= totalPages; page++ {
		links = append(links, PaginationLink{Page: page, URL: href(page), IsCurrent: page == currentPage})
	}
	target := "#" + orgPastInstancesSectionID
	return PaginationView{
		AriaLabelKey:    "stream_past_instances_pagination",
		Inline:          true,
		Links:           links,
		HasPreviousPage: currentPage > 1,
		HasNextPage:     currentPage < totalPages,
		PreviousURL:     href(max(currentPage-1, 1)),
		NextURL:         href(min(currentPage+1, totalPages)),
		HxTarget:        target,
		HxSelect:        target,
		PushURL:         true,
	}
}
