package main

// PublicStreamCardOrgView is one participating organization avatar on a public stream card.
type PublicStreamCardOrgView struct {
	Name     string
	Initials string
}

// StartStreamInstanceView is the view model for templates/components/start_stream_instance.html.
type StartStreamInstanceView struct {
	StartAction string
	CardTrigger bool
}

// ManagedPublicStreamCardView wraps a public stream card with its start button.
type ManagedPublicStreamCardView struct {
	Card        PublicStreamCardView
	Key         string
	Startable   bool
	StartAction string
}

// StreamTaxonomyOptionView is one option in a taxonomy filter select.
type StreamTaxonomyOptionView struct {
	Value    string
	Label    string
	IconURL  string
	Selected bool
}

// StreamTaxonomyFilterView is the view model for
// templates/components/stream_taxonomy_filter.html.
type StreamTaxonomyFilterView struct {
	FormID              string
	Action              string
	CatalogTargetID     string
	ResultsTargetID     string
	CategoryOptions     []StreamTaxonomyOptionView
	SubCategoryOptions  []StreamTaxonomyOptionView
	ShowUncategorized   bool
	AllCategoriesActive bool
	UncategorizedActive bool
	SubCategoryDisabled bool
}

// StreamTaxonomyResultsView is the independently swappable card-grid region.
type StreamTaxonomyResultsView struct {
	ID           string
	Streams      []ManagedPublicStreamCardView
	EmptyHintKey string
}

// StreamTaxonomyCatalogView contains the filter and its results region.
type StreamTaxonomyCatalogView struct {
	ID      string
	Filter  StreamTaxonomyFilterView
	Results StreamTaxonomyResultsView
}

// MyHomeStreamGroupView is one taxonomy (or Uncategorized) block on /my.
// CategoryName/CategoryIconURL are always set; ShowCategoryHeader is true only
// on the first non-empty subcategory under a category so the h2 is not repeated.
type MyHomeStreamGroupView struct {
	CategoryName           string
	CategoryIconURL        string
	CategorySlug           string
	SubCategorySlug        string
	SubCategoryName        string
	SubCategoryIconURL     string
	SubCategoryDescription string
	AnchorID               string
	ShowCategoryHeader     bool
	Uncategorized          bool
	Streams                []ManagedPublicStreamCardView
}

// PublicStreamCardView is the view model for templates/components/public_stream_card.html.
type PublicStreamCardView struct {
	Name              string
	Description       string
	Href              string // empty keeps a non-link article
	InstanceCount     int
	ActiveCount       int
	AllCompleted      bool // true when there are instances and none is active
	StepCount         int
	RoleCount         int
	OrganizationCount int
	Organizations     []PublicStreamCardOrgView
}

// CategorySidebarLeafView is one link of category_sidebar. With PartialURL, HTMX swaps
// the streams of the home in place; without JavaScript the link still works.
type CategorySidebarLeafView struct {
	// ID brings the keyboard focus back to the link after a swap.
	ID         string
	Slug       string
	Name       Message
	IconURL    string
	Active     bool
	Href       string
	PartialURL string
	PushURL    string
	Count      *CategorySidebarCountView
}

// CategorySidebarCountView shows no number for zero, which only a screen reader hears.
type CategorySidebarCountView struct {
	Number int
	Spoken Message
}

// CategorySidebarCategoryView is one accordion category in category_sidebar.
type CategorySidebarCategoryView struct {
	Slug          string
	Name          Message
	IconURL       string
	Expanded      bool
	Count         *CategorySidebarCountView
	SubCategories []CategorySidebarLeafView
}

// CategorySidebarView is the root for templates/components/category_sidebar.html.
type CategorySidebarView struct {
	TitleKey      string
	CloseTargetID string // popover id for mobile drawer close; empty = no close control
	All           *CategorySidebarLeafView
	Categories    []CategorySidebarCategoryView
}

// StreamPageTabView is one tab link on the Org stream page.
type StreamPageTabView struct {
	Key      string
	LabelKey string
	Href     string
	Selected bool
}

// StreamActNowView is the Org present-board Act now section on the stream home page.
type StreamActNowView struct {
	Groups   []StreamActNowGroupView
	EmptyKey string
}

// StreamActNowGroupView is the instances that share a standing for the viewer. HeadingKey
// is empty for the one list a viewer with no roles sees.
type StreamActNowGroupView struct {
	HeadingKey string
	Later      bool
	Cards      []StreamActNowCardView
}

