package org

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
)

// ActNowGroupKind says why the instances of a group are listed.
type ActNowGroupKind string

const (
	// ActNowGroupNow lists instances where the viewer can act now.
	ActNowGroupNow ActNowGroupKind = "now"
	// ActNowGroupLater lists instances that will need the viewer later.
	ActNowGroupLater ActNowGroupKind = "later"
	// ActNowGroupOpen lists every open instance for a RoleBlind viewer (Platform Admin).
	ActNowGroupOpen ActNowGroupKind = "open"
)

// ActNow is the present board over the Open Domain for one viewer: groups in display
// order, none of them empty.
type ActNow struct {
	Groups []ActNowGroup
}

// ActNowGroup is the open Org stream instances that share a standing for the viewer,
// oldest first.
type ActNowGroup struct {
	Kind  ActNowGroupKind
	Cards []ActNowCard
}

// ActNowCard is one open Org stream instance: its noun, the card measures summed over
// its members, one chip per member, and what the viewer can do on it.
type ActNowCard struct {
	InstanceID string
	// Noun is the instance entity's singular label.
	Noun string
	// MemberCount is len of the first each-step's members; MemberNoun is its One/Other.
	// Both stay zero/empty when the stream has no each step.
	MemberCount int
	MemberNoun  string
	Totals      []MeasureValue
	Members     []ActNowMember
	// ForYou is the viewer's substeps by title: what they can do now in the Now group,
	// what comes next in the Later group. Empty when RoleBlind (Platform Admin).
	ForYou []ActNowTask
}

// ActNowMember is one entity of the card's each step. Progress is nil when the card
// declares none, its denominator is 0, or the member is done.
type ActNowMember struct {
	ID       string
	Status   TaskStatus
	Progress *MeasureProgress
}

// ActNowTask is a substep title and how many times it applies to the instance.
type ActNowTask struct {
	Title string
	Count int
}

// PresentActNow is the Act now tab's entry: read the Open Domain and project it for op.
// It never reads History's records. No Domain head or a nil store is an empty Act now.
// Path and observer policy stay with the caller (op.RoleBlind → observer).
func PresentActNow(ctx context.Context, store OpenDomainStore, cfg OrgConfig, scope Scope, op OperatorIdentity) (ActNow, error) {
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
	return ProjectActNow(cfg, domain, op)
}

// openCard is an open instance's standing for the viewer, before its measures are read.
type openCard struct {
	instanceID string
	kind       ActNowGroupKind
	forYou     []ActNowTask
	steps      []actNowStep
	members    *streamMembers
}

// ProjectActNow projects Act now over the Open Domain for one viewer.
//
// A viewer with roles sees an instance in the Now group when a substep is todo for
// them, else in the Later group when one of their substeps is upcoming or idle, else
// not at all. op.RoleBlind (Platform Admin) is the observer: every open instance in one
// group, no For you. Each group lists the oldest instance first. Substep statuses come
// from the same slots as the instance timeline, so the two cannot disagree.
func ProjectActNow(cfg OrgConfig, domain Domain, op OperatorIdentity) (ActNow, error) {
	if cfg.Stream == nil {
		return ActNow{}, nil
	}
	plan, err := newCardPlan(cfg)
	if err != nil {
		return ActNow{}, err
	}
	anchorJob := cfg.Stream.Instance.Job
	ev := configExprDomain(cfg, domain, time.Now())
	ev.memoize()
	ev.ensureIndexes()
	_ = ev.bindings("", nil) // shared $domain bag before parallel workers

	anchors := make([]JobInstance, 0)
	for _, inst := range domain.JobInstances {
		if inst.JobID == anchorJob {
			anchors = append(anchors, inst)
		}
	}
	if len(anchors) == 0 {
		return ActNow{}, nil
	}

	open := make([]openCard, len(anchors))
	var wg sync.WaitGroup
	for i, inst := range anchors {
		wg.Add(1)
		go func(i int, inst JobInstance) {
			defer wg.Done()
			board := projectOpenInstanceBoard(cfg, ev, op, inst.ID)
			open[i] = openCard{instanceID: inst.ID, members: board.members}
			open[i].steps = actNowSteps(cfg, ev, board.wl, board.members, op, inst.ID)
			open[i].kind, open[i].forYou = actNowStanding(board.wl, open[i].steps, op)
		}(i, inst)
	}
	wg.Wait()

	// Measures are evaluated serially: an expr cell re-binds its variables in place.
	byKind := map[ActNowGroupKind][]ActNowCard{}
	for _, c := range open {
		if c.kind == "" {
			continue
		}
		byKind[c.kind] = append(byKind[c.kind], plan.build(cfg, ev, op, c))
	}
	created := func(card ActNowCard) time.Time {
		return ev.EntityMeta[cfg.Stream.Instance.Entity][card.InstanceID].CreatedAt
	}
	var out ActNow
	for _, kind := range []ActNowGroupKind{ActNowGroupNow, ActNowGroupLater, ActNowGroupOpen} {
		cards := byKind[kind]
		if len(cards) == 0 {
			continue
		}
		sort.SliceStable(cards, func(i, j int) bool {
			return actNowOlderFirst(created(cards[i]), created(cards[j]), cards[i].InstanceID, cards[j].InstanceID)
		})
		out.Groups = append(out.Groups, ActNowGroup{Kind: kind, Cards: cards})
	}
	return out, nil
}

