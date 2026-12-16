package org

import (
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"
)

const (
	TimelineModeBoot     = "boot"
	TimelineModeInstance = "instance"
)

// TimelineSubmissionDTO is one Domain Submission summary for the SPA / JSON timeline.
type TimelineSubmissionDTO struct {
	Timestamp      string `json:"timestamp,omitempty"`
	TimestampHuman string `json:"timestampHuman,omitempty"`
	UserID         string `json:"userId,omitempty"`
}

// TimelineRoleBadgeDTO is an allowed-role pill on a timeline substep (SPA chrome).
type TimelineRoleBadgeDTO struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Palette string `json:"palette"`
}

// TimelineSubstepDTO is one Org timeline card / accordion row.
type TimelineSubstepDTO struct {
	SubstepID     string                  `json:"substepId"`
	Title         string                  `json:"title"`
	Status        string                  `json:"status"`
	StatusLabel   string                  `json:"statusLabel,omitempty"`
	OrgActionable bool                    `json:"orgActionable,omitempty"`
	ForMyRole     bool                    `json:"forMyRole,omitempty"`
	DoneByMe      bool                    `json:"doneByMe,omitempty"`
	SubmitMany    bool                    `json:"submitMany,omitempty"`
	BlockedReason string                  `json:"blockedReason,omitempty"`
	Href          string                  `json:"href,omitempty"`
	RoleBadges    []TimelineRoleBadgeDTO  `json:"roleBadges,omitempty"`
	Submissions   []TimelineSubmissionDTO `json:"submissions,omitempty"`
}

// TimelineRowDTO is one each-step row under a timeline step.
type TimelineRowDTO struct {
	ID          string               `json:"id"`
	Label       string               `json:"label"`
	Status      string               `json:"status,omitempty"`
	StatusLabel string               `json:"statusLabel,omitempty"`
	Expanded    bool                 `json:"expanded"`
	Substeps    []TimelineSubstepDTO `json:"substeps"`
}

// TimelineStepDTO is one blueprint step in the enriched Org timeline.
type TimelineStepDTO struct {
	StepID       string               `json:"stepId"`
	Title        string               `json:"title"`
	Status       string               `json:"status,omitempty"`
	StatusLabel  string               `json:"statusLabel,omitempty"`
	SubstepCount int                  `json:"substepCount"`
	Expanded     bool                 `json:"expanded"`
	Substeps     []TimelineSubstepDTO `json:"substeps,omitempty"`
	Rows         []TimelineRowDTO     `json:"rows,omitempty"`
}

// TimelineView is GET /api/org/timeline for Boot (stream-only) or one stream instance.
type TimelineView struct {
	Mode     string            `json:"mode"`
	Stream   string            `json:"stream"`
	Instance string            `json:"instance"`
	Label    string            `json:"label"`
	Status   string            `json:"status"`
	Steps    []TimelineStepDTO `json:"steps"`
	Revision int64             `json:"revision"`
}

// TimelineHrefPolicy builds Task hrefs for timeline enrichment.
// Derived once from TimelineFocus at BuildOrgTimelineView — no boot bool in steps.
// readOnly empties hrefs and forces OrgActionable false inside step build.
type TimelineHrefPolicy struct {
	streamKey        string
	streamInstanceID string // empty ⇒ Play / boot paths
	readOnly         bool
}

// TimelineHrefPolicyFromFocus maps Focus to instance vs Play href builders.
func TimelineHrefPolicyFromFocus(streamKey string, focus TimelineFocus) TimelineHrefPolicy {
	streamKey = strings.TrimSpace(streamKey)
	if id, ok := focus.InstanceID(); ok {
		return TimelineHrefPolicy{streamKey: streamKey, streamInstanceID: id}
	}
	return TimelineHrefPolicy{streamKey: streamKey}
}

// ReadOnlyTimelineHrefPolicy keeps Focus stream/instance ids for submissions
// and jobInstance wiring, but never emits Task hrefs and forces OrgActionable
// false during step enrichment (Platform Admin chrome).
func ReadOnlyTimelineHrefPolicy(streamKey string, focus TimelineFocus) TimelineHrefPolicy {
	p := TimelineHrefPolicyFromFocus(streamKey, focus)
	p.readOnly = true
	return p
}