// StreamActNowCardView is one open instance card on Act now; the whole card links to the
// instance timeline when Href is set.
type StreamActNowCardView struct {
	InstanceID  string
	Noun        string
	MemberCount int
	MemberNoun  string
	Totals      []StreamMeasureView
	Members     []StreamActNowMemberView
	ForYou      []StreamActNowTaskView
	Later       bool
	Href        string
}

// StreamActNowMemberView is one chip: Status is done | todo | upcoming | active, Progress is
// formatted for the viewer and empty when the member has none.
type StreamActNowMemberView struct {
	ID       string
	Status   string
	Progress string
}

// StreamActNowTaskView is one For you pill; Count shows only above 1.
type StreamActNowTaskView struct {
	Title string
	Count int
}

// StreamHistoryView is the Org present-board History (Storico) section: one view at a
// time, rows (paged) or totals (over a range).
type StreamHistoryView struct {
	HeadingKey  string
	EmptyKey    string
	QueryBase   string // WorkflowPath for hx-get / links
	ViewOptions []StreamHistoryViewOptionView
	View        string // rows | totals
	// Rows view: the table's headers and legend, then its rows, split measures first.
	IDHeading   string
	SplitHeads  []string
	ScalarHeads []string
	Legend      []StreamMeasureSliceView
	Rows        []StreamHistoryRowView
	MoreHref    string // empty when no further rows remain
	// Totals view: every shown measure as a tile, the split ones again as breakdowns.
	Totals     []StreamMeasureView
	Breakdowns []StreamMeasureView
	Count      int
	CountNoun  string
	Range      string
	Ranges     []StreamHistoryRangeView
	From       string
	To         string
}

// StreamHistoryViewOptionView is one History view control (rows|totals).
type StreamHistoryViewOptionView struct {
	Key      string // rows | totals
	Label    string // Config view label (verbatim; never a message key)
	Selected bool
	Href     string
}

// StreamHistoryRangeView is one range preset of the totals view.
type StreamHistoryRangeView struct {
	Key      string
	LabelKey string
	Selected bool
}

// StreamHistoryRowView is one closed entity. Href is its stream instance's timeline,
// DPPHref its Digital Link (empty until issued).
type StreamHistoryRowView struct {
	ID      string
	Href    string
	Day     string
	DPPHref string
	Split   []StreamMeasureView
	Scalar  []StreamMeasureView
}

// StreamMeasureView is one measure, formatted for the viewer's locale. Slices split a
// `by` measure; Noun names what one slice is, set on breakdown headings only.
type StreamMeasureView struct {
	Key    string
	Label  string
	Value  string
	Noun   string
	Slices []StreamMeasureSliceView
}

// StreamMeasureSliceView is one stacked-bar segment. Width is its percent of the bar;
// Share is the same figure formatted for the viewer.
type StreamMeasureSliceView struct {
	Label   string
	Palette string
	Value   string
	Share   string
	Width   float64
	// Rest is the neutral remainder slice, which has no palette.
	Rest bool
}

// StreamPastInstancesView is the Org stream page Past instances tab: one page
// of the stream's closed anchor instances.
type StreamPastInstancesView struct {
	HeadingKey string
	EmptyKey   string
	Noun       string
	Rows       []StreamPastInstanceRowView
	TotalPages int
	Pagination PaginationView
}

// StreamPastInstanceRowView is one closed Past instances row. ClosedAt /
// ClosedAtISO carry the Closing stamp (ADR-0020).
type StreamPastInstanceRowView struct {
	InstanceID  string
	Label       string
	DetailHref  string
	ClosedAt    string
	ClosedAtISO string
}

// StepSummaryView is the view model for templates/components/stream_step_summary.html.
type StepSummaryView struct {
	StepID       string
	Title        string
	SubstepCount int
}

// TimelineSubmissionView is one Domain Submission summary under an Org timeline accordion.
type TimelineSubmissionView struct {
	Timestamp      string
	TimestampHuman string
	UserID         string
}

// TimelineSubstep is one row in the stream timeline accordion.
type TimelineSubstep struct {
	SubstepID     string
	Title         string
	Status        string // an Org Task status (ADR-0018)
	Actionable    bool   // a Task to do now
	SubmitMany    bool
	BlockedReason string
	Href          string // empty where the viewer cannot open the Task
	Submissions   []TimelineSubmissionView
}

