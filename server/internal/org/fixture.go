package org

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed fixtures/feragame-config.yaml
var feragameConfigYAML []byte

//go:embed fixtures/second-stream-config.yaml
var secondStreamConfigYAML []byte

// LoadFeragameConfigFixture parses the embedded Feragame YAML and renames
// steps/substeps → jobs/tasks so Load speaks living nouns only.
func LoadFeragameConfigFixture() (OrgConfig, error) {
	return ParseOrgConfigYAML(feragameConfigYAML)
}

// LoadSecondStreamConfigFixture parses the embedded minimal second-stream YAML
// used by isolation tests (not seeded for demo).
func LoadSecondStreamConfigFixture() (OrgConfig, error) {
	return ParseOrgConfigYAML(secondStreamConfigYAML)
}

// ParseOrgConfigYAML parses authored Org Config YAML bytes into an OrgConfig with Job/Task keys.
func ParseOrgConfigYAML(raw []byte) (OrgConfig, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return OrgConfig{}, fmt.Errorf("parse feragame-config yaml: %w", err)
	}
	doc := mappingContent(&root)
	if doc == nil {
		return OrgConfig{}, fmt.Errorf("feragame-config YAML root must be a mapping")
	}
	if err := rejectUnknownKeys(doc, configRootKeys, "config root"); err != nil {
		return OrgConfig{}, err
	}

	id, err := requiredString(doc, "id")
	if err != nil {
		return OrgConfig{}, err
	}
	org, _ := optionalString(doc, "org")
	timezone, _ := optionalString(doc, "timezone")

	stepsNode := child(doc, "steps")
	if stepsNode == nil {
		return OrgConfig{}, fmt.Errorf("feragame-config YAML requires steps")
	}
	stepsMap := mappingContent(stepsNode)
	if stepsMap == nil {
		return OrgConfig{}, fmt.Errorf("feragame-config YAML steps must be a mapping")
	}

	jobs := newOrderedObject()
	roleSet := map[string]struct{}{}
	var roleOrder []string
	var roleDefs []RoleDef

	if rolesNode := child(doc, "roles"); rolesNode != nil {
		authored, err := parseAuthoredRoles(rolesNode)
		if err != nil {
			return OrgConfig{}, err
		}
		roleDefs = authored
		for _, def := range authored {
			if _, ok := roleSet[def.Slug]; ok {
				continue
			}
			roleSet[def.Slug] = struct{}{}
			roleOrder = append(roleOrder, def.Slug)
		}
	}

	for i := 0; i < len(stepsMap.Content); i += 2 {
		jobID := stepsMap.Content[i].Value
		jobNode := stepsMap.Content[i+1]
		job, roles, err := parseJob(jobID, jobNode)
		if err != nil {
			return OrgConfig{}, err
		}
		jobs.Set(jobID, job)
		for _, role := range roles {
			if _, ok := roleSet[role]; ok {
				continue
			}
			roleSet[role] = struct{}{}
			roleOrder = append(roleOrder, role)
		}
	}

	cfg := OrgConfig{
		ID:       id,
		Org:      org,
		Timezone: timezone,
		Jobs:     jobs,
		RoleDefs: roleDefs,
		Roles:    roleOrder,
	}
	if domainNode := child(doc, "domain"); domainNode != nil {
		if err := domainNode.Decode(&cfg.Domain); err != nil {
			return OrgConfig{}, fmt.Errorf("decode domain: %w", err)
		}
	}
	if catalogsNode := child(doc, "catalogs"); catalogsNode != nil {
		var catalogs any
		if err := catalogsNode.Decode(&catalogs); err != nil {
			return OrgConfig{}, fmt.Errorf("decode catalogs: %w", err)
		}
		if m, ok := catalogs.(map[string]any); ok {
			cfg.Catalogs = m
		}
	}
	if qrNode := child(doc, "qr"); qrNode != nil {
		var qr QrConfig
		if err := qrNode.Decode(&qr); err != nil {
			return OrgConfig{}, fmt.Errorf("decode qr: %w", err)
		}
		cfg.QR = &qr
	}
	if dppNode := child(doc, "dpp"); dppNode != nil {
		var dpp DPPConfig
		if err := dppNode.Decode(&dpp); err != nil {
			return OrgConfig{}, fmt.Errorf("decode dpp: %w", err)
		}
		cfg.DPP = &dpp
	}
	if streamNode := child(doc, "stream"); streamNode != nil {
		if err := rejectUnknownStructKeys(streamNode, reflect.TypeFor[StreamConfig](), "stream"); err != nil {
			return OrgConfig{}, err
		}
		var stream StreamConfig
		if err := streamNode.Decode(&stream); err != nil {
			return OrgConfig{}, fmt.Errorf("decode stream: %w", err)
		}
		cfg.Stream = &stream
	}
	if err := ValidateOrgConfig(cfg); err != nil {
		return OrgConfig{}, err
	}
	// The version follows the content: a stored version never changes, so an
	// edited file has to seed as a new one.
	_, digest, err := encodeConfig(cfg)
	if err != nil {
		return OrgConfig{}, fmt.Errorf("org: config encode: %w", err)
	}
	cfg.Version = digest[:12]
	return cfg, nil
}

