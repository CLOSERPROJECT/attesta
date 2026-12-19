package org

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

type QrConfig struct {
	Rules []QrRule `json:"rules" yaml:"rules"`
}

type QrRule struct {
	ID       string  `json:"id" yaml:"id"`
	When     string  `json:"when,omitempty" yaml:"when,omitempty"`
	Match    QrMatch `json:"match" yaml:"match"`
	Eligible string  `json:"eligible,omitempty" yaml:"eligible,omitempty"`
	// Stream is an optional expr for StreamInstanceID when ResolveStreamInstanceID
	// is unbound (provisional start) and the Worklist match did not already carry
	// a stream instance — jump hint only (ADR-0011 / ADR-0014).
	Stream   string            `json:"stream,omitempty" yaml:"stream,omitempty"`
	Seed     map[string]string `json:"seed,omitempty" yaml:"seed,omitempty"`
	Messages QrMessages        `json:"messages,omitempty" yaml:"messages,omitempty"`
}

type QrMatch struct {
	JobID  string `json:"jobId" yaml:"jobId"`
	TaskID string `json:"taskId" yaml:"taskId"`
}

type QrMessages struct {
	OnZero       string `json:"onZero,omitempty" yaml:"onZero,omitempty"`
	OnMany       string `json:"onMany,omitempty" yaml:"onMany,omitempty"`
	OnIneligible string `json:"onIneligible,omitempty" yaml:"onIneligible,omitempty"`
}

type QrNavigate struct {
	JobID            string `json:"jobId"`
	JobInstanceID    string `json:"jobInstanceId"`
	TaskID           string `json:"taskId"`
	StreamInstanceID string `json:"streamInstanceId,omitempty"`
}

type QrResolveError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type QrResolveResult struct {
	Navigate *QrNavigate     `json:"navigate,omitempty"`
	Seed     map[string]any  `json:"seed,omitempty"`
	Error    *QrResolveError `json:"error,omitempty"`
}

// DecodeScanEntityID extracts entityId from a cold-link URL/query or treats raw as bare id.
// Fixed convention — no Config parse. URL-shaped input without entityId yields "".
func DecodeScanEntityID(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if u, err := url.Parse(raw); err == nil {
		if id := strings.TrimSpace(u.Query().Get("entityId")); id != "" {
			return id
		}
		// Absolute or query-only URL without entityId is not a bare id.
		if u.Scheme != "" || strings.HasPrefix(raw, "?") {
			return ""
		}
	}
	if i := strings.Index(raw, "entityId="); i >= 0 {
		rest := raw[i+len("entityId="):]
		if end := strings.IndexAny(rest, "&#"); end >= 0 {
			rest = rest[:end]
		}
		if id, err := url.QueryUnescape(rest); err == nil {
			return strings.TrimSpace(id)
		}
		return strings.TrimSpace(rest)
	}
	return raw
}

