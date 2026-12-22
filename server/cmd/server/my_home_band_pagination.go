package main

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

const myHomeBandPageSize = 5

// myHomeBandMeta describes path, aria, and template for one /my home band.
// Section DOM id is derived from Path (e.g. /my/home/your-turn → my-home-your-turn).
type myHomeBandMeta struct {
	Path         string
	AriaLabelKey string
	Template     string
}

func (m myHomeBandMeta) ID() string {
	return myHomeBandSectionID(m.Path)
}

func myHomeBandSectionID(path string) string {
	return strings.ReplaceAll(strings.TrimPrefix(path, "/"), "/", "-")
}

var (
	myHomeYourTurnBand = myHomeBandMeta{
		Path:         "/my/home/your-turn",
		AriaLabelKey: "my_home_pagination_your_turn",
		Template:     "my_home_your_turn",
	}
	myHomeUpcomingBand = myHomeBandMeta{
		Path:         "/my/home/upcoming",
		AriaLabelKey: "my_home_pagination_upcoming",
		Template:     "my_home_upcoming",
	}
	myHomeJoinRequestsBand = myHomeBandMeta{
		Path:         "/my/home/join-requests",
		AriaLabelKey: "my_home_pagination_join_requests",
		Template:     "my_home_join_requests",
	}
	myHomeOrgCreationBand = myHomeBandMeta{
		Path:         "/my/home/org-creation",
		AriaLabelKey: "my_home_pagination_org_creation",
		Template:     "my_home_org_creation",
	}
)

// MyHomeBandPageView holds shared pagination fields for home-band partials.
type MyHomeBandPageView struct {
	Pagination page.Pagination
	TotalPages int
}

// MyHomeYourTurnBandView is the HTMX/page partial for the Your turn band.
type MyHomeYourTurnBandView struct {
	PendingStreamActions []StreamAttentionItem
	MyHomeBandPageView
}

// MyHomeUpcomingBandView is the HTMX/page partial for the Upcoming band.
type MyHomeUpcomingBandView struct {
	UpcomingStreams []StreamUpcomingItem
	MyHomeBandPageView
}

// MyHomeJoinRequestsBandView is the HTMX/page partial for Join-request Attention.
type MyHomeJoinRequestsBandView struct {
	PendingJoinRequests []page.JoinRequestRow
	MyHomeBandPageView
}

// MyHomeOrgCreationBandView is the HTMX/page partial for org-creation Attention.
type MyHomeOrgCreationBandView struct {
	PendingOrgCreationRequests []page.OrganizationRequestRow
	MyHomeBandPageView
}

func normalizeMyHomeBandPage(raw int, totalItems int) int {
	totalPages := 1
	if totalItems > 0 {
		totalPages = (totalItems + myHomeBandPageSize - 1) / myHomeBandPageSize
	}
	if raw < 1 {
		return 1
	}
	if raw > totalPages {
		return totalPages
	}
	return raw
}

func myHomeBandHref(basePath string, page int) string {
	if page < 1 {
		page = 1
	}
	return basePath + "?page=" + strconv.Itoa(page)
}

func paginateMyHomeBand[T any](items []T, page int) (paged []T, currentPage, totalPages int) {
	total := len(items)
	currentPage = normalizeMyHomeBandPage(page, total)
	totalPages = 1
	if total > 0 {
		totalPages = (total + myHomeBandPageSize - 1) / myHomeBandPageSize
	}
	if total == 0 {
		return items, currentPage, totalPages
	}
	start := (currentPage - 1) * myHomeBandPageSize
	end := min(start+myHomeBandPageSize, total)
	return items[start:end], currentPage, totalPages
}

func buildMyHomeBandPagination(basePath, sectionID, ariaLabelKey string, currentPage, totalPages int) page.Pagination {
	if totalPages < 1 {
		totalPages = 1
	}
	links := make([]page.PaginationLink, 0, totalPages)
	for shownPage := 1; shownPage <= totalPages; shownPage++ {
		links = append(links, page.PaginationLink{
			Page:      shownPage,
			URL:       myHomeBandHref(basePath, shownPage),
			IsCurrent: shownPage == currentPage,
		})
	}
	previousPage := max(currentPage-1, 1)
	nextPage := min(currentPage+1, totalPages)
	target := "#" + sectionID
	return page.Pagination{
		AriaLabelKey:    ariaLabelKey,
		Inline:          true,
		Links:           links,
		HasPreviousPage: currentPage > 1,
		HasNextPage:     currentPage < totalPages,
		PreviousURL:     myHomeBandHref(basePath, previousPage),
		NextURL:         myHomeBandHref(basePath, nextPage),
		HxTarget:        target,
		HxSelect:        target,
		PushURL:         false,
	}
}

