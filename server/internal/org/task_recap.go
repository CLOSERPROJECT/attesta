package org

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// Links attach to the page's rows only. Unknown address or no matching
// Submissions → ErrNotFound.
func (l *DomainLoader) LoadTaskRecap(
	ctx context.Context,
	scope Scope,
	streamInstanceID string,
	addr SubmissionAddress,
	page TaskRecapPage,
) (TaskRecapTable, error) {
	if l.Configs == nil {
		return TaskRecapTable{}, fmt.Errorf("org: stores required")
	}
	cfg, err := LoadActiveConfig(ctx, l.Configs, scope)
	if err != nil {
		return TaskRecapTable{}, err
	}
	return l.taskRecap(ctx, scope, cfg, streamInstanceID, addr, page)
}

func (l *DomainLoader) taskRecap(
	ctx context.Context,
	scope Scope,
	cfg OrgConfig,
	streamInstanceID string,
	addr SubmissionAddress,
	page TaskRecapPage,
) (TaskRecapTable, error) {
	scope, err := scope.Normalize()
	if err != nil {
		return TaskRecapTable{}, err
	}
	addr = addr.normalized()
	if !addr.valid() {
		return TaskRecapTable{}, fmt.Errorf("org: submission address required")
	}
	if l.Domains == nil {
		return TaskRecapTable{}, fmt.Errorf("org: stores required")
	}

	domain, err := ReadStreamInstanceDomain(ctx, l.Domains, cfg, scope, streamInstanceID)
	if err != nil {
		return TaskRecapTable{}, err
	}
	if len(submissionsMatching(domain.Submissions, addr)) == 0 {
		return TaskRecapTable{}, ErrNotFound
	}

	table, err := ProjectTaskRecap(cfg, domain, addr, page)
	if err != nil {
		return TaskRecapTable{}, err
	}

	if l.LinkStore != nil {
		for i := range table.Rows {
			links, err := l.LinkStore.Get(ctx, scope, addr, table.Rows[i].SubmissionID)
			if err != nil && !errors.Is(err, ErrNotFound) {
				return TaskRecapTable{}, err
			}
			if err == nil {
				table.Rows[i].Links = links
			}
		}
	}
	return table, nil
}

func schemaPropertyTitles(schema map[string]any) map[string]string {
	props, _ := schema["properties"].(map[string]any)
	if len(props) == 0 {
		return nil
	}
	out := make(map[string]string)
	for key, raw := range props {
		prop, _ := raw.(map[string]any)
		if prop == nil {
			continue
		}
		title, _ := prop["title"].(string)
		title = strings.TrimSpace(title)
		if title != "" {
			out[key] = title
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func nestedPropertyTitles(prop map[string]any) map[string]string {
	out := map[string]string{}
	var walk func(node map[string]any, path string)
	walk = func(node map[string]any, path string) {
		if items, isList := node["items"].(map[string]any); isList {
			walk(items, path)
			return
		}
		for name, title := range schemaPropertyTitles(node) {
			out[joinPath(path, name)] = title
		}
		props, _ := node["properties"].(map[string]any)
		for name, raw := range props {
			child, _ := raw.(map[string]any)
			walk(child, joinPath(path, name))
		}
	}
	walk(prop, "")
	if len(out) == 0 {
		return nil
	}
	return out
}

func submissionsMatching(subs []Submission, addr SubmissionAddress) []Submission {
	addr = addr.normalized()
	var out []Submission
	for _, s := range subs {
		if s.JobID == addr.JobID &&
			s.TaskID == addr.TaskID &&
			s.JobInstanceID == addr.JobInstanceID {
			out = append(out, s)
		}
	}
	return out
}