// TaskHref is a Task form path under instance home or Play board.
func (p TimelineHrefPolicy) TaskHref(jobID, jobInstanceID, taskID string) string {
	if p.readOnly {
		return ""
	}
	if p.streamInstanceID == "" {
		return AppOrgPlayTaskPath(p.streamKey, jobID, jobInstanceID, taskID)
	}
	return AppOrgTaskPath(p.streamKey, p.streamInstanceID, jobID, jobInstanceID, taskID)
}

// SeededStartHref seeds a provisional each-Job Task (start or upcoming preview).
func (p TimelineHrefPolicy) SeededStartHref(jobID, taskID, seedField, seedValue string) string {
	if p.readOnly {
		return ""
	}
	if p.streamInstanceID == "" {
		path := AppOrgPlayTaskPath(p.streamKey, jobID, "new", taskID)
		field := strings.TrimSpace(seedField)
		if field == "" {
			return path
		}
		q := url.Values{}
		q.Set("seed."+field, seedValue)
		return path + "?" + q.Encode()
	}
	return AppOrgSeededStartTaskPath(p.streamKey, p.streamInstanceID, jobID, taskID, seedField, seedValue)
}

// BuildOrgTimelineView projects + enriches the operator timeline for one Focus (SPA hrefs).
func BuildOrgTimelineView(cfg OrgConfig, domain Domain, op OperatorIdentity, streamKey string, focus TimelineFocus) TimelineView {
	streamKey = strings.TrimSpace(streamKey)
	return BuildOrgTimelineViewWith(cfg, domain, op, streamKey, focus, TimelineHrefPolicyFromFocus(streamKey, focus))
}

// BuildOrgTimelineViewWith projects + enriches the operator timeline with an explicit HrefPolicy.
func BuildOrgTimelineViewWith(cfg OrgConfig, domain Domain, op OperatorIdentity, streamKey string, focus TimelineFocus, hrefs TimelineHrefPolicy) TimelineView {
	streamKey = strings.TrimSpace(streamKey)
	timeline := ProjectStreamTimeline(cfg, domain, op, focus)

	if focus.IsBoot() {
		label := streamKey
		if cfg.Stream != nil {
			if title := strings.TrimSpace(cfg.Stream.Title); title != "" {
				label = title
			}
		}
		steps := BuildOrgTimelineSteps(cfg, domain, timeline, hrefs, op.UserID, op.Roles)
		if focus.IsBootPreview() {
			// Locked rollups would otherwise stay collapsed (act-now expand only).
			steps = expandAllTimelineNests(forceTimelineStepsNonActionable(steps))
		}
		return TimelineView{
			Mode:     TimelineModeBoot,
			Stream:   streamKey,
			Instance: "",
			Label:    label,
			Status:   "",
			Steps:    steps,
		}
	}

	instanceID, _ := focus.InstanceID()
	label := instanceID
	status := StreamInstanceActive
	if summary, ok := ProjectStreamInstanceSummary(cfg, domain, op, instanceID); ok {
		if strings.TrimSpace(summary.Label) != "" {
			label = summary.Label
		}
		if strings.TrimSpace(summary.Status) != "" {
			status = summary.Status
		}
	}
	steps := BuildOrgTimelineSteps(cfg, domain, timeline, hrefs, op.UserID, op.Roles)
	// Done board: open every step/row nest so role chips and structure are visible; substep bodies stay client-collapsed.
	if status == StreamInstanceDone {
		steps = expandAllTimelineNests(steps)
	}
	return TimelineView{
		Mode:     TimelineModeInstance,
		Stream:   streamKey,
		Instance: instanceID,
		Label:    label,
		Status:   status,
		Steps:    steps,
	}
}

func forceTimelineStepsNonActionable(steps []TimelineStepDTO) []TimelineStepDTO {
	for i := range steps {
		for j := range steps[i].Substeps {
			steps[i].Substeps[j].OrgActionable = false
		}
		for r := range steps[i].Rows {
			for j := range steps[i].Rows[r].Substeps {
				steps[i].Rows[r].Substeps[j].OrgActionable = false
			}
		}
	}
	return steps
}

// expandAllTimelineNests opens every step/row (browse blueprint; Formata public preview parity).
func expandAllTimelineNests(steps []TimelineStepDTO) []TimelineStepDTO {
	for i := range steps {
		steps[i].Expanded = true
		for r := range steps[i].Rows {
			steps[i].Rows[r].Expanded = true
		}
	}
	return steps
}

