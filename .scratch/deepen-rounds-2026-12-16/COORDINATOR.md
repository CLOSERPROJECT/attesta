# Deepen rounds — architecture × 1

- **Goal:** deepen-rounds; Round 1 projection/seed/History; Round 2 ADR-0022 Config systems (refs/labels/catalogs/each). Round 1: (`focus=architecture`, `rounds=1`): scan hot spots, HTML report, land top 5 Strong/Worth-exploring deepenings (self-grill → implement → one commit each).
- **Ledger path:** `.scratch/deepen-rounds-2026-12-16/` (**relative to this worktree only**). NEVER use `attesta/.scratch/...` on the main checkout — that path needs cross-root auth and is a stub.
- **Working branch:** `docs/adr-0022-refs-measures` (PR #442; deepen branch deleted after merge)
- **Tracker:** this ledger
- **Checks:** `cd server && go test ./internal/org/ -count=1` (broaden if item touches templates/SPA)
- **Models:** inherit
- **Report:** `/var/folders/5l/34rm8c_s3j9fn3kfhf8bjb140000gn/T//architecture-review-20261216150433.html`
- **Props:** deepen-rounds defaults; `$each` = self-grill (agent-decided) if open decisions → implement Solution → one commit

## Items

| item | status | commits | plan | notes |
|------|--------|---------|------|-------|
| 1-catalog-status-seam | done | ed9f753d | `.scratch/deepen-rounds-2026-12-16/1-catalog-status-seam/PLAN.md` | Strong — ListStreamInstances = membership+finished; Steps removed |
| 2-load-instance-domain | done | f02b23c7 | `.scratch/deepen-rounds-2026-12-16/2-load-instance-domain/PLAN.md` | Strong — Load via ReadStreamInstanceDomain |
| 3-instance-summary | done | ebb5a716 | `.scratch/deepen-rounds-2026-12-16/3-instance-summary/PLAN.md` | Strong — ProjectStreamInstanceSummary(id) |
| 4-retire-hand-seed | done | 85109723 | `4-retire-hand-seed/PLAN.md` | Strong — plan→drive only; nil Plan→1-day; matrix test-only |
| 5-purify-history-dpp | done | de113c47 | `5-purify-history-dpp/PLAN.md` | Worth exploring — Present*/ProjectHistory sans DPP; Enrich adapter |

## Landed

- 1-catalog-status-seam → `ed9f753d` `refactor(org): deepen ListStreamInstances as status/count seam`
- 2-load-instance-domain → `f02b23c7` `refactor(org): deepen LoadForStreamInstance via open-or-owned Domain seam`
- 3-instance-summary → `ebb5a716` `refactor(org): deepen single-instance summary via ProjectStreamInstanceSummary`
- 4-retire-hand-seed → `85109723` `refactor(org): retire hand-scripted SeedDemo path for plan→drive only`
- 5-purify-history-dpp → `de113c47` `refactor(org): purify History of DPPStore via adapter Enrich`



## Round 2 — ADR-0022 Config systems (2026-12-16)

- **Focus:** architecture, scoped to PR #442 Config (refs, labels, catalogs, each, seed field). Skip Landed 1–5.
- **Report:** see REPORT_PATH_R2.txt

| item | status | commits | plan | notes |
|------|--------|---------|------|-------|
| r2-1-ref-join-load | done | e11451a7 | `r2-1-ref-join-load/PLAN.md` | Strong — JoinVia + LoadReferencing; History retarget; membership join-only / facts → r2-4 |
| r2-2-entity-nouns | done | 509b6fa5 | `r2-2-entity-nouns/PLAN.md` | Strong — EntityNouns; Act now Label/Member*; summary + each-row |
| r2-3-catalog-breakdown | done | 4210179b | `r2-3-catalog-breakdown/PLAN.md` | Strong — CatalogBreakdown; forms enum path untouched |
| r2-4-membership-refs | done | 1d298f9c | `r2-4-membership-refs/PLAN.md` | Worth — facts membership; Meta dual-path documented |
| r2-5-each-row-seed | done | ebf8dfd | `r2-5-each-row-seed/PLAN.md` | Worth — EachRowSeed; each-aware strip; no ref-on-kind; retire JobSeedField; href-only |


## Round 3 — measures Config prep (2026-12-16)

- **Focus:** architecture; ADR-0022 `stream.measures` / card / views parse+validate; reject dead History Config; CatalogBreakdown wiring; Act now ADR alignment; authoring/i18n. Skip Landed R1+R2.
- **Ledger:** `.scratch/deepen-rounds-2026-12-16/` in this worktree only.

| item | status | commits | plan | notes |
|------|--------|---------|------|-------|
| r3-1-stream-measures-config | done | 43951985 | `r3-1-stream-measures-config/PLAN.md` | Strong — parse/validate measures+card+views (dual-path; reject-dead → r3-2) |
| r3-2-reject-dead-history | done | 0efe9f1d | `r3-2-reject-dead-history/PLAN.md` | Strong — reject related/list measures/ratios/zoom; thin rows |
| r3-3-breakdown-by-seam | done | 0ee40dd7 | `r3-3-breakdown-by-seam/PLAN.md` | Strong — CatalogBreakdown → History measure By ordered slice |
| r3-4-act-now-adr | open | — | — | Worth — cards always; drop WaitSince |
| r3-5-authoring-i18n | open | — | — | Worth — authoring + zoom i18n |

## Queue

| when | what |
|------|------|
| after Round 2 (r2-1…r2-5 all done) | **Round 3** — **in progress** — another `/deepen-rounds` (`focus=architecture`, `rounds=1`) on `docs/adr-0022-refs-measures`; explore+HTML; skip all Landed (R1+R2); top 5; self-grill→implement→commit; push. Prefer staying on ADR-0022 Config / measures-prep seams unless the scan finds stronger friction. **queued 2026-12-16 (user-requested)** |

## Decisions

- 2026-12-16: round started on master; later merged into #442 and deepen branch deleted (user-requested). **agent-decided** then user-directed
- 2026-12-16: hot-spot focus from recent commits: Org Open Domain / Act now / History / stream projection / Domain records / Feragame fixture. **agent-decided**
- 2026-12-16: top 5 from explore report; sequential dispatch (overlapping files). **agent-decided**
- 2026-12-16: item 3 pushed to origin/docs/adr-0022-refs-measures @ ebb5a716

## Open questions

(none)

- 2026-12-16 Round 2: scoped to ADR-0022 Config systems on #442 tip. **agent-decided** (user-requested)
