# Handoff: Act now measures and History totals (after ADR-0022 Config)

Status: shipped (2026-12-17). The shared measures evaluator, Act now cards and History rows and totals landed together with the stream page tabs; Act now groups and the stream page tabs amend [ADR-0022](../adr/0022-org-entity-refs-and-measures.md) (see its Stream page and Act now sections). The rest of this document is kept as history of the handoff. Scope was: Org stream Act now card paint from `stream.card` / `stream.measures`, and History `views.totals` (Periodo) aggregation + range UX. Law: [ADR-0022](../adr/0022-org-entity-refs-and-measures.md). Prior page plan (shipped foundation): [org-stream-now-and-history.md](org-stream-now-and-history.md).

## 1. Goal

Finish the stream page so Act now and History show the same named measures. After this work, a Feragame truck card reads like ADR’s example (“Camion … · 3 lotti · Netto …”, lot chips with progress, For you titles), History **Lotto** keeps one row per closed lot with measures and material breakdown, and History **Periodo** sums measures over a plant-day range with share slices and a totals-only range picker.

## 2. Already on master once #442 merges

Do not rebuild these seams; extend them.

- **ADR-0022** and glossary/authoring pointers for refs, labels, catalogs, measures, card, and history views.
- **Entity kind Config:** `refs`, `label`, `catalogs` with palette-named colors; Commit stores platform `Meta.Refs`; `JoinVia` / `LoadReferencing` for exact joins.
- **`stream.measures` / `stream.card` / `stream.history.show` + `views`:** parse + validate (dual-path with thin rows); retired History Config (`related`, list `measures`, `ratios`, `zoom`) rejected.
- **History rows (Lotto):** `PresentHistory` / `ProjectHistory` evaluate `show` keys via `evalStreamShowMeasure` (sum/count/ratio/expr); `by` fills ordered `[]HistoryMeasureBy` through `CatalogBreakdown` (label + palette); DPP enrichment stays in the present-board adapter.
- **Act now chrome (partial ADR):** every open stream instance gets a card (empty Items OK); no WaitSince; order is for-you (Actionable) then oldest anchor `EntityMeta.CreatedAt`; title uses `EntityNouns` One + instance id. Items are still per-Task rows with hrefs — not chips / not For-you dedupe.
- **History chrome (partial ADR):** view nav paints Config labels (`Lotto` / `Periodo`); `view=` query; both selections still run today’s **rows** board. Range window still applies to rows; no totals aggregation.
- **Feragame fixture** already declares ADR measures/card/history (`netto`, `bancali`, `recuperato` by material, `resa`; `card.show: [netto]`; `items.progress`; `views.rows` / `views.totals`). Seed is enough to judge History Lotto rows and Act now nouns/always-emit chrome; it is **not** enough alone to UAT a rich Periodo board or a full measure card without the evaluator + UI below.
- **Authoring** (`docs/agents/org-config-authoring.md`) already teaches measures/card/views and notes that totals selection still projects rows until this handoff ships.

## 3. Deferred (this handoff’s work)

### 3.1 Shared measures evaluator

One compile-per-projection over a ref index; Act now roots and History roots share the same figure. ADR: O(n) page, `expr` never binds `$domain`, ratios after sums, `by` catalog order/labels/colors.

`#442` still evaluates History show measures ad hoc in `history.go` (`evalStreamShowMeasure`). A fuller compiler lives on the local stack branch `feat/org-stream-measures` (`measure.go` / `feat(org): compile stream measures over a ref index`, tip also has History totals + Act now lot-card UI commits). Treat that stack as **reference / cherry-pick source**, not a merge base: Config types, thin rows, CatalogBreakdown By, and Act now always-emit on `#442` have moved past it. Prefer lifting the compile+index idea onto master tip over re-landing that branch wholesale.

### 3.2 Act now from measures (`stream.card`)

Deferred explicitly in deepen r3-4:

- Paint `card.show` totals on the card (Feragame: Netto).
- Member chips for `card.items.step` each-kind: status rollup (done / todo / active), member id, progress text from `progress: a / b` per member as root.
- For you: Task titles deduped with ×count; empty for Platform Admin; whole card one link to the timeline (no per-Task hrefs).
- Member count line with each-kind `one`/`other` nouns.

### 3.3 History totals (Periodo)

Deferred explicitly in deepen r3-5:

