package org

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

const (
	taskResourceKind = "task"
	taskCommitAction = "commit"
	taskUploadAction = "upload"
)

// CerbosAuthorizer: product allow/deny only through Cerbos.
type CerbosAuthorizer struct {
	url    string
	client *http.Client
	now    func() time.Time
}

func NewCerbosAuthorizer(url string, client *http.Client, now func() time.Time) *CerbosAuthorizer {
	if client == nil {
		client = http.DefaultClient
	}
	if now == nil {
		now = time.Now
	}
	return &CerbosAuthorizer{url: url, client: client, now: now}
}

func (a *CerbosAuthorizer) AllowCommit(ctx context.Context, q AuthorizeCommit) (bool, error) {
	attr := taskAttr(q.Org, q.Stream, q.TaskPath, q.JobID, q.TaskID, q.RolesAllowed)
	attr["actingRole"] = q.Role
	attr["sequenceOk"] = q.SequenceOk
	attr["readyWhenOk"] = q.ReadyWhenOk
	return a.checkTask(ctx, q.Operator, cmp.Or(strings.TrimSpace(q.TaskPath), q.JobID+"/"+q.TaskID), attr, taskCommitAction)
}

func (a *CerbosAuthorizer) AllowUpload(ctx context.Context, q AuthorizeUpload) (bool, error) {
	path := q.Task.String()
	attr := taskAttr(q.Org, q.Stream, path, q.Task.JobID, q.Task.TaskID, q.RolesAllowed)
	return a.checkTask(ctx, q.Operator, path, attr, taskUploadAction)
}

func taskAttr(org, stream, taskPath, jobID, taskID string, rolesAllowed []string) map[string]any {
	return map[string]any{
		"orgSlug":      strings.TrimSpace(org),
		"stream":       strings.TrimSpace(stream),
		"taskPath":     strings.TrimSpace(taskPath),
		"jobId":        strings.TrimSpace(jobID),
		"taskId":       strings.TrimSpace(taskID),
		"rolesAllowed": append([]string{}, rolesAllowed...),
	}
}

func (a *CerbosAuthorizer) checkTask(ctx context.Context, op OperatorIdentity, resourceID string, attr map[string]any, action string) (bool, error) {
	if a == nil {
		return false, fmt.Errorf("org: cerbos authorizer required")
	}
	return a.check(ctx,
		map[string]any{
			"id":    cmp.Or(strings.TrimSpace(op.UserID), "anonymous"),
			"roles": []string{"authenticated"},
			"attr": map[string]any{
				"orgSlug":   strings.TrimSpace(op.Org),
				"roleSlugs": append([]string{}, op.Roles...),
			},
		},
		taskResourceKind, resourceID, attr, action,
	)
}

func (a *CerbosAuthorizer) check(ctx context.Context, principal map[string]any, resourceKind, resourceID string, resourceAttr map[string]any, action string) (bool, error) {
	request := map[string]any{
		"requestId": fmt.Sprintf("org-%d", a.now().UnixNano()),
		"principal": principal,
		"resource": map[string]any{
			"kind": resourceKind,
			"instances": map[string]any{
				resourceID: map[string]any{
					"attr": resourceAttr,
				},
			},
		},
		"actions": []string{action},
	}

	body, err := json.Marshal(request)
	if err != nil {
		return false, err
	}
	endpoint := strings.TrimSuffix(a.url, "/") + "/api/check"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := a.client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("cerbos status %d", resp.StatusCode)
	}

	var result struct {
		ResourceInstances map[string]struct {
			Actions map[string]string `json:"actions"`
		} `json:"resourceInstances"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return false, err
	}
	if res, ok := result.ResourceInstances[resourceID]; ok {
		if effect, ok := res.Actions[action]; ok {
			return strings.EqualFold(effect, "EFFECT_ALLOW"), nil
		}
	}
	return false, nil
}
