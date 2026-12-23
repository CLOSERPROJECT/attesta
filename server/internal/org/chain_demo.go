package org

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// ChainDemo is one chain's demo.yaml: an ordered Commit script the seed replays
// so a freshly seeded stack already shows a traced Passport tree.
type ChainDemo struct {
	// File is the source path, for error messages.
	File  string
	Steps []DemoStep `yaml:"steps"`
}

// DemoStep is one Commit. Org and Stream pick the Org stream, Task is
// "<jobId>/<taskId>". Exactly one of Start (mint a new Job instance), Of (the
// instance an earlier step minted) or Instance (a literal id, or an entityOf
// ref) names the Job instance. Values may hold {passportOf: <stepId>} and
// {instanceOf: <stepId>} anywhere; they resolve to that step's Passport Digital
// Link path and Job instance id. In a File field, {file: <name>} uploads a generated sample
// of that name (by extension) as the step's person. {entityOf: <stepId>, kind: <entityKind>, nth: n}
// resolves to the id of the n-th (0-based) entity of that kind the step's Commit
// minted, in the order the Config minted them; the demo then never spells ids the
// Config derives from the plant day. {passportFrom: "<org>/<stream>[/<kind>]", nth: n} resolves to the
// newest Passport already issued by that source (the n-th newest, 0-based), so a
// demo can take inputs from another chain or from the Builtin stream.
type DemoStep struct {
	ID       string         `yaml:"id"`
	Org      string         `yaml:"org"`
	Stream   string         `yaml:"stream"`
	Task     string         `yaml:"task"`
	Role     string         `yaml:"role"`
	Start    bool           `yaml:"start"`
	Of       string         `yaml:"of"`
	Instance DemoInstance   `yaml:"instance"`
	Values   map[string]any `yaml:"values"`
}

// DemoInstance is a step's `instance:` target: a literal id or an entityOf ref.
type DemoInstance struct {
	ID  string
	Ref *entityRef
}

type entityRef struct {
	Step string
	Kind string
	Nth  int
}

func (d DemoInstance) isSet() bool { return d.ID != "" || d.Ref != nil }

func (d *DemoInstance) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		return n.Decode(&d.ID)
	}
	var m map[string]any
	if err := n.Decode(&m); err != nil {
		return err
	}
	ref, ok, err := parseEntityRef(m)
	if !ok && err == nil {
		err = errors.New("instance must be an id or {entityOf, kind[, nth]}")
	}
	d.Ref = ref
	return err
}

// parseEntityRef reports ok=false when m is not an entityOf ref at all.
func parseEntityRef(m map[string]any) (*entityRef, bool, error) {
	step, has := m["entityOf"]
	if !has {
		return nil, false, nil
	}
	ref := &entityRef{}
	ref.Step, _ = step.(string)
	ref.Kind, _ = m["kind"].(string)
	for k, v := range m {
		switch k {
		case "entityOf", "kind":
		case "nth":
			n, ok := v.(int)
			if !ok || n < 0 {
				return nil, true, fmt.Errorf("entityOf %q: nth must be a non-negative integer", ref.Step)
			}
			ref.Nth = n
		default:
			return nil, true, fmt.Errorf("entityOf %q: unknown key %q", ref.Step, k)
		}
	}
	if ref.Step == "" || ref.Kind == "" {
		return nil, true, errors.New("entityOf needs a step id and a kind")
	}
	return ref, true, nil
}

func (r entityRef) resolve(done map[string]replayedStep) (string, error) {
	prior, ok := done[r.Step]
	if !ok {
		return "", fmt.Errorf("entityOf %q names no earlier step", r.Step)
	}
	var ids []string
	for _, t := range prior.minted {
		if t.Entity == r.Kind {
			ids = append(ids, t.ID)
		}
	}
	if r.Nth >= len(ids) {
		return "", fmt.Errorf("entityOf %q: step minted %d %q entities, no nth %d", r.Step, len(ids), r.Kind, r.Nth)
	}
	return ids[r.Nth], nil
}

