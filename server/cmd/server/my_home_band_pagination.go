package main

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"

	"github.com/CLOSERPROJECT/attesta/server/internal/access"
)

const bandPageSize = 5

// homeBand describes path, aria, and template for one /my home band.
// Section DOM id is derived from Path (e.g. /my/home/your-turn → my-home-your-turn).
type homeBand struct {
	Path         string
	AriaLabelKey string
	Template     string
}

func (m homeBand) ID() string {
	return homeBandID(m.Path)
}

func homeBandID(path string) string {
	return strings.ReplaceAll(strings.TrimPrefix(path, "/"), "/", "-")
}

var (
	homeYourTurn = homeBand{
		Path:         "/my/home/your-turn",
		AriaLabelKey: "my_home_pagination_your_turn",
		Template:     "my_home_your_turn",
	}
	homeUpcoming = homeBand{
		Path:         "/my/home/upcoming",
		AriaLabelKey: "my_home_pagination_upcoming",
		Template:     "my_home_upcoming",
	}
	homeJoinRequests = homeBand{
		Path:         "/my/home/join-requests",
		AriaLabelKey: "my_home_pagination_join_requests",
		Template:     "my_home_join_requests",
	}
	homeOrgCreation = homeBand{
		Path:         "/my/home/org-creation",
		AriaLabelKey: "my_home_pagination_org_creation",
		Template:     "my_home_org_creation",
	}
)

type bandPageView struct {
	Pagination page.Pagination
	TotalPages int
}

type yourTurnBandView struct {
	PendingStreamActions []yourTurnItem
	bandPageView
}

type upcomingBandView struct {
	UpcomingStreams []upcomingItem
	bandPageView
}

type joinRequestsBandView struct {
	PendingJoinRequests []page.JoinRequestRow
	bandPageView
}

type orgCreationBandView struct {
	PendingOrgCreationRequests []page.OrganizationRequestRow
	bandPageView
}

func clampBandPage(raw int, totalItems int) int {
	totalPages := 1
	if totalItems > 0 {
		totalPages = (totalItems + bandPageSize - 1) / bandPageSize
	}
	if raw < 1 {
		return 1
	}
	if raw > totalPages {
		return totalPages
	}
	return raw
}

func bandHref(basePath string, page int) string {
	if page < 1 {
		page = 1
	}
	return basePath + "?page=" + strconv.Itoa(page)
}

func paginateBand[T any](items []T, page int) (paged []T, currentPage, totalPages int) {
	total := len(items)
	currentPage = clampBandPage(page, total)
	totalPages = 1
	if total > 0 {
		totalPages = (total + bandPageSize - 1) / bandPageSize
	}
	if total == 0 {
		return items, currentPage, totalPages
	}
	start := (currentPage - 1) * bandPageSize
	end := min(start+bandPageSize, total)
	return items[start:end], currentPage, totalPages
}

func buildBandPagination(basePath, sectionID, ariaLabelKey string, currentPage, totalPages int) page.Pagination {
	return page.Pagination{AriaLabelKey: ariaLabelKey, Inline: true, HxTarget: "#" + sectionID}.
		Numbered(currentPage, totalPages, func(number int) string { return bandHref(basePath, number) })
}

func buildBandPage(meta homeBand, currentPage, totalPages int) bandPageView {
	return bandPageView{
		TotalPages: totalPages,
		Pagination: buildBandPagination(meta.Path, meta.ID(), meta.AriaLabelKey, currentPage, totalPages),
	}
}

func buildYourTurnBand(items []yourTurnItem, page int) yourTurnBandView {
	paged, currentPage, totalPages := paginateBand(items, page)
	return yourTurnBandView{
		PendingStreamActions: paged,
		bandPageView:         buildBandPage(homeYourTurn, currentPage, totalPages),
	}
}

func buildUpcomingBand(items []upcomingItem, page int) upcomingBandView {
	paged, currentPage, totalPages := paginateBand(items, page)
	return upcomingBandView{
		UpcomingStreams: paged,
		bandPageView:    buildBandPage(homeUpcoming, currentPage, totalPages),
	}
}

func buildJoinRequestsBand(items []page.JoinRequestRow, page int) joinRequestsBandView {
	paged, currentPage, totalPages := paginateBand(items, page)
	return joinRequestsBandView{
		PendingJoinRequests: paged,
		bandPageView:        buildBandPage(homeJoinRequests, currentPage, totalPages),
	}
}

func buildOrgCreationBand(items []page.OrganizationRequestRow, page int) orgCreationBandView {
	paged, currentPage, totalPages := paginateBand(items, page)
	return orgCreationBandView{
		PendingOrgCreationRequests: paged,
		bandPageView:               buildBandPage(homeOrgCreation, currentPage, totalPages),
	}
}

func bandPage(r *http.Request) int {
	return page.Number(r.URL.Query().Get("page"), 1)
}

// onlyForHTMX sends a browser that opens a band by itself to the page it belongs to.
func onlyForHTMX(w http.ResponseWriter, r *http.Request) bool {
	if !page.IsHTMX(r) {
		http.Redirect(w, r, page.HomePath, http.StatusFound)
		return false
	}
	return true
}

func (s stagePages) renderBand(w http.ResponseWriter, r *http.Request, meta homeBand, view any) {
	if err := s.site.Render(w, r, meta.Template, view); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (s stagePages) YourTurn(w http.ResponseWriter, r *http.Request, visitor access.Verified) {
	if !onlyForHTMX(w, r) {
		return
	}
	items, err := s.listYourTurn(r.Context(), visitor.User)
	if err != nil {
		page.LogError(r, err, "load stream attention for your-turn band")
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	s.renderBand(w, r, homeYourTurn, buildYourTurnBand(items, bandPage(r)))
}

func (s stagePages) Upcoming(w http.ResponseWriter, r *http.Request, visitor access.Verified) {
	if !onlyForHTMX(w, r) {
		return
	}
	items, err := s.listUpcoming(r.Context(), visitor.User)
	if err != nil {
		page.LogError(r, err, "load upcoming streams for upcoming band")
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	s.renderBand(w, r, homeUpcoming, buildUpcomingBand(items, bandPage(r)))
}

func (s stagePages) JoinRequests(w http.ResponseWriter, r *http.Request, visitor access.Verified) {
	if !onlyForHTMX(w, r) {
		return
	}
	items, err := s.joinAttentionRows(r.Context(), visitor.User)
	if err != nil {
		page.LogError(r, err, "load join attention for join-requests band")
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	s.renderBand(w, r, homeJoinRequests, buildJoinRequestsBand(items, bandPage(r)))
}

func (s stagePages) OrgCreationRequests(w http.ResponseWriter, r *http.Request, visitor access.Verified) {
	if !onlyForHTMX(w, r) {
		return
	}
	if !visitor.User.IsPlatformAdmin {
		http.NotFound(w, r)
		return
	}
	items := s.organizationRequestRows(r.Context())
	s.renderBand(w, r, homeOrgCreation, buildOrgCreationBand(items, bandPage(r)))
}
