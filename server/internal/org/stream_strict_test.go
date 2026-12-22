package org

import (
	"strings"
	"testing"
)

const strictStreamYAML = `id: a
steps:
  intake:
    repeatable: true
    instanceId: $.id
    label: Intake
    substeps:
      - {id: intake/a, title: A, roles: [op], schema: {type: object}}
stream:
`

func TestParseOrgConfigYAMLRejectsUnknownStreamKeys(t *testing.T) {
	const base = "  key: k\n  title: T\n  instance: {job: intake}\n  steps: [{job: intake}]\n"
	for name, tc := range map[string]struct{ stream, want string }{
		"stream":   {base + "  material: [pet]\n", "stream.material"},
		"instance": {"  instance: {job: intake, kind: x}\n", "stream.instance.kind"},
		"step":     {"  steps: [{job: intake}, {job: intake, eech: lot}]\n", "stream.steps[1].eech"},
		"each":     {"  steps: [{job: intake, each: {kind: lot, where: x}}]\n", "stream.steps[0].each.where"},
		"measure":  {"  measures: {netto: {label: N, sume: a.b}}\n", "stream.measures.netto.sume"},
		"rest":     {"  measures: {netto: {label: N, rest: {label: R, color: red}}}\n", "stream.measures.netto.rest.color"},
		"card":     {"  card: {shows: [netto]}\n", "stream.card.shows"},
		"items":    {"  card: {items: {step: intake, progres: a}}\n", "stream.card.items.progres"},
		"history":  {"  history: {entity: lot, closedWen: x}\n", "stream.history.closedWen"},
		"views":    {"  history: {views: {row: {label: L}}}\n", "stream.history.views.row"},
		"view":     {"  history: {views: {rows: {label: L, sort: x}}}\n", "stream.history.views.rows.sort"},
		"merged":   {"  <<: {typo: 1}\n", "stream.typo"},
		"retired":  {base + "  history: {entity: lot, closedWhen: 'true', zoom: [{key: day, old: x}]}\n", "stream.history"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := ParseOrgConfigYAML([]byte(strictStreamYAML + tc.stream))
			if name == "retired" {
				// Retired keys reach validation, which explains them.
				if err == nil || strings.Contains(err.Error(), "unknown key") {
					t.Fatalf("err=%v, want the validation error", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), "unknown key") || !strings.Contains(err.Error(), tc.want+" ") {
				t.Fatalf("err=%v, want unknown key at %s", err, tc.want)
			}
		})
	}
}
