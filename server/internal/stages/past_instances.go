package stages

import (
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"
	"github.com/CLOSERPROJECT/attesta/server/internal/page"
	"github.com/CLOSERPROJECT/attesta/server/internal/untp"
)

type pastInstancesView struct {
	HeadingKey string
	EmptyKey   string
	Noun       string
	Rows       []pastInstanceRowView
	TotalPages int
	Pagination page.Pagination
}

// pastInstanceRowView is one closed Past instances row. ClosedAt /
// ClosedAtISO carry the Closing stamp (ADR-0020).
type pastInstanceRowView struct {
	InstanceID  string
	Label       string
	DetailHref  string
	ClosedAt    string
	ClosedAtISO string
	// Outcome is nil unless the instance was ended early.
	Outcome *org.TimelineOutcomeDTO
}

// mapPastInstances maps closed-only Past instances (no open branch).
func mapPastInstances(past org.PastInstances, paths stagePaths) *pastInstancesView {
	out := &pastInstancesView{
		HeadingKey: "stream_past_instances_heading",
		EmptyKey:   "stream_past_instances_empty",
		Noun:       past.Noun,
		Rows:       make([]pastInstanceRowView, 0, len(past.Rows)),
		TotalPages: past.TotalPages,
		Pagination: pastInstancesPagination(paths.PastInstances, past.Page, past.TotalPages),
	}
	for _, row := range past.Rows {
		out.Rows = append(out.Rows, pastInstanceRowView{
			InstanceID:  row.ID,
			Label:       pastInstanceRowLabel(row),
			DetailHref:  paths.Instance(row.ID),
			ClosedAt:    page.Timestamp(row.ClosedAt),
			ClosedAtISO: untp.FormatRFC3339UTC(row.ClosedAt),
			Outcome:     row.Outcome,
		})
	}
	return out
}

// pastInstanceRowLabel drops a label that only repeats the instance id.
func pastInstanceRowLabel(row org.PastInstance) string {
	label := strings.TrimSpace(row.Label)
	if label == strings.TrimSpace(row.ID) {
		return ""
	}
	return label
}

// pastInstancesPagination swaps only the Past instances panel, like the
// /my home bands, but pushes the URL so live refresh keeps the page.
func pastInstancesPagination(href func(page int) string, currentPage, totalPages int) page.Pagination {
	currentPage = min(max(currentPage, 1), max(totalPages, 1))
	return page.Pagination{
		AriaLabelKey: "stream_past_instances_pagination", Inline: true, HxTarget: "#" + pastInstancesSectionID, PushURL: true,
	}.Numbered(currentPage, totalPages, href)
}