// BuildOrgTimelineSteps enriches a ProjectStreamTimeline with Href / submissions / flags.
// viewerUserID stamps DoneByMe when the operator has a Submission on a done Task.
// viewerRoles stamps ForMyRole via rolesIntersect against Config rolesAllowed on the Task path.
func BuildOrgTimelineSteps(cfg OrgConfig, domain Domain, timeline StreamTimeline, hrefs TimelineHrefPolicy, viewerUserID string, viewerRoles []string) []TimelineStepDTO {
	out := make([]TimelineStepDTO, 0, len(timeline.Steps))
	for i, step := range timeline.Steps {
		jobVal, _ := cfg.Jobs.Get(step.JobID)
		job, _ := AsJob(jobVal)
		title := strings.TrimSpace(step.Title)
		if title == "" {
			title = step.JobID
		}
		tlStep := TimelineStepDTO{
			StepID:       fmt.Sprintf("%d", i+1),
			Title:        title,
			SubstepCount: len(step.Tasks),
		}
		if len(step.Rows) > 0 {
			tlStep.Title = fmt.Sprintf("%s ×%d", title, len(step.Rows))
			tlStep.SubstepCount = len(step.Rows)
			tlStep.Rows = buildOrgTimelineRows(cfg, job, step, domain, hrefs, viewerUserID, viewerRoles)
			if status, ok := aggregateTaskStatuses(timelineChildStatusesFromRows(tlStep.Rows)); ok {
				tlStep.Status = string(status)
				tlStep.StatusLabel = timelineStatusLabel(tlStep.Status)
			}
		} else {
			jobInstanceID := hrefs.streamInstanceID
			tlStep.Substeps = buildOrgTimelineTaskSubsteps(cfg, job, step.JobID, jobInstanceID, step.Tasks, hrefs, false, "", domain, viewerUserID, viewerRoles)
			if status, ok := aggregateTaskStatuses(timelineChildStatusesFromSubsteps(tlStep.Substeps)); ok {
				tlStep.Status = string(status)
				tlStep.StatusLabel = timelineStatusLabel(tlStep.Status)
			}
		}
		// Board load: open only nests that roll up to act-now (todo/active); substep bodies stay client-collapsed.
		tlStep.Expanded = timelineNestExpanded(tlStep.Status)
		out = append(out, tlStep)
	}
	return out
}

func buildOrgTimelineRows(cfg OrgConfig, job Job, step StreamTimelineStep, domain Domain, hrefs TimelineHrefPolicy, viewerUserID string, viewerRoles []string) []TimelineRowDTO {
	// Timeline index ≠ Config index (projection may skip missing jobs); resolve by JobID.
	seedField := EachRowSeed(cfg, job, configStreamStepForJob(cfg, step.JobID))
	rows := make([]TimelineRowDTO, 0, len(step.Rows))
	for _, row := range step.Rows {
		exists := orgJobInstanceExists(domain, step.JobID, row.ID)
		label := strings.TrimSpace(row.Label)
		if label == "" {
			label = row.ID
		}
		group := TimelineRowDTO{
			ID:       row.ID,
			Label:    label,
			Substeps: buildOrgTimelineTaskSubsteps(cfg, job, step.JobID, row.ID, row.Tasks, hrefs, !exists, seedField, domain, viewerUserID, viewerRoles),
		}
		if status, ok := aggregateTaskStatuses(timelineChildStatusesFromSubsteps(group.Substeps)); ok {
			group.Status = string(status)
			group.StatusLabel = timelineStatusLabel(group.Status)
		}
		group.Expanded = timelineNestExpanded(group.Status)
		rows = append(rows, group)
	}
	return rows
}

// timelineNestExpanded: board load opens step/row nests that need attention (todo / active).
func timelineNestExpanded(status string) bool {
	switch TaskStatus(status) {
	case TaskStatusTodo, TaskStatusActive:
		return true
	default:
		return false
	}
}

// aggregateTaskStatuses rolls up child statuses attention-first:
// todo → active → upcoming → idle → done.
// ok is false when statuses is empty (no status / omit chip).
func aggregateTaskStatuses(statuses []TaskStatus) (TaskStatus, bool) {
	if len(statuses) == 0 {
		return "", false
	}
	hasActive := false
	hasUpcoming := false
	hasIdle := false
	allDone := true
	for _, s := range statuses {
		switch s {
		case TaskStatusTodo:
			return TaskStatusTodo, true
		case TaskStatusActive:
			hasActive = true
			allDone = false
		case TaskStatusUpcoming:
			hasUpcoming = true
			allDone = false
		case TaskStatusIdle:
			hasIdle = true
			allDone = false
		case TaskStatusDone:
		default:
			allDone = false
		}
	}
	switch {
	case hasActive:
		return TaskStatusActive, true
	case hasUpcoming:
		return TaskStatusUpcoming, true
	case hasIdle:
		return TaskStatusIdle, true
	case allDone:
		return TaskStatusDone, true
	default:
		return "", false
	}
}