// TimelineStep groups substeps under a blueprint step in the stream timeline.
type TimelineStep struct {
	Summary  StepSummaryView
	Expanded bool
	Substeps []TimelineSubstep
	Rows     []TimelineRowGroup // set on each-steps, instead of Substeps
}

// BackLinkView is the view model for templates/components/back_link.html.
type BackLinkView struct {
	Href     string
	LabelKey string
}

// BreadcrumbItem is one crumb in templates/components/breadcrumbs.html.
type BreadcrumbItem struct {
	Label   Message
	Href    string
	Current bool // true => last crumb; still a link, with aria-current="page"
}

// BreadcrumbsView is the view model for templates/components/breadcrumbs.html.
type BreadcrumbsView struct {
	Items []BreadcrumbItem
}

// PaginationLink is one page number control in templates/components/pagination.html.
type PaginationLink struct {
	Page      int
	URL       string
	IsCurrent bool
}

// PaginationView is the view model for templates/components/pagination.html.
// Empty HxTarget means plain links (no HTMX attributes). PushURL emits hx-push-url when HTMX is active.
type PaginationView struct {
	AriaLabelKey    string
	Inline          bool
	Links           []PaginationLink
	HasPreviousPage bool
	HasNextPage     bool
	PreviousURL     string
	NextURL         string
	HxTarget        string
	HxSelect        string
	PushURL         bool
}

// paginationLinkAttrsView is the data for templates/components/pagination.html
// define "pagination_link_attrs" (URL + parent PaginationView).
type paginationLinkAttrsView struct {
	URL  string
	View PaginationView
}

func paginationLinkAttrs(url string, view PaginationView) paginationLinkAttrsView {
	return paginationLinkAttrsView{URL: url, View: view}
}

// RolePillView is one palette-colored pill in templates/components/role_pill_row.html.
type RolePillView struct {
	Label   string
	Palette string
}

// RolePillRowView is the view model for templates/components/role_pill_row.html.
// Size is "" (default), "sm", or "lg". Class is an optional extra class on the row (e.g. "u-m-0").
type RolePillRowView struct {
	Pills    []RolePillView
	LabelKey string
	Size     string
	Class    string
}

// OrgPendingRowView is the view model for templates/components/org_pending_row.html.
// Shared main content for pending join requests and pending invites (list-row-main stack).
type OrgPendingRowView struct {
	Email        string
	Roles        RolePillRowView
	DateLabelKey string
	Date         string
}

// AdminConsoleNavItem is one soft-nav link in templates/components/admin_console.html.
type AdminConsoleNavItem struct {
	Href         string
	TitleKey     string
	Icon         string // template name, e.g. "icon-building-grid"
	Active       bool
	HasAttention bool
}

// AdminConsoleView is the view model for templates/components/admin_console.html.
// MainTemplate is executed via the render func with MainData as the dot.
type AdminConsoleView struct {
	ID            string // default "admin-console" when empty
	NavLabelKey   string
	NavHeadingKey string // label above the soft-nav
	NavItems      []AdminConsoleNavItem
	MainTemplate  string
	MainData      any
}

// RolesPickerOption is one selectable role in templates/components/roles_picker.html.
type RolesPickerOption struct {
	Slug     string
	Name     string
	Palette  string
	Selected bool
}

// RolesPickerView is the view model for templates/components/roles_picker.html.
type RolesPickerView struct {
	Options          []RolesPickerOption
	RequireSelection bool
}

func rolesPickerFromRoles(roles []Role, requireSelection bool) RolesPickerView {
	options := make([]RolesPickerOption, 0, len(roles))
	for _, role := range organizationCatalogRoles(roles) {
		options = append(options, RolesPickerOption{
			Slug:    role.Slug,
			Name:    role.Name,
			Palette: role.Palette,
		})
	}
	return RolesPickerView{Options: options, RequireSelection: requireSelection}
}

func rolesPickerFromOrgAdminOptions(options []OrgAdminRoleOption, requireSelection bool) RolesPickerView {
	out := make([]RolesPickerOption, 0, len(options))
	for _, option := range options {
		if isOrgAdminRoleSlug(option.Slug) {
			continue
		}
		out = append(out, RolesPickerOption{
			Slug:     option.Slug,
			Name:     option.Name,
			Palette:  option.Palette,
			Selected: option.Selected,
		})
	}
	return RolesPickerView{Options: out, RequireSelection: requireSelection}
}
