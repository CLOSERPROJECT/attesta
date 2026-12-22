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
	// Role is the one the person acted in, by slug; RoleName is what the Config calls it now.
	Role     string `json:"role,omitempty"`
	RoleName string `json:"roleName,omitempty"`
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
	FormServed    bool                    `json:"formServed,omitempty"`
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

// TimelineOutcomeDTO is how somebody ended the instance before its work was finished.
type TimelineOutcomeDTO struct {
	Label   string `json:"label"`
	Reason  string `json:"reason"`
	By      string `json:"by"`
	At      string `json:"at"`
	AtHuman string `json:"atHuman"`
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
	// Outcome is nil unless the instance was ended early.
	Outcome *TimelineOutcomeDTO `json:"outcome,omitempty"`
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
		markServedForms(steps, cfg, domain, op, focus, timeline)
		if focus.IsBootPreview() {
			steps = forceTimelineStepsNonActionable(steps)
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
	markServedForms(steps, cfg, domain, op, focus, timeline)
	var outcome *TimelineOutcomeDTO
	if anchor, ok := closedAnchor(cfg, domain, instanceID); ok {
		dropUndoneHrefs(steps)
		outcome = timelineOutcome(cfg, anchor)
	}
	return TimelineView{
		Outcome:  outcome,
		Mode:     TimelineModeInstance,
		Stream:   streamKey,
		Instance: instanceID,
		Label:    label,
		Status:   status,
		Steps:    steps,
	}
}

// markServedForms tells /app which Task forms it may ask for again. steps are those built
// from timeline.
func markServedForms(steps []TimelineStepDTO, cfg OrgConfig, domain Domain, op OperatorIdentity, focus TimelineFocus, timeline StreamTimeline) {
	pageInstance, _ := focus.InstanceID()
	pageBoard := mountWorklist(cfg, domain, op, pageInstance)
	board := func(streamInstanceID string) Worklist {
		if streamInstanceID == pageInstance {
			return pageBoard
		}
		return mountWorklist(cfg, domain, op, streamInstanceID)
	}
	mark := func(substeps []TimelineSubstepDTO, jobID, jobInstanceID string) {
		for i := range substeps {
			taskID := strings.TrimPrefix(substeps[i].SubstepID, jobID+".")
			substeps[i].FormServed = taskFormServed(cfg, op, focus, board, jobID, taskID, jobInstanceID)
		}
	}
	for i := range steps {
		jobID := timeline.Steps[i].JobID
		mark(steps[i].Substeps, jobID, pageInstance)
		for _, row := range steps[i].Rows {
			// A row not started yet has no Job instance to name.
			jobInstanceID := ""
			if orgJobInstanceExists(domain, jobID, row.ID) {
				jobInstanceID = row.ID
			}
			mark(row.Substeps, jobID, jobInstanceID)
		}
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

func closedAnchor(cfg OrgConfig, domain Domain, id string) (JobInstance, bool) {
	if cfg.Stream == nil {
		return JobInstance{}, false
	}
	for _, inst := range domain.JobInstances {
		if inst.JobID == cfg.Stream.Instance.Job && inst.ID == id {
			return inst, inst.Closing.Closed()
		}
	}
	return JobInstance{}, false
}

func timelineOutcome(cfg OrgConfig, anchor JobInstance) *TimelineOutcomeDTO {
	if anchor.Outcome.isZero() {
		return nil
	}
	return &TimelineOutcomeDTO{
		Label:   cfg.Stream.OutcomeLabel(anchor.Outcome.Key),
		Reason:  anchor.Outcome.Reason,
		By:      anchor.Outcome.UserName,
		At:      rfc3339UTC(anchor.Closing.At),
		AtHuman: humanReadableTimelineTime(anchor.Closing.At),
	}
}

// dropUndoneHrefs: on a closed instance only a done Task has anything to open, its recap.
func dropUndoneHrefs(steps []TimelineStepDTO) {
	drop := func(substeps []TimelineSubstepDTO) {
		for i := range substeps {
			if substeps[i].Status != string(TaskStatusDone) {
				substeps[i].Href = ""
			}
		}
	}
	for i := range steps {
		drop(steps[i].Substeps)
		for _, row := range steps[i].Rows {
			drop(row.Substeps)
		}
	}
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
			if status, ok := rollupStatus(timelineChildStatusesFromRows(tlStep.Rows)); ok {
				tlStep.Status = string(status)
				tlStep.StatusLabel = timelineStatusLabel(tlStep.Status)
			}
		} else {
			jobInstanceID := hrefs.streamInstanceID
			tlStep.Substeps = buildOrgTimelineTaskSubsteps(cfg, job, step.JobID, jobInstanceID, step.Tasks, hrefs, false, "", domain, viewerUserID, viewerRoles)
			if status, ok := rollupStatus(timelineChildStatusesFromSubsteps(tlStep.Substeps)); ok {
				tlStep.Status = string(status)
				tlStep.StatusLabel = timelineStatusLabel(tlStep.Status)
			}
		}
		// Board load: open only nests that roll up to act-now (todo/active); substep bodies stay client-collapsed.
		tlStep.Expanded = actNowHint(TaskStatus(tlStep.Status))
		out = append(out, tlStep)
	}
	return out
}

func buildOrgTimelineRows(cfg OrgConfig, job Job, step StreamTimelineStep, domain Domain, hrefs TimelineHrefPolicy, viewerUserID string, viewerRoles []string) []TimelineRowDTO {
	// Timeline index ≠ Config index (projection may skip missing jobs); resolve by JobID.
	seedField := ""
	if configStreamStepForJob(cfg, step.JobID).Each != nil {
		seedField = seedBindingOf(job).field
	}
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
		if status, ok := rollupStatus(timelineChildStatusesFromSubsteps(group.Substeps)); ok {
			group.Status = string(status)
			group.StatusLabel = timelineStatusLabel(group.Status)
		}
		group.Expanded = actNowHint(TaskStatus(group.Status))
		rows = append(rows, group)
	}
	return rows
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
			OrgActionable: substepActionable(task.State, hrefs.readOnly),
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
			sub.Submissions = OrgTimelineSubmissions(cfg, domain, jobID, jobInstanceID, task.ID)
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

// roleName is the slug itself for a role the Config no longer has.
func roleName(cfg OrgConfig, slug string) string {
	for _, badge := range roleBadgesForSlugs(cfg, []string{slug}) {
		return badge.Label
	}
	return ""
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
func OrgTimelineSubmissions(cfg OrgConfig, domain Domain, jobID, jobInstanceID, taskID string) []TimelineSubmissionDTO {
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
			Role:      s.Role,
			RoleName:  roleName(cfg, s.Role),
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