func buildMyHomeBandPage(meta myHomeBandMeta, currentPage, totalPages int) MyHomeBandPageView {
	return MyHomeBandPageView{
		TotalPages: totalPages,
		Pagination: buildMyHomeBandPagination(meta.Path, meta.ID(), meta.AriaLabelKey, currentPage, totalPages),
	}
}

func buildMyHomeYourTurnBand(items []StreamAttentionItem, page int) MyHomeYourTurnBandView {
	paged, currentPage, totalPages := paginateMyHomeBand(items, page)
	return MyHomeYourTurnBandView{
		PendingStreamActions: paged,
		MyHomeBandPageView:   buildMyHomeBandPage(myHomeYourTurnBand, currentPage, totalPages),
	}
}

func buildMyHomeUpcomingBand(items []StreamUpcomingItem, page int) MyHomeUpcomingBandView {
	paged, currentPage, totalPages := paginateMyHomeBand(items, page)
	return MyHomeUpcomingBandView{
		UpcomingStreams:    paged,
		MyHomeBandPageView: buildMyHomeBandPage(myHomeUpcomingBand, currentPage, totalPages),
	}
}

func buildMyHomeJoinRequestsBand(items []page.JoinRequestRow, page int) MyHomeJoinRequestsBandView {
	paged, currentPage, totalPages := paginateMyHomeBand(items, page)
	return MyHomeJoinRequestsBandView{
		PendingJoinRequests: paged,
		MyHomeBandPageView:  buildMyHomeBandPage(myHomeJoinRequestsBand, currentPage, totalPages),
	}
}

func buildMyHomeOrgCreationBand(items []page.OrganizationRequestRow, page int) MyHomeOrgCreationBandView {
	paged, currentPage, totalPages := paginateMyHomeBand(items, page)
	return MyHomeOrgCreationBandView{
		PendingOrgCreationRequests: paged,
		MyHomeBandPageView:         buildMyHomeBandPage(myHomeOrgCreationBand, currentPage, totalPages),
	}
}

// onlyForHTMX sends a browser that opens a band by itself to the page it belongs to.
func onlyForHTMX(w http.ResponseWriter, r *http.Request) bool {
	if !page.IsHTMX(r) {
		http.Redirect(w, r, page.HomePath, http.StatusFound)
		return false
	}
	return true
}

func (s *Server) renderMyHomeBand(w http.ResponseWriter, r *http.Request, meta myHomeBandMeta, view any) {
	if err := s.site.Render(w, r, meta.Template, view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s stagePages) YourTurn(w http.ResponseWriter, r *http.Request, visitor Verified) {
	if !onlyForHTMX(w, r) {
		return
	}
	items, err := s.ListYourTurn(r.Context(), visitor.User)
	if err != nil {
		page.LogError(r, err, "load stream attention for your-turn band")
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	page := parsePositiveInt(r.URL.Query().Get("page"), 1)
	s.renderMyHomeBand(w, r, myHomeYourTurnBand, buildMyHomeYourTurnBand(items, page))
}

func (s stagePages) Upcoming(w http.ResponseWriter, r *http.Request, visitor Verified) {
	if !onlyForHTMX(w, r) {
		return
	}
	items, err := s.upcomingStreamRows(r.Context(), visitor.User)
	if err != nil {
		page.LogError(r, err, "load upcoming streams for upcoming band")
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	page := parsePositiveInt(r.URL.Query().Get("page"), 1)
	s.renderMyHomeBand(w, r, myHomeUpcomingBand, buildMyHomeUpcomingBand(items, page))
}

func (s stagePages) JoinRequests(w http.ResponseWriter, r *http.Request, visitor Verified) {
	if !onlyForHTMX(w, r) {
		return
	}
	items, err := s.joinAttentionRows(r.Context(), visitor.User)
	if err != nil {
		page.LogError(r, err, "load join attention for join-requests band")
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	page := parsePositiveInt(r.URL.Query().Get("page"), 1)
	s.renderMyHomeBand(w, r, myHomeJoinRequestsBand, buildMyHomeJoinRequestsBand(items, page))
}

func (s stagePages) OrgCreationRequests(w http.ResponseWriter, r *http.Request, visitor Verified) {
	if !onlyForHTMX(w, r) {
		return
	}
	if !visitor.User.IsPlatformAdmin {
		http.NotFound(w, r)
		return
	}
	items := platformAdminOrgCreationRequestRows(r.Context(), s.Server)
	page := parsePositiveInt(r.URL.Query().Get("page"), 1)
	s.renderMyHomeBand(w, r, myHomeOrgCreationBand, buildMyHomeOrgCreationBand(items, page))
}
