package main

import (
	"time"
)

// StreamCardView is the view model for templates/components/stream_card.html.
type StreamCardView struct {
	Key               string
	Name              string
	Description       string
	Counts            WorkflowProcessCounts
	HasUserTurn       bool
	CanClone          bool
	CanEdit           bool
	EditAction        string
	EditRequiresPurge bool
	CanDelete         bool
	DeleteReasonKey   string
	DeleteAction      string
}

// PublicStreamCardOrgView is one participating organization avatar on a public stream card.
type PublicStreamCardOrgView struct {
	Name     string
	LogoURL  string
	Initials string
}

// StartStreamInstanceView is the view model for templates/components/start_stream_instance.html.
type StartStreamInstanceView struct {
	DialogID    string
	StartAction string
	ReturnPath  string
	CardTrigger bool
	// Direct skips the name dialog (Org Play → POST then redirect to /app/{stream}/new).
	Direct bool
}

// ManagedPublicStreamCardView wraps a public stream card with optional /my management actions.
type ManagedPublicStreamCardView struct {
	Card              PublicStreamCardView
	Key               string
	CanClone          bool
	CanEdit           bool
	EditAction        string
	EditRequiresPurge bool
	CanDelete         bool
	DeleteReasonKey   string
	DeleteAction      string
	Startable         bool
	StartAction       string
	ReturnPath        string
	StartDirect       bool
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
	Name                  string
	Description           string
	Href                  string // /streams/:key when set; empty keeps a non-link article
	PassportEnabled       bool
	InstanceCount         int
	ActiveCount           int  // active instances (dashboard Active: not done, not terminated)
	AllCompleted          bool // true when T>=1 and no active instances (settled)
	StepCount             int
	RoleCount             int
	OrganizationCount     int // total orgs before avatar truncation
	Organizations         []PublicStreamCardOrgView
	OrganizationsOverflow int // count beyond the first four avatars; 0 when none
}

// PublicStreamRunView is one recent completed DPP run on the public stream page.
type PublicStreamRunView struct {
	CompletedAt    string
	CompletedAtISO string
	DigitalLink    string
}

// PublicStreamPageView is the view model for templates/pages/public_stream.html.
type PublicStreamPageView struct {
	PageBase
	HomeHref      string
	Header        PublicStreamCardView
	Start         *StartStreamInstanceView
	Organizations []PublicStreamCardOrgView
	RecentRuns    []PublicStreamRunView
	Blueprint     StreamInstanceDetailView
}

// CategorySidebarLeafView is one subcategory row in category_sidebar.
// If Href is set, render an anchor; otherwise render an HTMX button using PartialURL/PushURL.
type CategorySidebarLeafView struct {
	Slug       string
	Name       Message
	IconURL    string
	Active     bool
	Href       string // /my anchors, e.g. #cat-supply-chain--procurement
	PartialURL string // public home HTMX get
	PushURL    string // public home hx-push-url
}

// CategorySidebarCategoryView is one accordion category in category_sidebar.
type CategorySidebarCategoryView struct {
	Slug          string
	Name          Message
	IconURL       string
	Expanded      bool
	SubCategories []CategorySidebarLeafView
}

// CategorySidebarView is the root for templates/components/category_sidebar.html.
type CategorySidebarView struct {
	TitleKey      string
	CloseTargetID string // popover id for mobile drawer close; empty = no close control
	Categories    []CategorySidebarCategoryView
}

// PublicHomeStreamResultsView is the HTMX swap target for landing stream cards.
type PublicHomeStreamResultsView struct {
	Streams                []ManagedPublicStreamCardView
	CreateStreamHref       string
	CategoryName           string
	CategoryIconURL        string
	SubCategoryName        string
	SubCategoryIconURL     string
	SubCategoryDescription string
}

// WorkflowProcessCounts holds process status totals shown on a stream card.
type WorkflowProcessCounts struct {
	NotStarted int
	Started    int
	Terminated int
}