// configRootKeys and jobKeys are the authored keys the parser reads; a typo would
// otherwise be dropped silently. New Config capabilities extend these lists.
var (
	configRootKeys = []string{"id", "org", "timezone", "roles", "stream", "domain", "catalogs", "qr", "dpp", "steps"}
	jobKeys        = []string{"repeatable", "instanceId", "label", "title", "startLabel", "seedField", "color", "startsWhen", "substeps"}
	// taskKeys is linted for fixtures only: runtime Tasks stay open maps so
	// stored Configs keep loading.
	taskKeys = []string{
		"id", "title", "roles", "schema", "uiSchema", "chrome", "onSubmit", "onCommit", "submit",
		"reads", "derived", "doneWhen", "readyWhen", "blockedReason", "dynamicProperties",
		"enumCatalogs", "enumReads", "recap", "scope", "initialData", "inputFields",
	}
)

func rejectUnknownKeys(m *yaml.Node, allowed []string, where string) error {
	for i := 0; i+1 < len(m.Content); i += 2 {
		key := m.Content[i]
		if !slices.Contains(allowed, key.Value) {
			return fmt.Errorf("unknown key %q at %s (line %d)", key.Value, where, key.Line)
		}
	}
	return nil
}

// rejectUnknownStructKeys walks n against the yaml tags of t and rejects any key
// that decoding would drop. A field tagged `retired` is not entered, so that
// validation can say why it is gone.
func rejectUnknownStructKeys(n *yaml.Node, t reflect.Type, path string) error {
	for n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if n.Kind == yaml.SequenceNode && t.Kind() == reflect.Slice {
		for i, item := range n.Content {
			if err := rejectUnknownStructKeys(item, t.Elem(), fmt.Sprintf("%s[%d]", path, i)); err != nil {
				return err
			}
		}
	}
	if n.Kind != yaml.MappingNode || (t.Kind() != reflect.Struct && t.Kind() != reflect.Map) {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, val := n.Content[i], n.Content[i+1]
		if key.ShortTag() == "!!merge" {
			merged := []*yaml.Node{val}
			if val.Kind == yaml.SequenceNode {
				merged = val.Content
			}
			for _, m := range merged {
				if err := rejectUnknownStructKeys(m, t, path); err != nil {
					return err
				}
			}
			continue
		}
		at := path + "." + key.Value
		if t.Kind() == reflect.Map {
			if err := rejectUnknownStructKeys(val, t.Elem(), at); err != nil {
				return err
			}
			continue
		}
		field, ok := yamlField(t, key.Value)
		if !ok {
			err := fmt.Errorf("unknown key %q at %s (line %d)", key.Value, at, key.Line)
			if t == reflect.TypeFor[StreamEach]() {
				return fmt.Errorf("%w: %w", err, streamEachKeyError(key.Value))
			}
			return err
		}
		if field.Tag.Get("retired") != "" {
			continue
		}
		if err := rejectUnknownStructKeys(val, field.Type, at); err != nil {
			return err
		}
	}
	return nil
}

func yamlField(t reflect.Type, key string) (reflect.StructField, bool) {
	for i := range t.NumField() {
		field := t.Field(i)
		if name, _, _ := strings.Cut(field.Tag.Get("yaml"), ","); name == key {
			return field, true
		}
	}
	return reflect.StructField{}, false
}

// LintTaskKeys reports Task keys outside the known set. Fixtures-only: it runs
// in tests, never on load.
func LintTaskKeys(cfg OrgConfig) error {
	var problems []string
	for _, jobID := range cfg.Jobs.Keys {
		val, _ := cfg.Jobs.Get(jobID)
		job, ok := AsJob(val)
		if !ok {
			continue
		}
		for _, task := range job.Tasks {
			payload := taskPayload(task)
			for key := range payload {
				if !slices.Contains(taskKeys, key) {
					problems = append(problems, fmt.Sprintf("jobs.%s task %v: unknown key %q", jobID, payload["id"], key))
				}
			}
		}
	}
	if len(problems) == 0 {
		return nil
	}
	slices.Sort(problems)
	return errors.New(strings.Join(problems, "; "))
}