// actNowOlderFirst orders by creation stamp, a zero stamp last, then by id.
func actNowOlderFirst(a, b time.Time, idA, idB string) bool {
	if za, zb := a.IsZero(), b.IsZero(); za != zb {
		return !za
	}
	if !a.Equal(b) {
		return a.Before(b)
	}
	return idA < idB
}

// actNowStep is one stream step's slots on one open instance: the anchor's or a once
// step's own Job instance, the members of an each step, or, for an each step with no
// members yet, one virtual slot of a Job that has not started.
type actNowStep struct {
	jobID   string
	wlJob   WorklistJob
	slots   []stepSlot
	virtual bool
}

// actNowSteps reads the slots of the stream's steps, the first occurrence of each Job,
// through the helpers the instance timeline uses.
func actNowSteps(cfg OrgConfig, ev *exprDomain, wl Worklist, members *streamMembers, op OperatorIdentity, instanceID string) []actNowStep {
	var out []actNowStep
	seen := map[string]bool{}
	for _, step := range cfg.Stream.Steps {
		if seen[step.Job] {
			continue
		}
		seen[step.Job] = true
		jobVal, ok := cfg.Jobs.Get(step.Job)
		if !ok {
			continue
		}
		job, ok := AsJob(jobVal)
		if !ok {
			continue
		}
		wlJob, _ := worklistJobByID(wl, step.Job)
		st := actNowStep{jobID: step.Job, wlJob: wlJob}
		switch {
		case step.Each == nil:
			if inst, ok := worklistInstance(wlJob, instanceID); ok {
				st.slots = []stepSlot{{ID: instanceID, Started: true, Finished: inst.Finished, Tasks: inst.Tasks, Blocked: inst.BlockedReasons}}
			}
		default:
			st.slots = eachStepSlots(ev, job, step, wlJob, op, members)
			if len(st.slots) == 0 {
				statuses, blocked := notStartedTaskStatuses(ev, job, wlJob, op, members.stream, "")
				st.slots, st.virtual = []stepSlot{{Tasks: statuses, Blocked: blocked}}, true
			}
		}
		out = append(out, st)
	}
	return out
}