// ResolveQR runs Org Config qr.rules against the viewer Worklist (unfiltered: QR may jump instances).
// First when-matching rule owns the outcome (eligible / zero / one / many).
func ResolveQR(cfg OrgConfig, domain Domain, op OperatorIdentity, raw string) QrResolveResult {
	if cfg.QR == nil || len(cfg.QR.Rules) == 0 {
		return qrErr("no-rule", "No QR rule configured")
	}
	entityID := DecodeScanEntityID(raw)
	ev := configExprDomain(cfg, domain, time.Now())
	bindings := ev.bindings("", nil)
	bindings["scan"] = map[string]any{"entityId": entityID}
	wl := projectWorklistUnfiltered(cfg, domain, op)

	for _, rule := range cfg.QR.Rules {
		if strings.TrimSpace(rule.When) != "" {
			v, err := evaluateExpr(rule.When, map[string]any{}, bindings)
			if err != nil || !truthy(v) {
				continue
			}
		}
		if strings.TrimSpace(rule.Eligible) != "" {
			v, err := evaluateExpr(rule.Eligible, map[string]any{}, bindings)
			if err != nil || !truthy(v) {
				return qrErr("ineligible", msgOr(rule.Messages.OnIneligible, "Ineligible"))
			}
		}
		seed, err := evalQrSeed(rule.Seed, bindings)
		if err != nil {
			return qrErr("seed", "QR seed not evaluable")
		}
		projectionSeed := qrProjectionSeedID(cfg, rule.Match.JobID, seed)
		cands := matchQrCandidates(cfg, wl, rule.Match, op, projectionSeed)
		switch len(cands) {
		case 0:
			// Seed-bound first Task: eligible passed but Worklist omitted the
			// provisional todo → Domain readyWhen gate (not "no destination").
			if qrSeedBoundProvisionalGated(cfg, rule.Match, op, projectionSeed) {
				return qrErr("ineligible", msgOr(rule.Messages.OnIneligible, "Ineligible"))
			}
			return qrErr("zero", msgOr(rule.Messages.OnZero, "No destination"))
		case 1:
			nav := cands[0]
			if nav.StreamInstanceID == "" {
				nav.StreamInstanceID = ResolveStreamInstanceID(cfg, domain, nav.JobID, nav.JobInstanceID)
			}
			if nav.StreamInstanceID == "" && strings.TrimSpace(rule.Stream) != "" {
				streamID, err := evalQrStream(rule.Stream, bindings)
				if err != nil {
					return qrErr("stream", "QR stream not evaluable")
				}
				nav.StreamInstanceID = streamID
			}
			// Classic (non-SeedField) synth only: fold unbound readyWhen.
			// Seed-bound provisionals already passed Worklist readyWhen.
			if strings.TrimSpace(nav.JobInstanceID) == "" && !qrMatchHasSeedField(cfg, rule.Match.JobID) {
				if !qrProvisionalReadyWhenOk(cfg, ev, nav, seed, nav.StreamInstanceID) {
					return qrErr("ineligible", msgOr(rule.Messages.OnIneligible, "Ineligible"))
				}
			}
			return QrResolveResult{Navigate: &nav, Seed: seed}
		default:
			return qrErr("many", msgOr(rule.Messages.OnMany, "Multiple destinations"))
		}
	}
	return qrErr("no-rule", "No QR rule for this code")
}

// qrProvisionalReadyWhenOk evaluates first-Task readyWhen for a provisional QR
// navigate. When Job.SeedField is set, seed[field] binds as $instance.id.
func qrProvisionalReadyWhenOk(cfg OrgConfig, ev *exprDomain, nav QrNavigate, seed map[string]any, streamID string) bool {
	jobVal, ok := cfg.Jobs.Get(nav.JobID)
	if !ok {
		return false
	}
	job, ok := AsJob(jobVal)
	if !ok {
		return false
	}
	tc, ok := TaskByID(job.Tasks, nav.TaskID)
	if !ok {
		return false
	}
	projectionSeed := ""
	if field := orgJobSeedField(job); field != "" && seed != nil {
		if v, ok := seed[field].(string); ok {
			projectionSeed = strings.TrimSpace(v)
		}
	}
	return readyWhenOkForCommit(ev, taskPayload(tc), projectionSeed, streamBindingFrom(cfg, streamID))
}

func qrErr(code, message string) QrResolveResult {
	return QrResolveResult{Error: &QrResolveError{Code: code, Message: message}}
}

func msgOr(authored, fallback string) string {
	if strings.TrimSpace(authored) != "" {
		return authored
	}
	return fallback
}

// qrProjectionSeedID returns Job.SeedField's value from QR seed when present.
func qrProjectionSeedID(cfg OrgConfig, jobID string, seed map[string]any) string {
	jobVal, ok := cfg.Jobs.Get(strings.TrimSpace(jobID))
	if !ok {
		return ""
	}
	job, ok := AsJob(jobVal)
	if !ok {
		return ""
	}
	field := orgJobSeedField(job)
	if field == "" || seed == nil {
		return ""
	}
	v, _ := seed[field].(string)
	return strings.TrimSpace(v)
}

func qrMatchHasSeedField(cfg OrgConfig, jobID string) bool {
	jobVal, ok := cfg.Jobs.Get(strings.TrimSpace(jobID))
	if !ok {
		return false
	}
	job, ok := AsJob(jobVal)
	if !ok {
		return false
	}
	return orgJobSeedField(job) != ""
}