// SeedFixtureConfigStore puts the Feragame Org Config as the Active Config version for its stream.
func SeedFixtureConfigStore(store ConfigStore) (OrgConfig, error) {
	cfg, err := LoadFeragameConfigFixture()
	if err != nil {
		return OrgConfig{}, err
	}
	scope, err := ScopeFromConfig(cfg)
	if err != nil {
		return OrgConfig{}, fmt.Errorf("feragame-config fixture: %w", err)
	}
	ctx := context.Background()
	if err := store.Put(ctx, scope, cfg.Version, cfg); err != nil {
		return OrgConfig{}, err
	}
	if err := store.SetActiveVersion(ctx, scope, cfg.Version); err != nil {
		return OrgConfig{}, err
	}
	return cfg, nil
}

// FeragameScope is the (org, stream) of the embedded Feragame fixture.
func FeragameScope() Scope {
	return Scope{Org: "feragame", Stream: "pv-recovery"}
}

func parseJob(jobID string, node *yaml.Node) (Job, []string, error) {
	m := mappingContent(node)
	if m == nil {
		return Job{}, nil, fmt.Errorf("jobs.%s must be a mapping", jobID)
	}
	if err := rejectUnknownKeys(m, jobKeys, "jobs."+jobID); err != nil {
		return Job{}, nil, err
	}
	repeatable, err := requiredBool(m, "repeatable")
	if err != nil {
		return Job{}, nil, fmt.Errorf("jobs.%s: %w", jobID, err)
	}
	instanceID, err := requiredString(m, "instanceId")
	if err != nil {
		return Job{}, nil, fmt.Errorf("jobs.%s: %w", jobID, err)
	}
	label, err := requiredString(m, "label")
	if err != nil {
		return Job{}, nil, fmt.Errorf("jobs.%s: %w", jobID, err)
	}
	substepsNode := child(m, "substeps")
	if substepsNode == nil || substepsNode.Kind != yaml.SequenceNode || len(substepsNode.Content) == 0 {
		return Job{}, nil, fmt.Errorf("jobs.%s.tasks (from substeps) must be a non-empty list", jobID)
	}

	tasks := make([]TaskConfig, 0, len(substepsNode.Content))
	var roles []string
	for i, taskNode := range substepsNode.Content {
		task, taskRoles, err := decodeFixtureTask(jobID, fmt.Sprintf("tasks[%d]", i), taskNode)
		if err != nil {
			return Job{}, nil, err
		}
		tasks = append(tasks, task)
		roles = append(roles, taskRoles...)
	}
	if err := validateTaskConfigs(tasks); err != nil {
		return Job{}, nil, fmt.Errorf("jobs.%s: %w", jobID, err)
	}

	job := Job{
		Repeatable: repeatable,
		InstanceID: instanceID,
		Label:      label,
		Tasks:      tasks,
	}
	if title, ok := optionalString(m, "title"); ok {
		job.Title = title
	}
	if startLabel, ok := optionalString(m, "startLabel"); ok {
		job.StartLabel = startLabel
	}
	if seedField, ok := optionalString(m, "seedField"); ok {
		job.SeedField = seedField
	}
	if color, ok := optionalString(m, "color"); ok {
		job.Color = color
	}
	if swNode := child(m, "startsWhen"); swNode != nil {
		sw, err := parseStartsWhen(jobID, swNode)
		if err != nil {
			return Job{}, nil, err
		}
		job.StartsWhen = sw
	}
	return job, roles, nil
}

// decodeFixtureTask decodes one YAML leaf Task under a Job.
func decodeFixtureTask(jobID, path string, node *yaml.Node) (TaskConfig, []string, error) {
	var payload map[string]any
	if err := node.Decode(&payload); err != nil {
		return nil, nil, fmt.Errorf("jobs.%s.%s: %w", jobID, path, err)
	}
	id, _ := payload["id"].(string)
	if id == "" {
		return nil, nil, fmt.Errorf("jobs.%s.%s: id required", jobID, path)
	}

	m := mappingContent(node)
	if child(m, "substeps") != nil || child(m, "tasks") != nil {
		return nil, nil, fmt.Errorf("jobs.%s.%s: nested tasks / kind group are not supported", jobID, path)
	}

	stampFieldOrder(node, payload)
	return TaskConfig(payload), rolesFromTask(payload), nil
}

