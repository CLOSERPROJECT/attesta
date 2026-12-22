package main

import (
	"html/template"
	"strings"

	"github.com/CLOSERPROJECT/attesta/server/internal/org"

	"github.com/CLOSERPROJECT/attesta/server/internal/page"
)

// TimelineRowGroup is one each-step row (collapsible lot) under a TimelineStep.
type TimelineRowGroup struct {
	ID       string
	Label    string
	Expanded bool
	Substeps []TimelineSubstep
}

// timelineStepsFromDTO adapts the DTO to the server-rendered admin timeline.
// openAll is that page's own open-state policy (done boards show every nest);
// the DTO's Expanded only carries the act-now hint.
func timelineStepsFromDTO(steps []org.TimelineStepDTO, instanceStatus string) []TimelineStep {
	openAll := instanceStatus != org.StreamInstanceActive
	ended := instanceStatus == org.StreamInstanceEnded
	out := make([]TimelineStep, 0, len(steps))
	for _, step := range steps {
		tl := TimelineStep{
			Summary: StepSummaryView{
				StepID:       step.StepID,
				Title:        step.Title,
				SubstepCount: step.SubstepCount,
			},
			Expanded: openAll || step.Expanded,
			Substeps: timelineSubstepsFromDTO(step.Substeps, ended),
			Rows:     timelineRowsFromDTO(step.Rows, openAll, ended),
		}
		out = append(out, tl)
	}
	return out
}

func timelineRowsFromDTO(rows []org.TimelineRowDTO, openAll, ended bool) []TimelineRowGroup {
	if len(rows) == 0 {
		return nil
	}
	out := make([]TimelineRowGroup, 0, len(rows))
	for _, row := range rows {
		out = append(out, TimelineRowGroup{
			ID:       row.ID,
			Label:    row.Label,
			Expanded: openAll || row.Expanded,
			Substeps: timelineSubstepsFromDTO(row.Substeps, ended),
		})
	}
	return out
}

func timelineSubstepsFromDTO(subs []org.TimelineSubstepDTO, ended bool) []TimelineSubstep {
	if len(subs) == 0 {
		return nil
	}
	out := make([]TimelineSubstep, 0, len(subs))
	for _, sub := range subs {
		out = append(out, TimelineSubstep{
			SubstepID:     sub.SubstepID,
			Title:         sub.Title,
			Status:        sub.Status,
			BlockedReason: sub.BlockedReason,
			Submissions:   timelineSubmissionsFromDTO(sub.Submissions),
			NotDone:       ended && sub.Status != string(org.TaskStatusDone),
		})
	}
	return out
}

func timelineSubmissionsFromDTO(subs []org.TimelineSubmissionDTO) []TimelineSubmissionView {
	if len(subs) == 0 {
		return nil
	}
	out := make([]TimelineSubmissionView, 0, len(subs))
	for _, s := range subs {
		out = append(out, TimelineSubmissionView{
			Timestamp:      s.Timestamp,
			TimestampHuman: s.TimestampHuman,
			UserID:         s.UserID,
			RoleName:       s.RoleName,
		})
	}
	return out
}

func stageTemplateFuncs() template.FuncMap {
	return template.FuncMap{"taskStatus": taskStatusMessage}
}

// taskStatusMessage leaves a status that is not in ADR-0018 as it is.
func taskStatusMessage(status string) page.Message {
	s := strings.TrimSpace(status)
	switch org.TaskStatus(s) {
	case org.TaskStatusTodo, org.TaskStatusActive, org.TaskStatusUpcoming, org.TaskStatusIdle, org.TaskStatusDone:
		return page.Say("stream_status_" + s)
	default:
		return page.Literal(s)
	}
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
	RoleName       string
}

// TimelineSubstep is one row in the stream timeline accordion.
type TimelineSubstep struct {
	SubstepID     string
	Title         string
	Status        string // an Org Task status (ADR-0018)
	BlockedReason string
	Submissions   []TimelineSubmissionView
	// NotDone marks a Task of an instance ended early that nobody will do any more.
	NotDone bool
}

type TimelineStep struct {
	Summary  StepSummaryView
	Expanded bool
	Substeps []TimelineSubstep
	Rows     []TimelineRowGroup // set on each-steps, instead of Substeps
}
