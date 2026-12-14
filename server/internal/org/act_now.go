package org

import (
	"sort"
	"time"
)

// ActNow is the present board over the Open Domain for one viewer.
type ActNow struct {
	Cards []ActNowCard
}

// ActNowCard is one open Org stream instance with at least one Act now item.
type ActNowCard struct {
	InstanceID string
	Label      string
	// WaitSince is the latest member Submission timestamp (RFC3339 / Domain string); empty if none.
	WaitSince string
	Items     []ActNowItem
}

// ActNowItem is one actionable or observed ready Task on the card.
type ActNowItem struct {
	JobID         string
	TaskID        string
	JobInstanceID string // empty when Kind is start (provisional)
	Title         string
	Kind          string // "todo" | "start"
	Actionable    bool   // false for no-roles / observer projection
}

// ProjectActNow projects Act now over the Open Domain for one viewer.
// From PR 4.1, Act now is the page source for the Org home; ListStreamInstances
// remains for catalog / timeline helpers until PR 4.3.
func ProjectActNow(cfg OrgConfig, domain Domain, op OperatorIdentity) ActNow {
	if cfg.Stream == nil {
		return ActNow{}
	}
	anchorJob := cfg.Stream.Instance.Job
	ev := configExprDomain(cfg, domain, time.Now())
	cards := make([]ActNowCard, 0)
	for _, inst := range domain.JobInstances {
		if inst.JobID != anchorJob {
			continue
		}
		members := resolveStreamMembers(cfg, ev, inst.ID)
		wl := projectWorklist(cfg, ev, op, members.stream, members)
		items := actNowItemsFromWorklist(cfg, wl)
		if len(items) == 0 {
			continue
		}
		cards = append(cards, ActNowCard{
			InstanceID: inst.ID,
			Label:      inst.Label,
			WaitSince:  latestMemberSubmissionTime(domain, members),
			Items:      items,
		})
	}
	sort.SliceStable(cards, func(i, j int) bool {
		a, b := cards[i].WaitSince, cards[j].WaitSince
		switch {
		case a == "" && b == "":
			return false
		case a == "":
			return false
		case b == "":
			return true
		default:
			return a < b
		}
	})
	return ActNow{Cards: cards}
}

func latestMemberSubmissionTime(domain Domain, members *streamMembers) string {
	latest := ""
	for _, s := range domain.Submissions {
		if members == nil || !members.has(s.JobID, s.JobInstanceID) {
			continue
		}
		if latest == "" || s.Timestamp > latest {
			latest = s.Timestamp
		}
	}
	return latest
}

func actNowItemsFromWorklist(cfg OrgConfig, wl Worklist) []ActNowItem {
	refs := CollectActionableTaskRefs(cfg, wl)
	out := make([]ActNowItem, 0, len(refs))
	for _, ref := range refs {
		kind := "todo"
		if ref.JobInstanceID == "" {
			kind = "start"
		}
		out = append(out, ActNowItem{
			JobID:         ref.JobID,
			TaskID:        ref.TaskID,
			JobInstanceID: ref.JobInstanceID,
			Title:         actNowTaskTitle(wl, ref.JobID, ref.TaskID),
			Kind:          kind,
			Actionable:    true,
		})
	}
	return out
}

func actNowTaskTitle(wl Worklist, jobID, taskID string) string {
	wlJob, ok := worklistJobByID(wl, jobID)
	if !ok {
		return taskID
	}
	chrome, ok := worklistTaskByID(wlJob, taskID)
	if !ok || chrome.Title == "" {
		return taskID
	}
	return chrome.Title
}