func parseChainDemo(file string, raw []byte) (ChainDemo, error) {
	demo := ChainDemo{File: file}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&demo); err != nil && !errors.Is(err, io.EOF) {
		return ChainDemo{}, err
	}
	seen := map[string]bool{}
	for i, s := range demo.Steps {
		where := demoStepName(demo.File, i, s)
		switch {
		case s.Org == "" || s.Stream == "" || s.Task == "":
			return ChainDemo{}, fmt.Errorf("%s: org, stream and task are required", where)
		case s.ID != "" && seen[s.ID]:
			return ChainDemo{}, fmt.Errorf("%s: id %q is used twice", where, s.ID)
		case !s.Start && s.Of == "" && !s.Instance.isSet():
			return ChainDemo{}, fmt.Errorf("%s: set start, of or instance", where)
		case s.Start && (s.Of != "" || s.Instance.isSet()) || s.Of != "" && s.Instance.isSet():
			return ChainDemo{}, fmt.Errorf("%s: start, of and instance are mutually exclusive", where)
		}
		if s.ID != "" {
			seen[s.ID] = true
		}
	}
	return demo, nil
}

func demoStepName(file string, i int, s DemoStep) string {
	name := fmt.Sprintf("%s step %d", file, i+1)
	if s.ID != "" {
		name += " (" + s.ID + ")"
	}
	return name
}

// replayClockBase makes issuedAt stable across seeds and orders upstream before downstream.
var replayClockBase = time.Date(2026, 1, 5, 9, 0, 0, 0, time.UTC)

type replayedStep struct {
	scope    Scope
	instance string
	// minted is the step's Commit mints in the order the transform ran them.
	minted []EntityTouch
}

type ReplayOptions struct {
	// SkipMissingUpstream logs and skips a demo whose passportFrom source (a
	// stream the demo does not write itself) has no issued Passport, instead of
	// failing. A seed that stages no pv-recovery lots, such as a Feragame-only
	// scope, leaves nothing for the chains that take Feragame lots as inputs.
	SkipMissingUpstream bool
	// Signer and PublicOrigin are as in SeedOptions.
	Signer       Signer
	PublicOrigin string
}

// ReplayChainDemos runs each demo script through TaskCommitter.Commit, the entry
// point the HTTP API uses, as the org's demo user. Demos run in dependency order
// (orderChainDemos). A chain replays only when every stream its script writes
// still has an empty Domain, so a re-seed that keeps Domain never repeats it;
// --replace empties Domains first and replays.
// files takes the samples a demo uploads; a demo with none does not need it.
func ReplayChainDemos(ctx context.Context, domains OpenDomainStore, configs ConfigStore, passports DPPStore, files FileStore, set ConfigSet) error {
	return ReplayChainDemosWith(ctx, domains, configs, passports, files, set, ReplayOptions{})
}

func ReplayChainDemosWith(ctx context.Context, domains OpenDomainStore, configs ConfigStore, passports DPPStore, files FileStore, set ConfigSet, opts ReplayOptions) error {
	if domains == nil || passports == nil {
		return nil
	}
	ordered, err := orderChainDemos(set)
	if err != nil {
		return fmt.Errorf("org seed: %w", err)
	}
	base, err := replayClockStart(ctx, passports, set)
	if err != nil {
		return fmt.Errorf("org seed: %w", err)
	}
	// One clock for all demos: an upstream demo's Passports stay older than its consumers'.
	tick := 0
	now := func() time.Time {
		tick++
		return base.Add(time.Duration(tick) * time.Minute)
	}
	for _, demo := range ordered {
		fresh, err := demoStreamsEmpty(ctx, domains, passports, demo)
		if err != nil {
			return fmt.Errorf("org seed: %s: %w", demo.File, err)
		}
		if !fresh {
			continue
		}
		if opts.SkipMissingUpstream {
			missing, err := missingUpstream(ctx, passports, demo)
			if err != nil {
				return fmt.Errorf("org seed: %s: %w", demo.File, err)
			}
			if missing != "" {
				log.Printf("warning: org seed: skipping chain demo %s: passportFrom %q has no issued Passport", demo.File, missing)
				continue
			}
		}
		if err := replayChainDemo(ctx, domains, configs, passports, files, demo, opts, now); err != nil {
			return fmt.Errorf("org seed: %w", err)
		}
	}
	return nil
}

