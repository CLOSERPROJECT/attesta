# r3-3-breakdown-by-seam

## 1. self-grill
- **Landed (self-grill):** Agent-decided design tree recorded below; no blockers. Ready for implement. Self-grill accepted every ➡️ (no human); frontier empty.
- **Do:** Grill open decisions on wiring `CatalogBreakdown` into measure `by` validation and/or History measure `By` maps on ProjectHistory thin rows (tip `0efe9f1d`). CatalogBreakdown exists with zero prod callers; measure `by` should use it for order/label/palette. Accept every ➡️; record **agent-decided**. Never ask the human. Tip includes `0efe9f1d` — do not undo r3-1/r3-2.
- **Why:** Deep reader is ready; History leaves `By` nil; validation may only check binding presence without consuming CatalogBreakdown chrome.
- **UAT:** none: internal — decisions written into this PLAN under Landed / agent-decided.

## 2. implement
- **Do:** Wire CatalogBreakdown per step-1 decisions; add/adjust tests; do not undo r3-1/r3-2. Run `cd server && go test ./internal/org/ -count=1`.
- **Why:** Measure `by` and/or History By maps should paint catalog order, labels, and palette from the existing seam.
- **UAT:** `cd server && go test ./internal/org/ -count=1` passes; tests cover CatalogBreakdown use for by order/label/palette (and any validation changes).
- **Landed (implement):** Ready for commit.
  - **Files:** `server/internal/org/history.go` (DTO `[]HistoryMeasureBy` + fill in `evalStreamShowMeasure` via `CatalogBreakdown`); `server/internal/org/stream_test.go` (`validHistoryCfg` materials glass→alu with cyan/teal); `server/internal/org/history_test.go` (L1 Recuperato By assert); `server/cmd/server/components.go`, `org_stream_home.go`, `server/templates/components/stream_history_card.html` (ordered slice + label + `data-role-palette` when set).
  - **Behavior:** sum/count with non-empty `m.By` accumulate by fact field; catalog-ordered non-zeros with chrome; unknown keys alpha-sorted last (`Label=key`, `Palette=""`); empty → nil. Validate unchanged (binding-only). Value totals unchanged.
  - **Extras (agent-decided during implement):** helpers `historyFactKey` / `historyAccumulateBy` / `historyMeasureBreakdown` (no CatalogBreakdown at validate; no Act now / totals / forms / ADR).
  - **Check:** `cd server && mise exec -- go test ./internal/org/ -count=1` → ok; `mise exec -- go build ./cmd/server/` → ok. Tip ancestors `43951985` / `0efe9f1d` intact.

## 3. commit
- **Do:** One commit `refactor(org): …` on branch `docs/adr-0022-refs-measures` in this worktree. Body lists agent-decided. No push.
- **Why:** One reviewable deepen slice per item.
- **UAT:** `git log -1 --oneline` shows the new SHA; working tree clean for this change; no push.
- **Landed (commit):** `0ee40dd7415ac5bdabf679f95574b2bfcbbe16e6` — `refactor(org): wire CatalogBreakdown into History measure By`

## agent-decided

### Facts gathered

- Tip HEAD `0efe9f1d` (`feat(org)!: reject retired History related measures ratios zoom`); r3-1 `43951985` is ancestor. Do not undo either.
- ADR-0022: `by: field` splits a sum/count figure by a catalog-bound field; **order, labels and colors come from the catalog**; values not in the catalog **sort last**. Page paints the breakdown with that chrome. `by` forbidden with `expr`/`ratio` (already validated).
- `CatalogBreakdown(cfg, kind, field) []CatalogBreakdownRow` (r2-3 `4210179b`) returns ordered `{Key, Label, Palette}` from kind binding → Org catalog list; YAML `color` → `Palette` when `palette.Valid`; soft `nil` when unbound/missing. **Zero production callers** (tests only).
- Validate (`validateStreamMeasures`, r3-1): non-empty `by` must be a key of `Entities[measureKind].Catalogs`. Binding presence only — **does not** call `CatalogBreakdown` (r3-1 decision 8).
- History thin rows (r3-2): `evalStreamShowMeasure` fills Label/Unit/Value for sum/count/ratio/expr; **`HistoryMeasureValue.By` stays nil** (`// By empty until r3-3`). Comment on `ProjectHistory`: “By breakdown maps are nil (r3-3).”
- Current DTO: `By map[string]float64`. `cmd/server` `StreamHistoryMeasureView.By` mirrors the map; template `stream_history_card.html` ranges `{{ range $k, $v := .By }}` (map iteration order undefined; keys not labels; no palette).
- Feragame / `validHistoryCfg`: `recuperato` has `by: material` on container; test catalog is a single `glass` row **without** `color`; domain fixtures use `glass` + `alu` (alu = unknown catalog key). `TestProjectHistoryEntityRowsAndMeasures` asserts `measureBy(L1, "Recuperato") == nil` until this item.
- Totals view aggregation and Act now card measure eval are **not** built; this slice owns History **row** By only.
- Package UAT remains `cd server && go test ./internal/org/ -count=1` (prefer `mise exec --`). Changing `By`’s Go type forces a compile fix in `cmd/server` mapper + template.

### Self-grill rounds (➡️ accepted)

**Round 1**

❓ **Q1** - **Primary seam:** Fill History `By` in thin-row eval (consuming `CatalogBreakdown` for order/label/palette), or only tighten validate to call `CatalogBreakdown`?

➡️ History eval is the primary seam. Validate keeps the r3-1 binding check (no `CatalogBreakdown` at validate). Catalog chrome is consumed when building `By`.