// qrSeedBoundProvisionalGated reports whether a zero-candidate outcome should be
// ineligible: match is the Job's first Task, SeedField + projectionSeed are set, and
// the viewer has the Task roles — Worklist omitted the provisional because
// readyWhen failed (Domain gate), not because the viewer cannot act.
func qrSeedBoundProvisionalGated(cfg OrgConfig, match QrMatch, op OperatorIdentity, projectionSeed string) bool {
	if strings.TrimSpace(projectionSeed) == "" || !qrMatchHasSeedField(cfg, match.JobID) {
		return false
	}
	jobID := strings.TrimSpace(match.JobID)
	taskID := strings.TrimSpace(match.TaskID)
	jobVal, ok := cfg.Jobs.Get(jobID)
	if !ok {
		return false
	}
	job, ok := AsJob(jobVal)
	if !ok {
		return false
	}
	ordered := OrderedTaskIDs(job.Tasks)
	if len(ordered) == 0 || ordered[0] != taskID {
		return false
	}
	tc, ok := TaskByID(job.Tasks, taskID)
	if !ok {
		return false
	}
	roles := rolesFromTask(tc)
	return len(roles) > 0 && rolesIntersect(op.Roles, roles)
}

// matchQrCandidates finds Worklist todos for the rule match. When projectionSeed is
// set (Job.SeedField from QR seed), only that Job instance or seed-bound
// provisional start matches. Prefers Worklist ProvisionalStarts over synthesizing
// a first-Task candidate outside the board. Classic synth remains only for Jobs
// without SeedField when no Worklist todo exists and the match is the first Task.
func matchQrCandidates(cfg OrgConfig, wl Worklist, match QrMatch, op OperatorIdentity, projectionSeed string) []QrNavigate {
	jobID := strings.TrimSpace(match.JobID)
	taskID := strings.TrimSpace(match.TaskID)
	if jobID == "" || taskID == "" {
		return nil
	}
	var out []QrNavigate
	for _, job := range wl.Jobs {
		if job.JobID != jobID {
			continue
		}
		for _, inst := range job.Instances {
			if projectionSeed != "" && inst.ID != projectionSeed {
				continue
			}
			if inst.Tasks[taskID] == TaskStatusTodo {
				out = append(out, QrNavigate{
					JobID:         jobID,
					JobInstanceID: inst.ID,
					TaskID:        taskID,
				})
			}
		}
		for _, p := range job.ProvisionalStarts {
			if p.TaskID != taskID {
				continue
			}
			if projectionSeed != "" && !provisionalStartSeedMatches(p, projectionSeed) {
				continue
			}
			out = append(out, QrNavigate{
				JobID:            jobID,
				JobInstanceID:    "",
				TaskID:           taskID,
				StreamInstanceID: p.StreamInstanceID,
			})
		}
	}
	if len(out) > 0 {
		return out
	}
	// Shrink synth: SeedField Jobs are Worklist-only (ADR-0011).
	if qrMatchHasSeedField(cfg, jobID) {
		return nil
	}
	jobVal, ok := cfg.Jobs.Get(jobID)
	if !ok {
		return nil
	}
	job, ok := AsJob(jobVal)
	if !ok {
		return nil
	}
	ordered := OrderedTaskIDs(job.Tasks)
	if len(ordered) == 0 || ordered[0] != taskID {
		return nil
	}
	tc, ok := TaskByID(job.Tasks, taskID)
	if !ok {
		return nil
	}
	roles := rolesFromTask(tc)
	if len(roles) == 0 || !rolesIntersect(op.Roles, roles) {
		return nil
	}
	return []QrNavigate{{
		JobID:         jobID,
		JobInstanceID: "",
		TaskID:        taskID,
	}}
}

func provisionalStartSeedMatches(p WorklistProvisionalStart, projectionSeed string) bool {
	if len(p.Seed) == 0 {
		return false
	}
	for _, v := range p.Seed {
		if strings.TrimSpace(v) == projectionSeed {
			return true
		}
	}
	return false
}

func evalQrSeed(seed map[string]string, bindings ExprBindings) (map[string]any, error) {
	if len(seed) == 0 {
		return map[string]any{}, nil
	}
	out := make(map[string]any, len(seed))
	for key, expr := range seed {
		v, err := evaluateExpr(expr, map[string]any{}, bindings)
		if err != nil {
			return nil, err
		}
		out[key] = v
	}
	return out, nil
}

func evalQrStream(expr string, bindings ExprBindings) (string, error) {
	v, err := evaluateExpr(expr, map[string]any{}, bindings)
	if err != nil {
		return "", err
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("stream expr must evaluate to a string")
	}
	return strings.TrimSpace(s), nil
}
