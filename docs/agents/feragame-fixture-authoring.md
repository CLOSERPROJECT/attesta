# Feragame fixture authoring

Change checklist for the Feragame plant fixture [`server/internal/org/fixtures/feragame-config.yaml`](../../server/internal/org/fixtures/feragame-config.yaml) (embedded Active Config + SPA `$org-fixtures`). Not the platform Config authoring reference—that is [`org-config-authoring.md`](org-config-authoring.md).

Plant nouns: [`docs/feragame/GLOSSARY.md`](../feragame/GLOSSARY.md). Org platform nouns: [`docs/org/GLOSSARY.md`](../org/GLOSSARY.md). Map: [`GLOSSARY-MAP.md`](../../GLOSSARY-MAP.md).

## Steps

1. **Author plant law in the fixture** — entities, Jobs/Tasks, transforms, `readyWhen` / `doneWhen`, catalogs, Italian labels. Prefer existing transform ops (`mint` / `mintMany` / `patch` / `bind`); numbered kinds (truck, lot, container) take no `id` in their mints and no `set` of `clientProgressive`. Follow [`org-config-authoring.md`](org-config-authoring.md) for gates (Domain-only readyWhen/doneWhen, both doneWhen shapes, validate on many/once), empty once-only schema, `onCommit`, closing / Open Domain, and `openWhile`. **Entity-mode recap primary column:** first column is always `field: id` with the Italian plant noun (`Lotto` / `Bancale` / `Contenitore` as appropriate)—never a scoping FK, never `labelsFrom` on `id` ([`org-config-authoring.md`](org-config-authoring.md#recap-task-optional); [ADR-0016](../adr/0016-org-task-recap-entities.md)). Top-level `roles:` (`slug` / `name` / `palette`) is the Identity seed catalog and timeline badge meta; task `roles: [slug]` must stay in that set. Lot session: at most one lot `open` **plant-wide** (`$count($domain.lot.*[status = "open"]) = 0` on `startLot` readyWhen; `blockedReason` names the truck holding the open lot; waiting-lot enum stays `truckId = $stream.id`); close sets `fullyProcessed` only when every pallet on that lot has weight and `progress = done`; DPP issue is `lot_processing`’s final once-only `lock` (mirrors intake’s closing `weightCheck`). Intake Job instance id matches truck id; `stream.instance.entity: truck` and `each: lot` make a truck's lots the lots whose `truckId` ref holds the truck id, with no `where`. **Refs, labels, colors:** foreign-key facts (`truckId`, `lotId`, `sourceLotId`, `secondarySourceLotId`) are declared under `refs`, not `fields`; each kind carries a Config `label` (`one` / `other`, Italian); `container.catalogs` binds `material` to `materials`, and each material row carries a palette-named `color` (a name from `server/internal/palette`, never hex). See [`org-config-authoring.md`](org-config-authoring.md#entity-refs-labels-and-catalog-bindings-domainentitieskind). **Entity Domain seals:** `intake.weightCheck` onSubmit patches truck `fullyUnloaded`; that flag is `register`’s boolean `doneWhen` / `readyWhen` seal ("Scarica e registra lotti")—not `$domain.submissions[taskId=…]`. **Set-form doneWhen:** `weigh` / `markProgress` use `entity` / `where` / `each` over pallets on the lot (weight present; `progress = done`). **`containerReg`** boolean `doneWhen` seals when lot `status = "fullyProcessed"` (written by `closeLot`). `startLot`’s lot enum is for unseeded Worklist `startLabel` / Play start; accordion provisional start is seed-bound (`?seed.lotId=`)—see seed-bound provisional start in [`org-config-authoring.md`](org-config-authoring.md). **Closing:** a truck closes in the later of `weightCheck` and the last lot `lock` (register’s `doneWhen` and `fullyUnloaded` keep intake unfinished until both). **`container.openWhile: incomplete = true`** keeps an incomplete container in the Open Domain after its truck closes; another truck’s `containerReg` `patchEach` sets `incomplete: false` and closes it. `$count($domain.lot.*)` (and similar) sees only open trucks’ lots.
2. **Glossary** — if you add or rename a plant Domain concept, update [`docs/feragame/GLOSSARY.md`](../feragame/GLOSSARY.md) in the same change. Platform terms stay in [`docs/org/GLOSSARY.md`](../org/GLOSSARY.md).
3. **Seed** — update [`seed.go`](../../server/internal/org/seed.go) and [`demo_commits.go`](../../server/internal/org/demo_commits.go) for the small matrix Commit sequence and id constants (truck / lot grammars; no day/turno Commits). Feragame plant seed: [`feragame_seed_plan.go`](../../server/internal/org/feragame_seed_plan.go) / [`feragame_seed_plan_profile.go`](../../server/internal/org/feragame_seed_plan_profile.go) / [`feragame_seed_bind.go`](../../server/internal/org/feragame_seed_bind.go) / [`feragame_seed_drive.go`](../../server/internal/org/feragame_seed_drive.go) (`stageFeragamePlannedDomain`). Timed Commit replay (plant-agnostic): [`seed_replay.go`](../../server/internal/org/seed_replay.go). Truck, lot and container ids come from the kinds' `number` declarations, not from transform `id` expressions: trucks restart at `-1` each plant day (`yymmdd-n`), lots count per client and day, containers are one plant-wide counter; seed ids follow from the seed clock. Default empty Domain / prepare stages the month plan; `--days 0` keeps the parallel-truck demo matrix. Seed tasks are scoped to the fixture stream key with `--keep-domain` per stream.
4. **Org package tests** — fix callers of the old sequence; add focused Commit / Worklist cases for new `readyWhen` laws (intake incompleteness and plant-wide one-open-lot exclusivity).
5. **Org HTTP tests** — update [`server/cmd/server/org_test.go`](../../server/cmd/server/org_test.go) (and any other `cmd/server` org API paths) for the new Commit payloads and job counts (`intake` / `lot_processing`).
6. **SPA fixture importers** — update `app/src/lib/org` tests that parse `$org-fixtures` or hardcode plant task ids / schemas.
7. **Verify** — `go test ./internal/org/`, `go test ./cmd/server/ -run Living`, and `bun run test:unit -- --run src/lib/org` from `app/`.
8. **Local stacks** — after fixture YAML shape changes, re-seed Feragame scopes as in [`QUICKSTART.md`](../../QUICKSTART.md) (`mise run seed -- --feragame-config`, `--feragame-domain`, `--feragame-identity`, `--feragame-full`; `--keep-domain` where noted).

Every follower above lands in the same commit/PR as the YAML.

### Feragame `onCommit` examples

HTTP link leave and multi-pass leaves (`register`, `weigh`, `markProgress`, `containerReg`) typically stay:

```yaml
onCommit:
  navigation: stay
```

`closeLot` is once-only (lot status → `fullyProcessed`) with `onCommit.navigation: stay` for once-recap. Omit both keys on Job-start and closing once-only Tasks such as `weightCheck` / `lot_processing/lock` (default `advance`). **Empty once-only schema:** `weightCheck`, `closeLot`, and `lock` use `properties: {}` (chrome / passport / transform only)—authoring convention in [`org-config-authoring.md`](org-config-authoring.md#empty-once-only-schema); confirm beats stay in chrome and Task title/copy, not schema ack properties. Schema and wire semantics: [`org-config-authoring.md`](org-config-authoring.md).

## Done when

- Fixture parses and seed builds a coherent Domain.
- Followers in steps 2–6 are updated or explicitly unchanged with reason.
- Verify commands in step 7 are green.
- No new plant-named branches in Go or SPA.
