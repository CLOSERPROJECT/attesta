# Spec: `doneWhen` for `submit: many` + Domain-only gates

**Status:** implemented on `feat/org-done-when` (2026-12-03).  
**Amends:** [ADR-0008](../adr/0008-org-task-submit-cardinality.md), [docs/org/GLOSSARY.md](GLOSSARY.md) (`idle`, **finished**, **doneWhen**), [org-config-authoring.md](../agents/org-config-authoring.md), Feragame fixture.  
**Status words:** [ADR-0018](../adr/0018-org-task-status-vocabulary.md) (`todo` | `active` | `upcoming` | `idle` | `done`).  
**Prior scratch (non-authoritative):** `.scratch/board-chrome-followups/sealed-many-done-when/DESIGN.md`, `submit-many-inactive-status/RESEARCH.md`.

This document is the product/platform contract. §3 Feragame mapping matches the landed fixture on this branch; plant field names elsewhere remain authored Config choices where noted.

---

## 1. Problem

`submit: many` never became Worklist/stream **done**. After `readyWhen` went false with history, the leaf showed stream **idle** (“Inattivo”).

That is wrong when the plant chapter is **finished** (e.g. Scarica e registra lotti after the truck is fully unloaded). It is also weak UX when a **known set** is complete (all pallets weighed / marked) even though Domain might later grow.

Operators need many Tasks to become **done** under authored Domain law, without renaming all idle to done and without Go heuristics that infer “sealed” from expression shape.

---

## 2. Locked decisions

### 2.1 Authored `doneWhen` (mandatory on many)

- Every Task with `submit: many` **must** author **`doneWhen`**. Config validate **rejects** many without it.
- `doneWhen` on `submit: once` is **forbidden** (validate reject). Once stays Submission-done only.
- When `doneWhen` evaluates **true** → Worklist **`done`** → stream **`done`** (reuse existing chrome; **no** new `sealed` status).
- When `doneWhen` is **false** and the leaf is not ready with history → **`idle`** remains (incomplete by the author’s rule, or waiting).
- Commit on a many Task that is `doneWhen`-true **fails** (same class of error as once-done).
- Evaluate Done (**once** has Submission **or** **many** `doneWhen` true) **before** `readyWhen`. Terminal wins if both would be true (bad Config).

### 2.2 Job `finished`

**Finished** = every `submit: once` Task on the Job instance is **done**, **and** every `submit: many` Task’s **`doneWhen`** is **true**.

Many are no longer ignored for finished. An instance closes when it is finished by that rule, or when a Task ends it early ([ADR-0020](../adr/0020-org-open-domain.md)). Past instances on the stage page lists both.

### 2.3 One logic for plant gates: entity Domain

- Plant **`readyWhen`** and **`doneWhen`** should key off **entity Domain** (and catalogs / `$instance` / `$stream` as today), **never** `$domain.submissions[taskId=…]` sibling checks (rejected at validation, [ADR-0020](../adr/0020-org-open-domain.md)).
- Platform may still use Submissions for: once → done, submission counts, idle vs upcoming (N=0), Done-band / recap chrome. That is **not** plant gate authoring.
- Feragame intake today gates on truckArrive / weightCheck **Submission** counts; implement must move those to **truck (or equivalent) entity fields** written by Task transforms.
- Authoring docs do not mention `$domain.submissions` as an option: it is not bound and Config validation rejects it.

### 2.4 Chrome mapping (unchanged nouns)

| Situation | Stream chrome |
| --- | --- |
| many, `doneWhen` true | **done** |
| many, not ready, N≥1 Submissions, `doneWhen` false | **idle** |
| many, not ready, N=0 | **upcoming** |
| once, has Submission | **done** |

### 2.5 Two authoring shapes for `doneWhen`

**A. Boolean Domain expression** (seal / flag)

For facts like “truck fully unloaded”:

```yaml
doneWhen: $lookup($domain.truck, $instance.id).fullyUnloaded = true
```

(Exact field name is plant choice — see Open.)

**B. Set completion** (platform-enforced non-empty)

Authors must not hand-write vacuous `$count = 0` traps. Platform owns **non-empty + all match**:

```yaml
doneWhen:
  entity: pallet
  where: lotId = $instance.id
  each: $exists(weight)   # or progress = "done"
```

**Means:** there is **at least one** entity matching `where`, **and** every such entity satisfies `each`. Empty match set → **not** done.

Validate: every many `doneWhen` is either shape A or shape B (exact schema TBD at implement; both required capabilities).

---

## 3. Feragame mapping (intent)

