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
	ID       string            `json:"id" yaml:"id"`
	When     string            `json:"when,omitempty" yaml:"when,omitempty"`
	Match    QrMatch           `json:"match" yaml:"match"`
	Eligible string            `json:"eligible,omitempty" yaml:"eligible,omitempty"`
	// Stream is an optional expr for StreamInstanceID when the match is a
	// provisional start (empty jobInstanceId) — ResolveStreamInstanceID is unbound then.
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
		seedScope := qrSeedScopeID(cfg, rule.Match.JobID, seed)
		cands := matchQrCandidates(cfg, wl, rule.Match, op, seedScope)
		switch len(cands) {
		case 0:
			return qrErr("zero", msgOr(rule.Messages.OnZero, "No destination"))
		case 1:
			nav := cands[0]
			nav.StreamInstanceID = ResolveStreamInstanceID(cfg, domain, nav.JobID, nav.JobInstanceID)
			if nav.StreamInstanceID == "" && strings.TrimSpace(rule.Stream) != "" {
				streamID, err := evalQrStream(rule.Stream, bindings)
				if err != nil {
					return qrErr("stream", "QR stream not evaluable")
				}
				nav.StreamInstanceID = streamID
			}
			// Provisional start: exclusivity / Domain gates live in Task readyWhen.
			// Bind Job.SeedField from QR seed as $instance.id (same as form projection).
			if strings.TrimSpace(nav.JobInstanceID) == "" {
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
	scopeID := ""
	if field := orgJobSeedField(job); field != "" && seed != nil {
		if v, ok := seed[field].(string); ok {
			scopeID = strings.TrimSpace(v)
		}
	}
	return readyWhenOkForCommit(ev, taskPayload(tc), scopeID, streamBindingFrom(cfg, streamID))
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

// qrSeedScopeID returns Job.SeedField's value from QR seed when present.
func qrSeedScopeID(cfg OrgConfig, jobID string, seed map[string]any) string {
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

// matchQrCandidates finds Worklist todos for the rule match. When seedScope is
// set (Job.SeedField from QR seed), only that Job instance matches — other open
// instances are not destinations for a different seed. When none exist and the
// matched Task is the Job's first Task, offers a provisional start (empty
// jobInstanceId) if the viewer has the first-Task roles. ResolveQR then folds
// Task readyWhen with QR seed scope for provisional navigates.
func matchQrCandidates(cfg OrgConfig, wl Worklist, match QrMatch, op OperatorIdentity, seedScope string) []QrNavigate {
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
			if seedScope != "" && inst.ID != seedScope {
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
	}
	if len(out) > 0 {
		return out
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