❓ **Q2** - **By DTO:** Keep `map[string]float64`, or replace with an ordered slice that carries key/label/palette/value?

➡️ Replace with an ordered slice. A map cannot express catalog order or chrome; ADR requires order + labels + colors with the split.

❓ **Q3** - **Zero buckets on row cards:** Emit every catalog key (Value 0) or only non-zero contributions?

➡️ Omit zero-value catalog keys on row cards. Preserve CatalogBreakdown order among keys that contribute; append unknown observed keys (sort last).

**Round 2** (after Q1–Q3)

❓ **Q4** - **Slice element type:** Reuse `CatalogBreakdownRow` + parallel values, or a History-local struct with Value?

➡️ History-local exported struct, e.g. `HistoryMeasureBy{Key, Label, Palette string; Value float64}` (json tags optional/`key`/`label`/`palette`/`value` if useful). Built by walking `CatalogBreakdown` then unknowns — do not overload `CatalogBreakdownRow` with Value.

❓ **Q5** - **Modes:** Fill `By` for both `sum` and `count` when `m.By` non-empty?

➡️ Yes. Same joined (or root) entity set as the total; group by fact `m.By`. Ratio/expr already forbid `by`.

❓ **Q6** - **Unknown keys:** Label and palette when the observed fact value is not in the catalog?

➡️ `Label = key` (stringified fact value), `Palette = ""`. Append after catalog-ordered non-zeros, sorted ascending by key.

❓ **Q7** - **Empty CatalogBreakdown at eval:** If binding validates but catalog rows are empty/missing at runtime?

➡️ Still build `By` from observed non-zero keys only (all on the “unknown” path, alpha-sorted). Do not leave `By` nil when there are contributions — numbers must not vanish. `By` stays nil/`nil` slice when `m.By` is empty or there are no contributing buckets.

❓ **Q8** - **cmd/server + template:** Scope of chrome wiring outside `internal/org`?

➡️ Minimal compile + paint path only: retarget `StreamHistoryMeasureView.By` to the ordered slice; template ranges the slice and shows Label (and optional `data-role-palette` / palette attr when Palette non-empty). No SPA History rebuild; no Act now UI.

❓ **Q9** - **Tests / fixtures:** How to prove order/label/palette?

➡️ Extend `validHistoryCfg` materials (at least `glass` then `alu` with valid palette colors) so L1 Recuperato asserts ordered By (glass 30, alu 10) with labels/palettes from CatalogBreakdown. Flip the “nil until r3-3” assertion. Keep package check green; Feragame materials already have colors — no fixture law change required beyond what tests need.

❓ **Q10** - **Out of scope / locked?**

➡️ No validate→CatalogBreakdown call; no Act now card By; no totals-view aggregator; no forms path change; no ADR markdown rewrite; do not undo `43951985` / `0efe9f1d`; no push. Commit when step 3 runs: `refactor(org): …` (e.g. wire CatalogBreakdown into History measure By).

### Settled decisions

1. **Primary deliverable: fill History row `By` in `evalStreamShowMeasure` (sum/count + non-empty `m.By`), using `CatalogBreakdown` for catalog order, labels, and palette.** Validate stays binding-only. **agent-decided**

2. **Replace `HistoryMeasureValue.By map[string]float64` with ordered `[]HistoryMeasureBy` (name may be `HistoryMeasureBy` / `HistoryMeasureBreakdown` — pick one and use consistently).** Fields: `Key`, `Label`, `Palette string`, `Value float64`. Empty → nil. **agent-decided**

3. **Build algorithm:** After computing the total over the same joined/root facts: accumulate `map[string]float64` by fact `m.By` (string keys; skip blank). Walk `CatalogBreakdown(cfg, measureKind, m.By)` in order; for each row with non-zero sum, append `{Key, Label, Palette from breakdown, Value}`. Then append remaining observed keys (not in catalog), sorted ascending, with `Label=key`, `Palette=""`. Omit zero catalog keys. **agent-decided**

4. **Root-kind sum/count with `by`:** Group the single root entity’s facts the same way (0 or 1 contributing key). **agent-decided**

5. **Empty breakdown vocabulary:** Observed-only buckets still emit (unknown path). No error. **agent-decided**

6. **cmd/server + template:** Update view struct + `mapOrgHistoryMeasures` + `stream_history_card.html` to the ordered slice (label text; palette attr when set). Do not redesign History chrome. **agent-decided**

7. **Tests:** Retarget `history_test.go` (L1 Recuperato By); enrich `validHistoryCfg` materials for two colored keys matching domain `glass`/`alu`; assert order + labels + palettes. Package check: `cd server && mise exec -- go test ./internal/org/ -count=1`. **agent-decided**

8. **Out of scope / locked:** no CatalogBreakdown at validate; no Act now / totals By; no forms; no ADR rewrite; tip SHAs `43951985` and `0efe9f1d` stay; no commit/push in grill; no push in implement. **agent-decided**

### Implementer constraints

- Wake History By fill + DTO change + tests; touch `cmd/server` / template only as needed for the new slice shape.
- Reuse `CatalogBreakdown` — do not re-walk catalogs ad hoc and do not change the forms enum path.
- Measure kind for breakdown = sum/count kind (same as validate’s `measureKind`).
- Keep thin-row totals (`Value`) as today; By is additive chrome + split, not a second evaluator.
- Checks: `cd server && mise exec -- go test ./internal/org/ -count=1` (and ensure `cmd/server` still builds if the type change crosses the package boundary).
- No commit/push in grill; product code waits for implement step.
- Commit recommendation when step 3 runs: `refactor(org): wire CatalogBreakdown into History measure By`.