func timelineChildStatusesFromSubsteps(substeps []TimelineSubstepDTO) []TaskStatus {
	out := make([]TaskStatus, 0, len(substeps))
	for _, sub := range substeps {
		if sub.Status == "" {
			continue
		}
		out = append(out, TaskStatus(sub.Status))
	}
	return out
}

func timelineChildStatusesFromRows(rows []TimelineRowDTO) []TaskStatus {
	out := make([]TaskStatus, 0, len(rows))
	for _, row := range rows {
		if row.Status == "" {
			continue
		}
		out = append(out, TaskStatus(row.Status))
	}
	return out
}

func buildOrgTimelineTaskSubsteps(cfg OrgConfig, job Job, jobID, jobInstanceID string, tasks []StreamTimelineTask, hrefs TimelineHrefPolicy, provisional bool, seedField string, domain Domain, viewerUserID string, viewerRoles []string) []TimelineSubstepDTO {
	out := make([]TimelineSubstepDTO, 0, len(tasks))
	for _, task := range tasks {
		status := string(task.State)
		title := strings.TrimSpace(task.Title)
		if title == "" {
			title = task.ID
		}
		ref := TaskPathRef{JobID: jobID, TaskID: task.ID}
		sub := TimelineSubstepDTO{
			SubstepID:     jobID + "." + task.ID,
			Title:         title,
			Status:        status,
			StatusLabel:   timelineStatusLabel(status),
			BlockedReason: strings.TrimSpace(task.BlockedReason),
			OrgActionable: !hrefs.readOnly && task.State == TaskStatusTodo,
			ForMyRole:     rolesIntersect(viewerRoles, rolesAllowedForPath(cfg, ref)),
			RoleBadges:    roleBadgesForPath(cfg, ref),
		}
		if tc, ok := TaskByID(job.Tasks, task.ID); ok {
			sub.SubmitMany = TaskSubmitMany(tc)
		}
		// Href: existing instances always; provisional uses jobInstance=new + seed
		// (start todo + upcoming schema preview — no mint until Commit).
		switch {
		case provisional:
			sub.Href = hrefs.SeededStartHref(jobID, task.ID, seedField, jobInstanceID)
		default:
			sub.Href = hrefs.TaskHref(jobID, jobInstanceID, task.ID)
			sub.Submissions = OrgTimelineSubmissions(domain, jobID, jobInstanceID, task.ID)
			sub.DoneByMe = task.State == TaskStatusDone && timelineSubmissionByViewer(sub.Submissions, viewerUserID)
		}
		out = append(out, sub)
	}
	return out
}

func timelineSubmissionByViewer(subs []TimelineSubmissionDTO, viewerUserID string) bool {
	viewer := strings.TrimSpace(viewerUserID)
	if viewer == "" {
		return false
	}
	for _, s := range subs {
		if strings.TrimSpace(s.UserID) == viewer {
			return true
		}
	}
	return false
}

// roleBadgesForPath projects task roles: through RoleDefs (Identity-seeded catalog meta).
func roleBadgesForPath(cfg OrgConfig, ref TaskPathRef) []TimelineRoleBadgeDTO {
	return roleBadgesForSlugs(cfg, rolesAllowedForPath(cfg, ref))
}

// roleBadgesForSlugs projects slug→label/palette via RoleDefs (viewer chrome / timeline pills).
func roleBadgesForSlugs(cfg OrgConfig, slugs []string) []TimelineRoleBadgeDTO {
	if len(slugs) == 0 {
		return nil
	}
	index := roleDefIndex(cfg.RoleDefs)
	out := make([]TimelineRoleBadgeDTO, 0, len(slugs))
	for _, slug := range slugs {
		slug = strings.TrimSpace(slug)
		if slug == "" {
			continue
		}
		if def, ok := index[slug]; ok {
			label := strings.TrimSpace(def.Name)
			if label == "" {
				label = slug
			}
			palette := strings.TrimSpace(def.Palette)
			if palette == "" {
				palette = "fallback"
			}
			out = append(out, TimelineRoleBadgeDTO{ID: slug, Label: label, Palette: palette})
			continue
		}
		out = append(out, TimelineRoleBadgeDTO{ID: slug, Label: slug, Palette: "fallback"})
	}
	return out
}