As in `server/internal/org/fixtures/feragame-config.yaml` (this branch).

| Task | Cardinality | `readyWhen` intent | `doneWhen` intent |
| --- | --- | --- | --- |
| `intake.register` (Scarica e registra lotti) | many | Truck ready for FIR **and not** fully unloaded (entity Domain; replace Submission checks) | Truck **fully unloaded** (or agreed synonym) — flag set by weightCheck `onSubmit` |
| `intake.weightCheck` (Quadra pesi e chiudi scarico) | once | Unchanged eligibility, but prefer Domain over Submission for “truck arrived” | n/a (once) — **must write** the unloaded / closed flag on Commit |
| `lot_processing.weigh` (Pesa bancali) | many | Lot open ∧ ≥1 unweighted pallet (as today) | Set completion: all pallets on lot have `weight` (shape B) |
| `lot_processing.markProgress` | many | Lot open ∧ ≥1 weighted pallet not `progress=done` (as today) | Set completion: all pallets on lot have `progress = "done"` (shape B) |
| `lot_processing.containerReg` | many | Lot open (as today) | Boolean Domain: lot `status = "fullyProcessed"` (shape A; not pallet-set completion) |

Set completion **may flip false** if Domain later gains an incomplete entity while the chapter is still open (e.g. new unweighted pallet) → leaf leaves **done** and can become `todo` again. That is intended.

---

## 4. Non-goals

- Renaming all **idle** chips to **done** without Config law.
- Go heuristics that infer terminality from `readyWhen` AST or “likely never reopens.”
- New stream status `sealed`.
- Reviving Spawn/Close / Task groups.
- Softening idle copy (“Inattivo”) — optional later; not this spec.
- Implementing on the board-timeline chrome branch as part of that polish stack.

---

## 5. Platform work (when implementing)

Order is suggestive; split into small PRs.

1. **ADR-0008 amend** — many may become done via `doneWhen`; idle = not ready + history + not doneWhen; finished includes many doneWhen.
2. **Glossary** — add **doneWhen**; amend **idle** and **finished**; Avoid calling idle done; Avoid Submission checks as normal readyWhen style.
3. **Config schema + validate** — parse `doneWhen` (bool expr and/or set form); mandatory on many; forbidden on once.
4. **Eval** — same bindings as `readyWhen` for boolean form; set form implements non-empty ∧ ∀ each.
5. **Path Done / Worklist** — `done := (!many && hasSubmission) || (many && doneWhenOk)`.
6. **Job finished** — once all done **and** all many doneWhen true.
7. **Commit** — reject Commit when many doneWhen true.
8. **Tests** — register sealed vs weigh set-complete vs reopen when set grows; finished waits on many; validate rejects missing doneWhen.
9. **Feragame** — truck unloaded field + weightCheck transform; register gates; weigh/markProgress set doneWhen; **containerReg doneWhen** once Open item resolved.
10. **Authoring docs** — Domain-only readyWhen/doneWhen; set form; Feragame procedure.

Dumb executor: no Feragame-named branches; plant names stay in Config.

---

## 6. Open (block Feragame completeness, not the platform seam)

1. **Exact Domain field** for “truck fully unloaded” (name, type, who writes it — weightCheck only?).
2. **`containerReg` `doneWhen`** — required expression/rule (lot fullyProcessed? no incomplete containers? other?).
3. **Wire schema** for set-shaped `doneWhen` (YAML keys: `entity` / `where` / `each` vs alternate spelling) — pick at implement; behavior in §2.5 is locked.
4. Whether boolean `doneWhen` true with **zero Submissions** on that many Task still shows **done** (empty history) — default **yes** unless product overrides at implement.

---

## 7. Acceptance (UAT after implement)

1. After weightCheck sets truck fully unloaded, Scarica e registra lotti is stream **done** (not Inattivo); no further FIR Commit.
2. After all pallets on an open lot are weighed, Pesa bancali is **done**; adding a new unweighted pallet makes it not done / `todo` again if `readyWhen` allows.
3. After all pallets have `progress = done`, Segna avanzamento is **done** (same reopen rule if Domain grows).
4. Job instance is not **finished** until every many on that Job has `doneWhen` true (and all once done).
5. Config with `submit: many` and no `doneWhen` fails validate; `doneWhen` on once fails validate.
6. Empty pallet set does **not** make weigh/markProgress done (platform non-empty rule).
7. Plant `readyWhen` / `doneWhen` in Feragame no longer depend on `$domain.submissions[…taskId…]` for intake seals (entity Domain only; the binding is removed).