// actNowStanding is the group an instance belongs to for the viewer and the For you
// titles that put it there. An empty kind hides the instance.
//
// Now pills are every todo substep. Later pills are, per slot, the first substep the
// viewer's roles can do that is not done, when it is upcoming or idle: what they will
// be asked to do next there.
func actNowStanding(wl Worklist, steps []actNowStep, op OperatorIdentity) (ActNowGroupKind, []ActNowTask) {
	if op.RoleBlind {
		return ActNowGroupOpen, nil
	}
	var now, later actNowTally
	for _, st := range steps {
		for _, slot := range st.slots {
			for _, taskID := range st.wlJob.TaskIDs {
				if slot.Tasks[taskID] == TaskStatusTodo {
					now.add(actNowTaskTitle(wl, st.jobID, taskID))
				}
			}
			for _, taskID := range st.wlJob.TaskIDs {
				chrome, _ := worklistTaskByID(st.wlJob, taskID)
				status, ok := slot.Tasks[taskID]
				if !ok {
					status = TaskStatusUpcoming
				}
				if status == TaskStatusDone || !rolesIntersect(op.Roles, chrome.Roles) {
					continue
				}
				if status == TaskStatusUpcoming || status == TaskStatusIdle {
					later.add(actNowTaskTitle(wl, st.jobID, taskID))
				}
				break
			}
		}
	}
	switch {
	case len(now.tasks) > 0:
		return ActNowGroupNow, now.tasks
	case len(later.tasks) > 0:
		return ActNowGroupLater, later.tasks
	}
	return "", nil
}

// actNowTally counts titles once each, in the order first seen.
type actNowTally struct {
	tasks []ActNowTask
	index map[string]int
}

func (t *actNowTally) add(title string) {
	if i, ok := t.index[title]; ok {
		t.tasks[i].Count++
		return
	}
	if t.index == nil {
		t.index = map[string]int{}
	}
	t.index[title] = len(t.tasks)
	t.tasks = append(t.tasks, ActNowTask{Title: title, Count: 1})
}

// cardPlan is what Config says an Act now card shows, resolved once per board.
type cardPlan struct {
	instanceNoun string
	plan         *measureSet
	show         []string
	step         StreamStep
}

// newCardPlan reads stream.card. A stream with no card.items has no totals and no chips.
func newCardPlan(cfg OrgConfig) (cardPlan, error) {
	s := cfg.Stream
	p := cardPlan{instanceNoun: EntityNouns(cfg, s.Instance.Entity).One}
	if s.Card == nil || s.Card.Items == nil {
		return p, nil
	}
	ms, err := compileMeasures(cfg)
	if err != nil {
		return cardPlan{}, err
	}
	for _, step := range s.Steps {
		if step.Job == strings.TrimSpace(s.Card.Items.Step) && step.Each != nil {
			p.step = step
			break
		}
	}
	p.show = s.Card.Show
	p.plan = ms.need(append(append([]string{}, p.show...), ms.progressKeys()...)...)
	return p, nil
}

func (p cardPlan) build(cfg OrgConfig, ev *exprDomain, op OperatorIdentity, c openCard) ActNowCard {
	memberCount, memberNoun := actNowMemberCount(cfg, c.members)
	card := ActNowCard{
		InstanceID: c.instanceID, Noun: p.instanceNoun,
		MemberCount: memberCount, MemberNoun: memberNoun,
		ForYou: c.forYou,
	}
	if p.plan == nil {
		return card
	}
	var rows []measureRow
	for _, st := range c.steps {
		if st.jobID != p.step.Job || st.virtual {
			continue
		}
		for _, slot := range st.slots {
			row := p.plan.row(ev, slot.ID)
			rows = append(rows, row)
			member := ActNowMember{ID: slot.ID, Status: actNowMemberStatus(slot, op.RoleBlind)}
			if member.Status != TaskStatusDone {
				if progress, ok := p.plan.progress(row); ok {
					member.Progress = &progress
				}
			}
			card.Members = append(card.Members, member)
		}
	}
	card.Totals = p.plan.values(p.plan.sum(rows), p.show)
	return card
}

// actNowMemberStatus is where one member stands for the viewer, read from its slot:
// done when its Job instance is finished, todo when the viewer has a todo Task on it,
// else upcoming while its Job has not started and active once it has. RoleBlind skips
// the viewer's own todo rollup (no personal work on the chip).
func actNowMemberStatus(slot stepSlot, roleBlind bool) TaskStatus {
	if slot.Finished {
		return TaskStatusDone
	}
	if !roleBlind {
		for _, status := range slot.Tasks {
			if status == TaskStatusTodo {
				return TaskStatusTodo
			}
		}
	}
	if !slot.Started {
		return TaskStatusUpcoming
	}
	return TaskStatusActive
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