func roleDefIndex(defs []RoleDef) map[string]RoleDef {
	if len(defs) == 0 {
		return nil
	}
	out := make(map[string]RoleDef, len(defs))
	for _, def := range defs {
		slug := strings.TrimSpace(def.Slug)
		if slug == "" {
			continue
		}
		out[slug] = def
	}
	return out
}

// OrgTimelineSubmissions lists Domain submissions for a Task address (oldest first).
func OrgTimelineSubmissions(domain Domain, jobID, jobInstanceID, taskID string) []TimelineSubmissionDTO {
	jobID = strings.TrimSpace(jobID)
	jobInstanceID = strings.TrimSpace(jobInstanceID)
	taskID = strings.TrimSpace(taskID)
	matched := make([]Submission, 0)
	for _, s := range domain.Submissions {
		if s.JobID == jobID && s.TaskID == taskID && s.JobInstanceID == jobInstanceID {
			matched = append(matched, s)
		}
	}
	if len(matched) == 0 {
		return nil
	}
	sort.Slice(matched, func(i, j int) bool {
		return matched[i].Timestamp < matched[j].Timestamp
	})
	out := make([]TimelineSubmissionDTO, 0, len(matched))
	for _, s := range matched {
		view := TimelineSubmissionDTO{
			Timestamp: strings.TrimSpace(s.Timestamp),
			UserID:    strings.TrimSpace(s.UserID),
		}
		if view.Timestamp != "" {
			if parsed, err := time.Parse(time.RFC3339Nano, view.Timestamp); err == nil {
				view.TimestampHuman = humanReadableTimelineTime(parsed)
				view.Timestamp = rfc3339UTC(parsed)
			} else if parsed, err := time.Parse(time.RFC3339, view.Timestamp); err == nil {
				view.TimestampHuman = humanReadableTimelineTime(parsed)
				view.Timestamp = rfc3339UTC(parsed)
			} else {
				view.TimestampHuman = view.Timestamp
			}
		}
		out = append(out, view)
	}
	return out
}

// EachRowSeed is the provisional each-row start seed field for ?seed.<field>=.
// Prefers authored Job.SeedField; falls back to a simple $.field InstanceID.
// cfg keeps Config/each locality for kind presence and future soft checks; this
// slice does not require field ∈ refs. Non-each steps return "".
func EachRowSeed(cfg OrgConfig, job Job, step StreamStep) string {
	_ = cfg
	if step.Each == nil {
		return ""
	}
	return OrgJobSeedField(job)
}

// configStreamStepForJob finds cfg.Stream.Steps by JobID, preferring Each != nil.
func configStreamStepForJob(cfg OrgConfig, jobID string) StreamStep {
	if cfg.Stream == nil {
		return StreamStep{}
	}
	jobID = strings.TrimSpace(jobID)
	var fallback StreamStep
	haveFallback := false
	for _, s := range cfg.Stream.Steps {
		if strings.TrimSpace(s.Job) != jobID {
			continue
		}
		if s.Each != nil {
			return s
		}
		if !haveFallback {
			fallback = s
			haveFallback = true
		}
	}
	if haveFallback {
		return fallback
	}
	return StreamStep{}
}

// OrgJobSeedField returns the ?seed.<field>= key for each-row provisional starts.
// Prefers authored Job.SeedField (simple field name only). When SeedField is
// omitted, falls back only when InstanceID is literally $.field — not a derived
// expression ($lookup, $alias.id, …). Jobs under stream each with a derived
// InstanceID must author SeedField; Config load rejects the omission.
func OrgJobSeedField(job Job) string {
	if field := strings.TrimSpace(job.SeedField); field != "" {
		if strings.ContainsAny(field, ".([") {
			return ""
		}
		return field
	}
	return instanceIDSeedField(job.InstanceID)
}

// instanceIDSeedField strips a Job.instanceId of the form `$.field` to the field name.
func instanceIDSeedField(instanceID string) string {
	expr := strings.TrimSpace(instanceID)
	if !strings.HasPrefix(expr, "$.") {
		return ""
	}
	field := strings.TrimPrefix(expr, "$.")
	if field == "" || strings.ContainsAny(field, ".([") {
		return ""
	}
	return field
}