// StreamInstanceCard is the view model for templates/components/stream_instance_card.html.
type StreamInstanceCard struct {
	ID                 string
	Name               string
	Status             string
	DetailHref         string
	CreatedAt          string
	CreatedAtISO       string
	CreatedAtTime      time.Time
	DoneSubsteps       int
	TotalSubsteps      int
	Percent            int
	LastNotarizedAt    string
	LastNotarizedAtISO string
	LastDigestShort    string
}

// StreamBoardTabView is one tab link on the Org stream page.
type StreamBoardTabView struct {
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

// SubstepRoleBadge is a role pill on a substep body (preview/result modes).
type SubstepRoleBadge struct {
	ID      string
	Label   string
	Palette string
}

// SubstepRoleOption is a selectable role in termination / multi-role forms.
type SubstepRoleOption struct {
	Slug  string
	Label string
}

// SubstepKV is a flattened submitted value row on a completed substep body.
type SubstepKV struct {
	Key   string
	Value string
}

// SubstepAttachmentView is a file attachment on a substep body.
type SubstepAttachmentView struct {
	AttachmentID string
	Key          string
	Filename     string
	URL          string
	PreviewURL   string
	PreviewKind  string
	SHA256       string
}

// StepSummaryView is the view model for templates/components/stream_step_summary.html.
type StepSummaryView struct {
	StepID           string
	Title            string
	OrganizationName string
	OrgLogoURL       string
	HideOrgMark      bool
	CompletedAt      string
	CompletedAtHuman string
	SubstepCount     int
}

// SubstepBodyMode is the render mode for templates/components/substep_body.html.
type SubstepBodyMode string

const (
	SubstepBodyModePreview    SubstepBodyMode = "preview"
	SubstepBodyModeActionable SubstepBodyMode = "actionable"
	SubstepBodyModeResult     SubstepBodyMode = "result"
	SubstepBodyModeMessage    SubstepBodyMode = "message"
)

// SubstepBodyView is the view model for templates/components/substep_body.html.
type SubstepBodyView struct {
	WorkflowKey    string
	WorkflowPath   string // stream path base (no trailing slash); complete form posts under this
	ProcessID      string
	SubstepID      string
	Title          string
	Description    string
	Role           string
	RoleBadges     []SubstepRoleBadge
	MatchingRoles  []SubstepRoleOption
	RoleLabel      string
	Palette        string
	InputKey       string
	InputType      string
	FormSchema     string
	FormUISchema   string
	Status         string
	Mode           SubstepBodyMode
	DoneAt         string
	DoneAtISO      string
	DoneBy         string
	DoneRole       string
	Values         []SubstepKV
	Attachments    []SubstepAttachmentView
	Disabled       bool
	ReadOnly       bool
	ReasonKey      string
	Detail         Message
	CanAdaptForm   bool
	AdaptURL       string
	FormataArchURL string
	OverrideReason string
	HasOverride    bool
	Digest         string
}

func resolveSubstepBodyMode(v SubstepBodyView) SubstepBodyMode {
	if !v.Detail.IsZero() {
		return SubstepBodyModeMessage
	}
	if v.Status == "done" {
		return SubstepBodyModeResult
	}
	if v.Status == "available" && !v.Disabled && !v.ReadOnly {
		return SubstepBodyModeActionable
	}
	return SubstepBodyModePreview
}

func effectiveSubstepBodyMode(v SubstepBodyView) SubstepBodyMode {
	if v.Mode != "" {
		return v.Mode
	}
	return resolveSubstepBodyMode(v)
}

// SubstepShellDisplay is resolved shell chrome for substep_shell (body-first, summary fallback).
type SubstepShellDisplay struct {
	Status string
	// OrgTask keeps Org Task statuses (ADR-0018) off the Formata substep-<status>
	// classes and labels: both vocabularies say "active" for different states.
	OrgTask   bool
	Palette   string
	DoneAt    string
	DoneAtISO string
	DoneBy    string
}

func substepShellDisplay(sub TimelineSubstep) SubstepShellDisplay {
	if sub.Body != nil {
		status := sub.Body.Status
		if status == "available" && sub.Body.Disabled {
			status = "active"
		}
		return SubstepShellDisplay{
			Status:    status,
			Palette:   sub.Body.Palette,
			DoneAt:    sub.Body.DoneAt,
			DoneAtISO: sub.Body.DoneAtISO,
			DoneBy:    sub.Body.DoneBy,
		}
	}
	return SubstepShellDisplay{
		Status:    sub.Status,
		OrgTask:   sub.OrgTask,
		Palette:   sub.Palette,
		DoneAt:    sub.DoneAt,
		DoneAtISO: sub.DoneAtISO,
		DoneBy:    sub.DoneBy,
	}
}

// TimelineSubmissionView is one Domain Submission summary under an Org timeline accordion.
type TimelineSubmissionView struct {
	Timestamp      string
	TimestampHuman string
	UserID         string
}

// TimelineSubstep is one row in the stream timeline accordion.
// Shell chrome reads from Body via substepShellDisplay; summary Status/Done* fields
// remain for nil-body fallbacks and legacy builders until fully removed.
type TimelineSubstep struct {
	SubstepID     string
	Title         string
	Selected      bool
	ViewerOwned   bool
	OrgTask       bool // Status is an Org Task status (ADR-0018); Formata leaves false
	OrgActionable bool // Org act-now (todo); Formata leaves false
	SubmitMany    bool // Org submit: many; Formata leaves false
	Body          *SubstepBodyView
	Palette       string
	Status        string
	DoneBy        string
	DoneRole      string
	DoneAt        string
	DoneAtISO     string
	BlockedReason string
	Href          string // Org /app Task link when set; Formata leaves empty
	Submissions   []TimelineSubmissionView
}

// TimelineStep groups substeps under a blueprint step in the stream timeline.
type TimelineStep struct {
	Summary  StepSummaryView
	OrgSlug  string
	Expanded bool
	Substeps []TimelineSubstep
	Rows     []TimelineRowGroup // Org each-steps; empty for Formata / once steps
}

// StreamTimelineView is the view model for templates/components/stream_timeline.html.
type StreamTimelineView struct {
	Timeline   []TimelineStep
	HideStatus bool
}

// StreamTimelineStepView wraps one timeline step for stream_timeline_step.
type StreamTimelineStepView struct {
	Step       TimelineStep
	HideStatus bool
}

// StreamTimelineSubstepView wraps one timeline substep for substep_shell.
type StreamTimelineSubstepView struct {
	Substep    TimelineSubstep
	HideStatus bool
}

// StreamTerminationDetailsView is the view model for templates/components/stream_termination_details.html.
type StreamTerminationDetailsView struct {
	EndedAt      string
	EndedAtHuman string
	EndedBy      string
	SubstepID    string
	Reason       string
}

type streamInstanceDetailOptions struct {
	ShowMineFilter bool
	PathBase       string // WorkflowPath / instance URL base (no trailing slash); empty → /my/streams/<key>
}

// StreamInstanceDetailView is the HTMX/SSE partial payload for stream instance detail content.
type StreamInstanceDetailView struct {
	WorkflowKey       string
	WorkflowPath      string
	ProcessID         string
	CurrentUser       Actor
	SelectedSubstepID string
	ProcessDone       bool
	SelectedBody      *SubstepBodyView
	Error             string
	Timeline          []TimelineStep
	ShowMineFilter    bool
	ShowAllFilter     bool // Org: actionable-only default + Show all checkbox
	HideStatus        bool
	DPPURL            string
	DPPGS1            string
	Attachments       []ProcessDownloadAttachment
	CanTerminate      bool
	TerminateAction   string
	TerminateSubstep  string
	TerminateRoles    []SubstepRoleOption
	Termination       *StreamTerminationDetailsView
}

func (v StreamInstanceDetailView) StreamTimeline() StreamTimelineView {
	return StreamTimelineView{
		Timeline:   v.Timeline,
		HideStatus: v.HideStatus,
	}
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