- When `view=totals`, project measures **summed** over the date range (not one card per lot); ratios from the sums; `by` shares over the range.
- Range picker **only** on totals (plant TZ presets: today, last 7 days, this month, custom). Rows stay newest-first paged entities without owning the picker UX.
- Retire leftover zoom/drill/DayBars present-board helpers once totals/rows chrome no longer needs them.

### 3.4 Seed / UAT data (only if gaps show)

Month seed already stages closed lots and open trucks. Extend only if Periodo or card progress cannot be shown honestly (e.g. missing catalog splits in range, or open instances without each-members for chip progress). Prefer fixture/seed tweaks in the same PR that needs the evidence; do not invent a second seed path.

## 4. Acceptance / UAT

Law and Feragame illustration are in ADR-0022 (Card and History, Act now, Example).

- **Config:** no change required to Feragame YAML keys already on `#442`; validation stays dumb-executor (no Feragame-named branches).
- **Act now (ops role):** open truck cards always present; Netto (or authored `card.show`) visible; lot chips show progress like `3/5 bancali`; For you lists deduped Task titles; card is one timeline link.
- **Act now (Platform Admin):** same cards without For you; no WaitSince.
- **History Lotto:** unchanged product intent from `#442` thin rows — one row per closed lot, measures + Recuperato breakdown in catalog colors, Digital Link when enriched.
- **History Periodo:** selecting Periodo shows range totals (Netto, Recuperato with shares, Resa from sums); changing the range recomputes; rows view does not require the totals picker.
- **Checks:** `cd server && mise exec -- go test ./internal/org/ -count=1`; touched `./cmd/server/` present-board / Act now / History template tests; `mise run templates:check` when templates/CSS change.

## 5. Suggested commit / PR slices

Keep `#442` green and merged first (separate agent owns CI + squash). Then prefer small Conventional Commits; one PR is fine if tightly sequenced, or split evaluator vs UI:

1. `feat(org): compile stream measures over a ref index` — shared evaluator; retarget History row eval to it; keep CatalogBreakdown chrome for `by` (or fold slice chrome into the shared `MeasureValue` without regressing row paint).
2. `feat(stream): show History totals from measures` — Periodo aggregation, range presets on totals only, rows/totals templates; drop dead zoom helpers.
3. `feat(stream): show Act now cards from measures` — `card.show`, chips + progress, For you dedupe, single card link; templates/CSS per [`docs/css.md`](../css.md).

Optional follow-up if seed evidence is thin: `test(org): enrich seed for Periodo and Act now measure UAT` (or fold into slice 2/3).

## 6. Files / seams to touch

| Area | Likely paths |
| --- | --- |
| Evaluator | `server/internal/org/measure.go` (new or lifted), `history.go` (stop duplicating eval), `act_now.go` |
| Config (read-only unless gaps) | `server/internal/org/stream.go` (`StreamMeasure`, `StreamCard`, `HistoryViews`) — already validated on `#442` |
| Joins / nouns / catalog | reuse `JoinVia`, `LoadReferencing`, `EntityNouns`, `CatalogBreakdown` |
| Present board | `server/cmd/server/org_stream_page.go`, `org_stream_act_now_view.go`, `org_stream_history_view.go`, `components.go`, measure view helpers |
| Templates / CSS | `stream_act_now_card.html`, History rows/totals (or replace card), `stream.html`, `web/src/styles/components/stream-*.css` |
| Fixture / authoring | `feragame-config.yaml` only if keys missing; authoring already documents deferred totals — flip the “still rows” note when Periodo ships |
| Reference (do not merge blind) | local `feat/org-stream-measures` commits `6c715ebc`, `cad865c6`, `547bc093` |

## 7. What not to redo

- Re-declare refs/labels/catalogs or re-litigate ADR-0022 Locked decisions.
- Re-parse `stream.measures` / reject-dead History keys / dual-path Config.
- Reintroduce WaitSince, empty-todo card skip, zoom i18n (`stream_history_zoom_*`), or zoom trees.
- Rebuild `CatalogBreakdown` or EntityNouns; wire consumers instead.
- Rewrite membership onto Meta.Refs for expressions (facts membership stays; measures use `$refs` / ref index).
- Touch Formata stream pages; Org-only present board.
- Squash-merge or “fix CI on #442” in this follow-up — that is owned elsewhere.

## 8. Edge / stop conditions

If work spreads into Open Domain storage, numbering, or a second plant Config, stop and split. If the shared evaluator cannot land without rewriting thin History rows and Act now always-emit in one diff, keep evaluator+History totals as one PR and Act now card chrome as the next.
