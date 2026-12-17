package org

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// readSort is the Domain-read ordering mode authored as reads.*.sort.
type readSort string

const (
	readSortLex     readSort = "lex"
	readSortNatural readSort = "natural"
)

type ReadDef struct {
	Entity EntityType
	Where  string
	Key    string
	// Sort is lex | natural; zero value means lex (omitted Config default).
	Sort readSort
}

func parseReadDef(raw any) (ReadDef, error) {
	m, ok := raw.(map[string]any)
	if !ok {
		return ReadDef{}, fmt.Errorf("read must be a mapping")
	}
	entity, _ := m["entity"].(string)
	if entity == "" {
		return ReadDef{}, fmt.Errorf("read.entity must be a non-empty string")
	}
	key, _ := m["key"].(string)
	if key == "" {
		return ReadDef{}, fmt.Errorf("read.key must be a non-empty string")
	}
	where, _ := m["where"].(string)
	sortMode := readSortLex
	if rawSort, has := m["sort"]; has {
		s, ok := rawSort.(string)
		if !ok {
			return ReadDef{}, fmt.Errorf("read.sort must be a string")
		}
		switch readSort(s) {
		case "", readSortLex:
			sortMode = readSortLex
		case readSortNatural:
			sortMode = readSortNatural
		default:
			return ReadDef{}, fmt.Errorf("read.sort must be lex or natural")
		}
	}
	return ReadDef{Entity: EntityType(entity), Where: where, Key: key, Sort: sortMode}, nil
}

// sortReadIDs orders Domain-read result ids. Register or swap the natural
// comparator in lessForReadSort only — call sites stay algorithm-agnostic.
func sortReadIDs(ids []string, mode readSort) {
	less := lessForReadSort(mode)
	sort.SliceStable(ids, func(i, j int) bool {
		return less(ids[i], ids[j])
	})
}

func lessForReadSort(mode readSort) func(a, b string) bool {
	if mode == readSortNatural {
		return naturalSuffixLess
	}
	return func(a, b string) bool { return a < b }
}

func naturalSuffixLess(a, b string) bool {
	an, aok := suffixIntAfterLastDot(a)
	bn, bok := suffixIntAfterLastDot(b)
	if aok && bok && an != bn {
		return an < bn
	}
	return a < b
}

func suffixIntAfterLastDot(s string) (int, bool) {
	i := strings.LastIndexByte(s, '.')
	if i < 0 || i+1 >= len(s) {
		return 0, false
	}
	n, err := strconv.Atoi(s[i+1:])
	if err != nil {
		return 0, false
	}
	return n, true
}

// resolveRead returns entity ids matching an authored read (where + key).
func (e *exprDomain) resolveRead(read ReadDef, jobInstanceID, jobInstanceLabel string, stream *streamBinding) ([]string, error) {
	entities, err := listEntities(e.Domain, read.Entity)
	if err != nil {
		return nil, err
	}
	// Hot path: field = $instance.id with key id — inverted index, no per-entity JSONata.
	if read.Key == "id" && jobInstanceID != "" {
		if m := whereFieldEqInstanceRE.FindStringSubmatch(read.Where); len(m) == 2 {
			ids := e.idsByEntityFieldValue(string(read.Entity), m[1], jobInstanceID)
			sortReadIDs(ids, read.Sort)
			return ids, nil
		}
	}
	bindings := e.bindings("", stream)
	if jobInstanceID != "" {
		inst := map[string]any{"id": jobInstanceID}
		if jobInstanceLabel != "" {
			inst["label"] = jobInstanceLabel
		}
		bindings["instance"] = inst
	}

	// Compiled on the first entity, so an empty Domain never reports a bad where.
	var where *compiledExpr
	ids := make([]string, 0)
	for id, facts := range entities {
		if read.Where != "" {
			if where == nil {
				if where, err = compileExpr(read.Where, bindings); err != nil {
					return nil, err
				}
			}
			ok, err := where.eval(facts)
			if err != nil {
				return nil, err
			}
			if !truthy(ok) {
				continue
			}
		}
		if read.Key == "id" {
			ids = append(ids, id)
			continue
		}
		keyed, _ := facts[read.Key].(string)
		if keyed != "" {
			ids = append(ids, keyed)
		}
	}
	sortReadIDs(ids, read.Sort)
	return ids, nil
}

func listEntities(domain Domain, entity EntityType) (EntityMap, error) {
	maps := domain.EntityMaps()
	m, ok := maps[string(entity)]
	if !ok || m == nil {
		return EntityMap{}, nil
	}
	return m, nil
}

func truthy(v any) bool {
	if v == nil {
		return false
	}
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return t != ""
	case int:
		return t != 0
	case int64:
		return t != 0
	case float64:
		return t != 0
	default:
		return true
	}
}

func jobInstanceLabel(domain Domain, jobID, id string) string {
	for _, inst := range domain.JobInstances {
		if inst.JobID == jobID && inst.ID == id {
			return inst.Label
		}
	}
	return ""
}

// rowReadFromTask extracts the Domain-read ReadDef from Task reads + dynamicProperties.
func rowReadFromTask(task map[string]any) (ReadDef, bool, error) {
	primary, ok := primaryDynamicProperty(task)
	if !ok {
		return ReadDef{}, false, nil
	}
	reads, _ := task["reads"].(map[string]any)
	if reads == nil {
		return ReadDef{}, false, fmt.Errorf("dynamic-map Task missing reads")
	}
	def, ok := dynamicPropertyDef(task, primary)
	if !ok || def.Read == "" {
		return ReadDef{}, false, fmt.Errorf("dynamic-map Task missing read key")
	}
	raw, ok := reads[def.Read]
	if !ok {
		return ReadDef{}, false, fmt.Errorf("reads.%s missing", def.Read)
	}
	read, err := parseReadDef(raw)
	if err != nil {
		return ReadDef{}, false, err
	}
	return read, true, nil
}

type dynamicPropDef struct {
	Read string
}

func dynamicPropertyDef(task map[string]any, key string) (dynamicPropDef, bool) {
	dyn, _ := task["dynamicProperties"].(map[string]any)
	if dyn == nil {
		return dynamicPropDef{}, false
	}
	raw, ok := dyn[key]
	if !ok {
		return dynamicPropDef{}, false
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return dynamicPropDef{}, false
	}
	read, _ := m["read"].(string)
	if read == "" {
		return dynamicPropDef{}, false
	}
	return dynamicPropDef{Read: read}, true
}

func primaryDynamicProperty(task map[string]any) (key string, ok bool) {
	dyn, _ := task["dynamicProperties"].(map[string]any)
	if len(dyn) == 0 {
		return "", false
	}
	for _, k := range sortedStringKeys(dyn) {
		if _, ok := dynamicPropertyDef(task, k); ok {
			return k, true
		}
	}
	return "", false
}

func needsRowProjection(task map[string]any) bool {
	_, ok := primaryDynamicProperty(task)
	return ok
}

// Full-map gate shared with prep: property in schema.required means every
// Domain-read id must be required so projected Ajv matches Commit.
func schemaRequiresProperty(task map[string]any, property string) bool {
	schema, _ := task["schema"].(map[string]any)
	if schema == nil {
		return false
	}
	for _, s := range schemaStringList(schema["required"]) {
		if s == property {
			return true
		}
	}
	// YAML/JSON may keep a typed string slice.
	if strs, ok := schema["required"].([]string); ok {
		for _, s := range strs {
			if s == property {
				return true
			}
		}
	}
	return false
}