// replayClockStart is replayClockBase, or the newest Passport already issued if
// later: Passports the Feragame stage issued must not postdate their consumers
// on the public trace.
func replayClockStart(ctx context.Context, passports DPPStore, set ConfigSet) (time.Time, error) {
	base := replayClockBase
	for _, cfg := range set.Configs {
		if cfg.DPP == nil {
			continue
		}
		scope := configScope(cfg)
		page, err := passports.List(ctx, PassportQuery{Sources: []PassportSource{{Org: scope.Org, Stream: scope.Stream}}, Limit: 1})
		if err != nil {
			return time.Time{}, err
		}
		if len(page.Items) == 0 {
			continue
		}
		issued, err := time.Parse(time.RFC3339, page.Items[0].IssuedAt)
		if err == nil && issued.After(base) {
			base = issued
		}
	}
	return base, nil
}

// orderChainDemos sorts demos so one whose streams take inputs from another
// demo's streams runs after it; ties break by file name so seeds are stable.
// Dependencies come from the Configs' declared inputs.from, not from the
// passportFrom refs, so the order is known before any step runs.
func orderChainDemos(set ConfigSet) ([]ChainDemo, error) {
	demos := slices.Clone(set.Demos)
	slices.SortStableFunc(demos, func(a, b ChainDemo) int { return strings.Compare(a.File, b.File) })

	writers := map[Scope][]int{}
	for i, d := range demos {
		for scope := range demoWrittenScopes(d) {
			writers[scope] = append(writers[scope], i)
		}
	}
	deps := make([]map[int]bool, len(demos))
	for i := range demos {
		deps[i] = map[int]bool{}
	}
	links, _ := PassportLinks(set.Configs)
	for _, link := range links {
		for _, i := range writers[link.To] {
			for _, w := range writers[link.From] {
				if w != i {
					deps[i][w] = true
				}
			}
		}
	}

	var out []ChainDemo
	placed := make([]bool, len(demos))
	for len(out) < len(demos) {
		next := -1
		for i := range demos {
			if placed[i] {
				continue
			}
			ready := true
			for w := range deps[i] {
				ready = ready && placed[w]
			}
			if ready {
				next = i
				break
			}
		}
		if next < 0 {
			var stuck []string
			for i, d := range demos {
				if !placed[i] {
					stuck = append(stuck, d.File)
				}
			}
			return nil, fmt.Errorf("chain demos depend on each other in a cycle: %s", strings.Join(stuck, ", "))
		}
		placed[next] = true
		out = append(out, demos[next])
	}
	return out, nil
}

// missingUpstream is the first passportFrom source of the demo that has no
// Passport, or "". A source the demo writes itself is skipped: its Passports
// appear only as the replay runs.
func missingUpstream(ctx context.Context, passports DPPStore, demo ChainDemo) (string, error) {
	written := demoWrittenScopes(demo)
	var walk func(v any) (string, error)
	walk = func(v any) (string, error) {
		switch x := v.(type) {
		case map[string]any:
			if src, ok := x["passportFrom"]; ok && (len(x) == 1 || len(x) == 2 && x["nth"] != nil) {
				spec, _ := src.(string)
				if parts := strings.Split(spec, "/"); len(parts) >= 2 && written[Scope{Org: parts[0], Stream: parts[1]}] {
					return "", nil
				}
				if _, err := passportFromSource(ctx, passports, src, x["nth"]); errors.Is(err, errNoUpstreamPassport) {
					return spec, nil
				}
				return "", nil
			}
			for _, item := range x {
				if spec, err := walk(item); spec != "" || err != nil {
					return spec, err
				}
			}
		case []any:
			for _, item := range x {
				if spec, err := walk(item); spec != "" || err != nil {
					return spec, err
				}
			}
		}
		return "", nil
	}
	for _, s := range demo.Steps {
		if spec, err := walk(s.Values); spec != "" || err != nil {
			return spec, err
		}
	}
	return "", nil
}

func demoWrittenScopes(d ChainDemo) map[Scope]bool {
	out := map[Scope]bool{}
	for _, s := range d.Steps {
		out[Scope{Org: s.Org, Stream: s.Stream}] = true
	}
	return out
}

