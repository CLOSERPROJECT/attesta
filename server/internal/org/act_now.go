package org

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"
)

// ActNow is the present board over the Open Domain for one viewer.
type ActNow struct {
	Cards []ActNowCard
}

// ActNowCard is one open Org stream instance on Act now (Items may be empty).
type ActNowCard struct {
	InstanceID string
	Label      string
	// MemberCount is len of the first each-step's members; MemberNoun is its One/Other.
	// Both stay zero/empty when the stream has no each step.
	MemberCount int
	MemberNoun  string
	Items       []ActNowItem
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

// PresentActNow is the Act now tab's entry: read the Open Domain and project it for op.
// It never reads History's records. No Domain head or a nil store is an empty Act now.
// Path and observer policy stay with the caller (op.RoleBlind → observer).
func PresentActNow(ctx context.Context, store DomainStore, cfg OrgConfig, scope Scope, op OperatorIdentity) (ActNow, error) {
	domain := EmptyDomain()
	if store != nil {
		loaded, err := store.GetOpen(ctx, scope)
		switch {
		case err == nil:
			domain = loaded
		case errors.Is(err, ErrNotFound):
		default:
			return ActNow{}, err
		}
	}
	return ProjectActNow(cfg, domain, op), nil
}

// ProjectActNow projects Act now over the Open Domain for one viewer.
// op.RoleBlind → observer (read-only ready Tasks on every open instance).
// Every open stream-anchor JobInstance gets a card (Items may be empty).
// Order: ≥1 Actionable Item first, then oldest EntityMeta CreatedAt, then InstanceID.
// Act now (+ History) is the Org stream page source; ListStreamInstances remains
// for catalog counts, pins, and tests. Timeline label/status chrome uses
// ProjectStreamInstanceSummary.
func ProjectActNow(cfg OrgConfig, domain Domain, op OperatorIdentity) ActNow {
	if cfg.Stream == nil {
		return ActNow{}
	}
	observer := op.RoleBlind
	anchorJob := cfg.Stream.Instance.Job
	anchorEntity := cfg.Stream.Instance.Entity
	ev := configExprDomain(cfg, domain, time.Now())
	ev.ensureIndexes()
	_ = ev.bindings("", nil) // shared $domain bag before parallel workers

	anchors := make([]JobInstance, 0)
	for _, inst := range domain.JobInstances {
		if inst.JobID == anchorJob {
			anchors = append(anchors, inst)
		}
	}
	if len(anchors) == 0 {
		return ActNow{}
	}

	cards := make([]ActNowCard, len(anchors))
	var wg sync.WaitGroup
	for i, inst := range anchors {
		wg.Add(1)
		go func(i int, inst JobInstance) {
			defer wg.Done()
			board := projectOpenInstanceBoard(cfg, ev, op, inst.ID)
			var items []ActNowItem
			if observer {
				items = actNowItemsObserver(cfg, board.wl)
			} else {
				items = actNowItemsFromWorklist(cfg, board.wl)
			}
			memberCount, memberNoun := actNowMemberCount(cfg, board.members)
			cards[i] = ActNowCard{
				InstanceID:  inst.ID,
				Label:       EntityNouns(cfg, cfg.Stream.Instance.Entity).One,
				MemberCount: memberCount,
				MemberNoun:  memberNoun,
				Items:       items,
			}
		}(i, inst)
	}
	wg.Wait()

	sort.SliceStable(cards, func(i, j int) bool {
		ai, aj := actNowHasActionable(cards[i]), actNowHasActionable(cards[j])
		if ai != aj {
			return ai
		}
		ti := actNowAnchorCreatedAt(domain, anchorEntity, cards[i].InstanceID)
		tj := actNowAnchorCreatedAt(domain, anchorEntity, cards[j].InstanceID)
		zi, zj := ti.IsZero(), tj.IsZero()
		if zi != zj {
			return !zi
		}
		if !zi && !ti.Equal(tj) {
			return ti.Before(tj)
		}
		return cards[i].InstanceID < cards[j].InstanceID
	})
	return ActNow{Cards: cards}
}

func actNowHasActionable(card ActNowCard) bool {
	for _, it := range card.Items {
		if it.Actionable {
			return true
		}
	}
	return false
}

func actNowAnchorCreatedAt(domain Domain, entity, id string) time.Time {
	if entity == "" || id == "" || domain.EntityMeta == nil {
		return time.Time{}
	}
	return domain.EntityMeta[entity][id].CreatedAt
}

// actNowMemberCount uses the first stream.steps entry with Each set.
func actNowMemberCount(cfg OrgConfig, members *streamMembers) (int, string) {
	if cfg.Stream == nil || members == nil {
		return 0, ""
	}
	for _, step := range cfg.Stream.Steps {
		if step.Each == nil {
			continue
		}
		n := len(members.eachIDs(step))
		return n, EntityNounForCount(EntityNouns(cfg, step.Each.Kind), n)
	}
	return 0, ""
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

// actNowItemsObserver lists ready work without role gating: every leaf whose
// viewer-scoped status is todo or active (ready + role split), plus provisional
// starts from Worklist canStart (RoleBlind board; anchor stays false).
func actNowItemsObserver(cfg OrgConfig, wl Worklist) []ActNowItem {
	byJob := make(map[string]WorklistJob, len(wl.Jobs))
	for _, j := range wl.Jobs {
		byJob[j.JobID] = j
	}
	out := make([]ActNowItem, 0)
	for _, jobID := range cfg.Jobs.Keys {
		jobVal, ok := cfg.Jobs.Get(jobID)
		if !ok {
			continue
		}
		job, ok := AsJob(jobVal)
		if !ok {
			continue
		}
		wlJob, ok := byJob[jobID]
		if !ok {
			continue
		}
		ordered := OrderedTaskIDs(job.Tasks)
		if wlJob.CanStart && len(ordered) > 0 {
			first := ordered[0]
			if _, ok := TaskByID(job.Tasks, first); ok {
				out = append(out, ActNowItem{
					JobID:         jobID,
					TaskID:        first,
					JobInstanceID: "",
					Title:         actNowTaskTitle(wl, jobID, first),
					Kind:          "start",
					Actionable:    false,
				})
			}
		}
		for _, inst := range wlJob.Instances {
			for _, taskID := range ordered {
				if _, ok := TaskByID(job.Tasks, taskID); !ok {
					continue
				}
				st := inst.Tasks[taskID]
				if st != TaskStatusTodo && st != TaskStatusActive {
					continue
				}
				out = append(out, ActNowItem{
					JobID:         jobID,
					TaskID:        taskID,
					JobInstanceID: inst.ID,
					Title:         actNowTaskTitle(wl, jobID, taskID),
					Kind:          "todo",
					Actionable:    false,
				})
			}
		}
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