func orgJobSeedField(job Job) string { return OrgJobSeedField(job) }

// validateJobSeedField fails closed when a Job under stream each cannot resolve
// a seed key: SeedField empty and InstanceID not a simple $.field, or SeedField
// authored but not a simple field name.
func validateJobSeedField(jobID string, job Job) error {
	if OrgJobSeedField(job) != "" {
		return nil
	}
	if seed := strings.TrimSpace(job.SeedField); seed != "" {
		return fmt.Errorf("org: jobs.%s: seedField %q must be a simple field name", jobID, seed)
	}
	expr := strings.TrimSpace(job.InstanceID)
	if expr == "" {
		return nil
	}
	return fmt.Errorf("org: jobs.%s: seedField required when instanceId is not a simple $.field expression", jobID)
}

func orgJobInstanceExists(domain Domain, jobID, instanceID string) bool {
	jobID = strings.TrimSpace(jobID)
	instanceID = strings.TrimSpace(instanceID)
	for _, inst := range domain.JobInstances {
		if inst.JobID == jobID && inst.ID == instanceID {
			return true
		}
	}
	return false
}

// AppOrgStreamEntryPath is the SPA stream cold-scan entry (/app/{stream}).
func AppOrgStreamEntryPath(streamKey string) string {
	return "/app/" + strings.TrimSpace(streamKey)
}

// AppOrgInstancePath is the SPA instance home (/app/{stream}/i/{instance}).
func AppOrgInstancePath(streamKey, instanceID string) string {
	return AppOrgStreamEntryPath(streamKey) + "/i/" + strings.TrimSpace(instanceID)
}

// AppOrgPlayPath is the SPA Play board (/app/{stream}/new).
func AppOrgPlayPath(streamKey string) string {
	return AppOrgStreamEntryPath(streamKey) + "/new"
}

// AppOrgPreviewPath is the SPA locked preview board (/app/{stream}/preview).
// Non-empty orgScope adds ?org= (PA needs it; affiliates may stamp too — gate ignores).
func AppOrgPreviewPath(streamKey, orgScope string) string {
	path := AppOrgStreamEntryPath(streamKey) + "/preview"
	if org := strings.TrimSpace(orgScope); org != "" {
		return path + "?org=" + url.QueryEscape(org)
	}
	return path
}

// AppOrgTaskPath is the SPA Task form path under instance home.
func AppOrgTaskPath(streamKey, streamInstanceID, jobID, jobInstanceID, taskID string) string {
	return AppOrgInstancePath(streamKey, streamInstanceID) + "/" +
		strings.TrimSpace(jobID) + "/" +
		strings.TrimSpace(jobInstanceID) + "/" +
		strings.TrimSpace(taskID)
}

// AppOrgPlayTaskPath is a Play-board Task href (no stream instance yet).
// Shape: /app/{stream}/new/{job}/{jobInstance}/{task}; blank jobInstance → "new".
func AppOrgPlayTaskPath(streamKey, jobID, jobInstanceID, taskID string) string {
	ji := strings.TrimSpace(jobInstanceID)
	if ji == "" {
		ji = "new"
	}
	return AppOrgPlayPath(streamKey) + "/" +
		strings.TrimSpace(jobID) + "/" +
		ji + "/" +
		strings.TrimSpace(taskID)
}

// AppOrgSeededStartTaskPath seeds a provisional each-Job Task (start or upcoming preview).
func AppOrgSeededStartTaskPath(streamKey, streamInstanceID, jobID, taskID, seedField, seedValue string) string {
	path := AppOrgTaskPath(streamKey, streamInstanceID, jobID, "new", taskID)
	field := strings.TrimSpace(seedField)
	if field == "" {
		return path
	}
	q := url.Values{}
	q.Set("seed."+field, seedValue)
	return path + "?" + q.Encode()
}

func timelineStatusLabel(status string) string {
	switch strings.TrimSpace(status) {
	case "all":
		return "All"
	case "terminated":
		return "TERMINATED"
	default:
		return strings.TrimSpace(status)
	}
}

func humanReadableTimelineTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format("2 Jan 2006 at 15:04 MST")
}

func rfc3339UTC(value time.Time) string {
	return value.UTC().Format(time.RFC3339)
}