// demoStreamsEmpty judges by content, not revision (a replace Put bumps the
// revision of an empty Domain). Open Domain omits closed records, so an issued
// Passport also counts as activity. Only streams the demo commits to count:
// upstream streams it merely reads through passportFrom are expected to be full.
func demoStreamsEmpty(ctx context.Context, domains OpenDomainStore, passports DPPStore, demo ChainDemo) (bool, error) {
	for _, s := range demo.Steps {
		scope := Scope{Org: s.Org, Stream: s.Stream}
		open, err := domains.GetOpen(ctx, scope)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return false, err
		}
		if len(open.JobInstances) > 0 || len(open.Submissions) > 0 {
			return false, nil
		}
		page, err := passports.List(ctx, PassportQuery{Sources: []PassportSource{{Org: s.Org, Stream: s.Stream}}, Limit: 1})
		if err != nil || len(page.Items) > 0 {
			return false, err
		}
	}
	return true, nil
}

func replayChainDemo(ctx context.Context, domains OpenDomainStore, configs ConfigStore, passports DPPStore, files FileStore, demo ChainDemo, opts ReplayOptions, now func() time.Time) error {
	committer := &TaskCommitter{
		Domains:      domains,
		Configs:      configs,
		Authorizer:   gatesAuthorizer{},
		DPPs:         passports,
		Signer:       opts.Signer,
		PublicOrigin: opts.PublicOrigin,
		Now:          now,
		Files:        files,
	}
	done := map[string]replayedStep{}
	for i, s := range demo.Steps {
		where := demoStepName(demo.File, i, s)
		scope := Scope{Org: s.Org, Stream: s.Stream}
		ref, err := ParseTaskPath(s.Task)
		if err != nil {
			return fmt.Errorf("%s: %w", where, err)
		}
		cfg, err := LoadActiveConfig(ctx, configs, scope)
		if err != nil {
			return fmt.Errorf("%s: %w", where, err)
		}
		op := OperatorIdentity{UserID: s.Org + "@demo.attesta.test", DisplayName: s.Org + "@demo.attesta.test", Org: s.Org, Roles: demoRole(cfg, ref, s)}
		req := CommitRequest{TaskPath: s.Task, JobInstanceID: s.Instance.ID, Value: map[string]any{}}
		if s.Instance.Ref != nil {
			id, err := s.Instance.Ref.resolve(done)
			if err != nil {
				return fmt.Errorf("%s: %w", where, err)
			}
			req.JobInstanceID = id
		}
		switch {
		case s.Start:
			req.Mint = startingNewMint()
		case s.Of != "":
			prior, ok := done[s.Of]
			if !ok {
				return fmt.Errorf("%s: of %q names no earlier step", where, s.Of)
			}
			req.JobInstanceID = prior.instance
		}
		if s.Values != nil {
			resolver := demoResolver{passports: passports, done: done, files: files,
				upload: Upload{Org: s.Org, Stream: s.Stream, JobID: ref.JobID, JobInstanceID: req.JobInstanceID, TaskID: ref.TaskID, UserID: op.UserID}}
			resolved, err := resolver.resolve(ctx, s.Values, "")
			if err != nil {
				return fmt.Errorf("%s: %w", where, err)
			}
			req.Value = resolved.(map[string]any)
		}
		res, err := committer.Commit(ctx, scope, op, req)
		if err != nil {
			return fmt.Errorf("%s: commit %s/%s %s: %w", where, s.Org, s.Stream, s.Task, err)
		}
		if s.ID != "" {
			done[s.ID] = replayedStep{scope: scope, instance: res.JobInstanceID, minted: mintedBy(res)}
		}
	}
	return nil
}

func mintedBy(res CommitResult) []EntityTouch {
	var out []EntityTouch
	for _, sub := range res.Domain.Submissions {
		if sub.Timestamp != res.SubmissionID {
			continue
		}
		for _, t := range sub.EntitiesTouched {
			if t.Op == "mint" {
				out = append(out, t)
			}
		}
	}
	return out
}

