package access

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type Authorizer interface {
	CanAccess(ctx context.Context, user *User, resourceKind, resourceID string, resourceAttr map[string]interface{}, action string) (bool, error)
}

type Cerbos struct {
	url    string
	client *http.Client
	now    func() time.Time
}

func NewCerbos(url string, client *http.Client, now func() time.Time) *Cerbos {
	if client == nil {
		client = http.DefaultClient
	}
	if now == nil {
		now = time.Now
	}
	return &Cerbos{url: url, client: client, now: now}
}

func (a *Cerbos) checkResourceAction(ctx context.Context, principal map[string]interface{}, resourceKind, resourceID string, resourceAttr map[string]interface{}, action string) (bool, error) {
	request := map[string]interface{}{
		"requestId": fmt.Sprintf("req-%d", a.now().UnixNano()),
		"principal": principal,
		"resource": map[string]interface{}{
			"kind": resourceKind,
			"instances": map[string]interface{}{
				resourceID: map[string]interface{}{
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

func principalForAccountUser(user *User) (string, []string, map[string]interface{}) {
	if user == nil {
		return "", nil, nil
	}

	roles := []string{"authenticated"}
	if user.IsPlatformAdmin {
		roles = append(roles, "platform_admin")
	}
	if UserIsOrgAdmin(user) {
		roles = append(roles, "org_admin")
	}

	principalID := strings.TrimSpace(user.IdentityUserID)
	if principalID == "" && user.IsPlatformAdmin {
		principalID = platformAdminUserID()
	}

	attr := map[string]interface{}{
		"userId":          principalID,
		"identityUserId":  strings.TrimSpace(user.IdentityUserID),
		"orgSlug":         strings.TrimSpace(user.OrgSlug),
		"roleSlugs":       append([]string(nil), user.RoleSlugs...),
		"isPlatformAdmin": user.IsPlatformAdmin,
		"isOrgAdmin":      UserIsOrgAdmin(user),
		"status":          strings.TrimSpace(user.Status),
	}
	return principalID, roles, attr
}

func (a *Cerbos) CanAccess(ctx context.Context, user *User, resourceKind, resourceID string, resourceAttr map[string]interface{}, action string) (bool, error) {
	if user == nil {
		return false, nil
	}
	principalID, roles, attr := principalForAccountUser(user)
	return a.checkResourceAction(ctx,
		map[string]interface{}{
			"id":    principalID,
			"roles": roles,
			"attr":  attr,
		},
		strings.TrimSpace(resourceKind),
		strings.TrimSpace(resourceID),
		resourceAttr,
		strings.TrimSpace(action),
	)
}