func parseStartsWhen(jobID string, node *yaml.Node) (*StartsWhen, error) {
	m := mappingContent(node)
	if m == nil {
		return nil, fmt.Errorf("jobs.%s.startsWhen must be a mapping", jobID)
	}
	path, err := requiredString(m, "substep")
	if err != nil {
		return nil, fmt.Errorf("jobs.%s.startsWhen.task (from substep): %w", jobID, err)
	}
	ref, err := ParseTaskPath(path)
	if err != nil {
		return nil, fmt.Errorf("jobs.%s.startsWhen.task must be \"<jobId>/<taskId>\"", jobID)
	}
	quantifier := "some"
	if q, ok := optionalString(m, "quantifier"); ok {
		if q != "some" && q != "all" {
			return nil, fmt.Errorf("jobs.%s.startsWhen.quantifier must be \"some\" or \"all\"", jobID)
		}
		quantifier = q
	}
	return &StartsWhen{Task: StartsWhenRef{JobID: ref.JobID, TaskID: ref.TaskID}, Quantifier: quantifier}, nil
}

// Role-blind so tests and seed tooling can project the full board without a plant role pick.
func FixtureAllRolesOp() OperatorIdentity {
	return OperatorIdentity{
		UserID:      "ada",
		DisplayName: "ada",
		Org:         "feragame",
		Roles:       []string{"administration", "logistic", "line"},
	}
}

func parseAuthoredRoles(node *yaml.Node) ([]RoleDef, error) {
	if node == nil || node.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("roles must be a list")
	}
	out := make([]RoleDef, 0, len(node.Content))
	seen := map[string]struct{}{}
	for i, item := range node.Content {
		m := mappingContent(item)
		if m == nil {
			return nil, fmt.Errorf("roles[%d] must be a mapping", i)
		}
		slug, err := requiredString(m, "slug")
		if err != nil {
			return nil, fmt.Errorf("roles[%d]: %w", i, err)
		}
		if _, dup := seen[slug]; dup {
			return nil, fmt.Errorf("roles[%d]: duplicate slug %q", i, slug)
		}
		seen[slug] = struct{}{}
		name, _ := optionalString(m, "name")
		if name == "" {
			name = slug
		}
		palette, _ := optionalString(m, "palette")
		out = append(out, RoleDef{Slug: slug, Name: name, Palette: palette})
	}
	return out, nil
}

func rolesFromTask(payload any) []string {
	m := taskPayload(payload)
	if m == nil {
		return nil
	}
	raw, ok := m["roles"]
	if !ok {
		return nil
	}
	list, ok := raw.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		s, ok := item.(string)
		if !ok || s == "" {
			continue
		}
		out = append(out, s)
	}
	return out
}

func rolesAllowedForTask(cfg OrgConfig, jobID, taskID string) []string {
	return rolesAllowedForPath(cfg, TaskPathRef{JobID: jobID, TaskID: taskID})
}

func rolesAllowedForPath(cfg OrgConfig, ref TaskPathRef) []string {
	jobVal, ok := cfg.Jobs.Get(ref.JobID)
	if !ok {
		return nil
	}
	job, ok := AsJob(jobVal)
	if !ok {
		return nil
	}
	task, ok := TaskByID(job.Tasks, ref.TaskID)
	if !ok {
		return nil
	}
	return rolesFromTask(task)
}

func mappingContent(n *yaml.Node) *yaml.Node {
	if n == nil {
		return nil
	}
	if n.Kind == yaml.DocumentNode && len(n.Content) > 0 {
		return mappingContent(n.Content[0])
	}
	if n.Kind == yaml.MappingNode {
		return n
	}
	return nil
}

func child(mapping *yaml.Node, key string) *yaml.Node {
	if mapping == nil {
		return nil
	}
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1]
		}
	}
	return nil
}

func requiredString(mapping *yaml.Node, key string) (string, error) {
	n := child(mapping, key)
	if n == nil || n.Kind != yaml.ScalarNode {
		return "", fmt.Errorf("%s must be a non-empty string", key)
	}
	if n.Value == "" {
		return "", fmt.Errorf("%s must be a non-empty string", key)
	}
	return n.Value, nil
}

func optionalString(mapping *yaml.Node, key string) (string, bool) {
	n := child(mapping, key)
	if n == nil || n.Kind != yaml.ScalarNode || n.Value == "" {
		return "", false
	}
	return n.Value, true
}

func requiredBool(mapping *yaml.Node, key string) (bool, error) {
	n := child(mapping, key)
	if n == nil || n.Kind != yaml.ScalarNode {
		return false, fmt.Errorf("%s must be a boolean", key)
	}
	switch n.Value {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("%s must be a boolean", key)
	}
}