// demoRole is the one role the demo person holds in a step, so that the Submission says what the
// script says.
func demoRole(cfg OrgConfig, ref TaskPathRef, s DemoStep) []string {
	if s.Role != "" {
		return []string{s.Role}
	}
	allowed := rolesAllowedForPath(cfg, ref)
	return allowed[:min(len(allowed), 1)]
}

type demoResolver struct {
	passports DPPStore
	done      map[string]replayedStep
	files     FileStore
	// upload says who uploads for which Task; the field path comes from where a file sits.
	upload Upload
}

// at is the path of v in the form, as fileField.Path spells it.
func (r demoResolver) resolve(ctx context.Context, v any, at string) (any, error) {
	switch x := v.(type) {
	case map[string]any:
		if ref, ok, err := parseEntityRef(x); ok {
			if err != nil {
				return nil, err
			}
			return ref.resolve(r.done)
		}
		if name, ok := demoFileName(x); ok {
			target := r.upload
			target.Field = at
			return demoUpload(ctx, r.files, target, name)
		}
		if src, ok := x["passportFrom"]; ok && (len(x) == 1 || len(x) == 2 && x["nth"] != nil) {
			return passportFromSource(ctx, r.passports, src, x["nth"])
		}
		if len(x) == 1 {
			for key, ref := range x {
				if key != "passportOf" && key != "instanceOf" {
					break
				}
				id, _ := ref.(string)
				prior, ok := r.done[id]
				if !ok {
					return nil, fmt.Errorf("%s %q names no earlier step", key, id)
				}
				if key == "instanceOf" {
					return prior.instance, nil
				}
				rec, err := r.passports.Get(ctx, prior.scope, prior.instance)
				if err != nil {
					return nil, fmt.Errorf("passportOf %q: no Passport issued for %s: %w", id, strings.TrimSpace(prior.instance), err)
				}
				return rec.DigitalLink, nil
			}
		}
		out := make(map[string]any, len(x))
		for k, item := range x {
			resolved, err := r.resolve(ctx, item, joinPath(at, k))
			if err != nil {
				return nil, err
			}
			out[k] = resolved
		}
		return out, nil
	case []any:
		out := make([]any, len(x))
		for i, item := range x {
			// The files of one field share its path; rows of a list add "[]" to it.
			itemAt := at + "[]"
			if m, ok := item.(map[string]any); ok {
				if _, isFile := demoFileName(m); isFile {
					itemAt = at
				}
			}
			resolved, err := r.resolve(ctx, item, itemAt)
			if err != nil {
				return nil, err
			}
			out[i] = resolved
		}
		return out, nil
	}
	return v, nil
}

func demoFileName(m map[string]any) (string, bool) {
	name, ok := m["file"].(string)
	return name, ok && len(m) == 1
}

var errNoUpstreamPassport = errors.New("no Passport")

// passportFromSource resolves {passportFrom: "<org>/<stream>[/<kind>]", nth: n}.
func passportFromSource(ctx context.Context, passports DPPStore, source, nth any) (any, error) {
	spec, _ := source.(string)
	parts := strings.Split(spec, "/")
	if len(parts) < 2 || len(parts) > 3 || slices.Contains(parts, "") {
		return nil, fmt.Errorf("passportFrom %q: want <org>/<stream>[/<kind>]", spec)
	}
	n := 0
	if nth != nil {
		f, ok := nth.(int)
		if !ok || f < 0 || f >= maxPassportPageLimit {
			return nil, fmt.Errorf("passportFrom %q: nth must be an integer from 0 to %d", spec, maxPassportPageLimit-1)
		}
		n = f
	}
	src := PassportSource{Org: parts[0], Stream: parts[1]}
	if len(parts) == 3 {
		src.Kind = parts[2]
	}
	page, err := passports.List(ctx, PassportQuery{Sources: []PassportSource{src}, Limit: n + 1})
	if err != nil {
		return nil, fmt.Errorf("passportFrom %q: %w", spec, err)
	}
	if len(page.Items) <= n {
		return nil, fmt.Errorf("passportFrom %q: %w at position %d (%d issued so far)", spec, errNoUpstreamPassport, n, len(page.Items))
	}
	return page.Items[n].DigitalLink, nil
}
