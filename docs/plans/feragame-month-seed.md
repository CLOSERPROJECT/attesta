# Master plan: Feragame month seed calibrated on plant production data

Status: implemented on `feat/seed-work` (2026-12-15); UAT passed (slice 5). Scope: the Feragame fixture, the Org demo seed (`server/internal/org/seed*.go`), the `attesta seed` CLI and QUICKSTART. No platform (executor) change.

## 1. Why

The staged Feragame Domain is a hand-written matrix of two trucks and three lots on one day. Act now, History zooms (lot → truck → day → range), Passports and the stream page cannot be judged on it: History has nothing to group, and nothing exercises plant-scale volume, carried containers or the Open Domain over weeks.

Goal: a seed that stages at least a month of plausible plant activity, matching the plant's real cadence and weights, ending in a believable "paused floor" state. The range is a parameter.

## 2. Calibration

Two sources, used for different grains. Neither file is committed (customer data); this section records what was derived.

- **One real shift** (given in chat): 3 lots, pallet weights per lot (13, 5 and 10 pallets; 462–855 kg), and 30 booked containers by material.
- **Year production sheet** (`Dati Produzione 26`, one row per shift, 2026-01-07 → 2026-09-22, 398 shifts on 164 days): pallets, input weight and output per material per shift. No truck, lot, pallet or container grain (`Codice Lotto` is a constant).

| Fact | Value | Source |
| --- | --- | --- |
| Work days | Mon–Fri; no weekend processing | sheet |
| Weekdays without extraction | ~11%, mostly single days; one 5-day and one 8-day stop in 9 months | sheet |
| Shifts per processing day | 1: 11%, 2: 35%, 3: 54% (never more than 3) | sheet |
| Pallets per shift | p5 7, p25 13, median 18, p75 21, p95 26 | sheet |
| Pallet weight | mean ~690 kg; range ~460–860 kg | sheet + shift |
| Pallets per lot | 5–13 | shift |
| Lots per truck | 3–4, occasionally 2 or 5 | plant (verbal) |
| Output / input | ~1.00 by mass | sheet |
| Output share | Granella 2 31.4%, Plastica 17.5%, Granella 1 16.2%, Alluminio 14.6%, Polvere vetro 11.0%, Polvere silicio 4.7%, Vetro grosso 2.6%, Aspirazione 1.7%, Cavi 0.5% | sheet totals |
| Material presence per shift | Al/Plastica/Granella 2 ~95%, Granella 1 80%, Polvere vetro 71%, Si 50%, Aspirazione 21%, Cavi 9%, Vetro grosso 8% | sheet |
| Full bin weight | Plastica ~400, Alluminio ~750, glass ~1100–1300, Si ~1200, Aspirazione ~1150, Cavi ~650 kg | shift (Cavi: sheet median) |
| Backlog | 1–2 days of arrivals waiting; arrivals early in a week are processed within the week | plant (verbal) |
| Line | one lot processed at a time, plant-wide | plant (verbal) |

Derived: capacity ~40 pallets per processing day ≈ 4–5 lots ≈ 1.2 trucks. A 30-day range yields about 22–28 trucks, 80–110 lots, 800–1000 pallets and 600–900 containers. The given shift is a heavy one (~97th percentile of the sheet on pallets and on every material), so it calibrates grain, not volume.

Material keys: Granella 1 → `granellaDiVetro`, Polvere vetro → `polvereDiVetro`, Granella 2 → `granellaDiVetro2`, plus new `vetroGrosso` and `cavi` (slice 1). `sopravaglio` stays in the catalog, unused by the seed.

## 3. Simulation model

A day-by-day discrete simulation in plant time (`Europe/Rome`), deterministic for a given RNG seed.

### 3.1 Day types

Weekends: nothing. Each weekday draws one type, with a small chance of a multi-day stop:

- **Normal (~80%):** trucks arrive and the line processes.
- **Intake only (~10%):** trucks arrive, no extraction (machine stop).
- **Processing only (~10%):** no trucks; the line works down the queue.

### 3.2 Intake

Trucks arrive in office hours (administration). Per truck, in one block: `intake/truckArrive` (gross = tare 14–15 t + sum of its lots), one `intake/register` per lot (client, FIR, pallet count, falling `truckWeightAfter` so each lot's net equals its pallets' gross ± ~1% scale noise), then `intake/weightCheck`. Clients are drawn from the catalog with a few dominant ones.

Arrivals follow a **queue controller**, not free randomness: on each intake day, the number of trucks (0–3) is chosen so the waiting queue lands in 1–2 days of mean capacity, with jitter. Intake-only days may push the queue up to ~3 days. This makes the weekly-clear rule hold by construction.

### 3.3 Processing

Shifts at 06–14, 14–22, 22–06 (assumed; adjustable). Each shift draws a pallet budget from the sheet's distribution and spends it on the queue, oldest lot first, **one open lot plant-wide** (planner model; the fixture gates per truck, #365):

- `lot_processing/startLot` (logistic) when the line is free.
- `weigh` per pallet (logistic): weight ~N(690, ~110) clamped to 460–860; tare mostly industrial, some euro, rarely custom; ~90% `NIR`, ~10% `IR` (assumed); average panel weight 18–22 kg, `panelCount` derived as the form does.
- `markProgress` once per shift (line): pallets finished that shift → `done`, a pallet cut by the shift end → `partial`.
- `containerReg` (logistic) from the bin model (§3.4).
- `closeLot` when every pallet is `done`; `lock` (administration) at the next office hours, issuing the Passport.

A lot may span shifts and days.

### 3.4 Bin model

Each material has one physical bin on the floor. A lot's output per material is its net weight × share; materials with intermittent presence (§2) appear only on some lots, with share scaled up so totals hold. While a lot runs, every bin that fills is booked as a container for that lot. At `closeLot`, each part-filled bin is booked `incomplete` with its current reading; the next lot producing that material continues it (`continuesContainerId`, entered weight = new bin reading). Slice 0 makes long chains book exactly.

### 3.5 End state at `To`

- Every truck has finished intake (no truck mid-registration).
- **Exactly one lot `open`**, partway: some pallets weighed, some `done`/`partial`, a container or two booked.
- 1–2 days of registered lots waiting, not started.
- Every older lot `fullyProcessed` and locked with a Passport; their trucks closed and in History.
- At most one `incomplete` container per material carried in the Open Domain.
- Trucks holding waiting lots are open on `/my` (accepted: a truck closes only when all its lots are locked, ADR-0020). Only one has the open lot.

## 4. Seams

- **Feragame plant seed** (`feragame_seed_*.go`): profile, `planFeragame`, bind/learn (`FeragameSeedBind`), `driveFeragameSeed`, entry `stageFeragamePlannedDomain`.
- **Timed Commit replay** (`seed_replay.go`): plant-agnostic `commitAt` for already-bound `CommitRequest`s. Feragame drive calls `commitAt` between binds (ADR-0021 ids).
- **Selection:** `SeedOptions.Staging` (`SeedStaging`, `org/seed_staging.go`) chooses the default window, a planned window or the two-truck matrix (`SeedTruckID` & co.); the zero value is the 3-day default.
- Plant law stays in the fixture + plant seed files; nothing plant-named enters the executor.

## 5. Slices

Each slice is one PR, buildable and green on `go test ./internal/org/`, `go test ./cmd/server/ -run Living` and `bun run test:unit -- --run src/lib/org` (from `app/`).

### Slice 0 — Bin reading for continued containers (done)

`containerReg` booked `entered reading − prior.weight`, but a continued container's `weight` is its booked share, so the third lot on a bin booked wrong (common: an aspiration bin spans ~10 lots). Containers now carry `binWeight` (the bin reading at booking); a continuation books `reading − prior.binWeight` (falls back to `prior.weight` for containers without it), and "Peso precedente" shows the prior reading. Test: `TestContainerRegChainBooksDeltaOfBinReading` (readings 50/120/200 book three containers summing to 200). Glossary: **bin reading**. Title: `fix(feragame): book continued bins from the bin reading`.

### Slice 1 — Fixture: materials and plant-wide line

**Superseded (#365): one open lot per stream instance (truck).** The plant-wide revert did not ship; the fixture keeps per-truck exclusivity. Slice 1's other fixture changes (materials, vetro grosso, cavi) stand.

- Catalog `materials`: add `vetroGrosso` (Vetro grosso) and `cavi` (Cavi).
- `startLot` `readyWhen` / `blockedReason` / `reads`: back to one open lot plant-wide (drop `truckId = $stream.id` from the open-lot count; the waiting-lot enum stays per truck). `blockedReason` names the truck holding the open lot.
- Followers: per-truck exclusivity tests become plant-wide; fixture authoring doc (#365 paragraph); Feragame glossary (lot session `_Avoid_`, relationships, intake Job note). The existing two-truck matrix stays valid (one open lot).
- Title: `feat(feragame): enforce one open lot plant-wide and add vetro grosso and cavi`.

### Slice 2 — Planner

Calibration profile, day types, queue controller, shift processing, bin model, end-state cut. Tests with a fixed RNG over 30 days:

- end state per §3.5 (one open lot; queue 1–2 days; no open lot older than the queue; carried containers ≤ 1 per material);
- weekly clear: no lot waits more than 5 working days;
- volume bands (§2 derived) and per-material share within a few points of the sheet;
- determinism (same seed → same events) and range scaling (7 and 60 days).

Title: `feat(org): plan a calibrated multi-week Feragame seed`.

### Slice 3 — Driver

Replay through `TaskCommitter` on memory stores; integration test over ~7 days: Open Domain holds one open lot and only open trucks' records; History lists closed lots by day; Passport count equals locked lots; every bin chain sums to its last reading. Title: `feat(org): stage the planned seed through Task commits`.

### Slice 4 — CLI and docs

- `attesta seed` flags, valid with `--feragame-domain`, `--feragame-full` and `--replace`: `--days N` (default 3 for a fast demo; use 30 for a full month, ending now in plant time), `--to YYYY-MM-DD`, `--rng N` (default fixed). `--days 0` keeps the small matrix.
- Prepare / `services:up` empty-only staging: same 3-day default as `seed` (decision in §7).
- QUICKSTART seed bullets; `seed --help`.
- Title: `feat(seed): stage Feragame activity from the planned seed`. The shipped default is 3 plant days (`DefaultSeedDays`); a month is opt-in.

### Slice 5 — Run and UAT

`mise run seed -- --feragame-full` on the replica-set Mongo; record wall time and commit count for 30 and 60 days. UAT on `/my` (Act now: one line task, waiting trucks), admin Org stream, History at lot/truck/day/range, a Passport page, a carried container continued from the UI. No code unless UAT finds defects.

## 6. Risks

- **Seed time.** ~2,500 commits and ~100 Passports for 30 days, each commit reading the Open Domain. Target under 2 minutes on local Mongo. Fallback: replay on memory stores, then bulk-copy records with their closing stamps, if the store contract can write closed records (to verify before relying on it).
- **Truck tare and scale noise** produce `weightCheck` deltas; keep them inside the green band (≥98%) except rare warnings.
- **Assumed numbers** (shift hours, IR share, day-type split, Cavi bin) are profile fields, easy to retune.

## 7. Open decisions

- ~~Should prepare / `services:up` stage the month plan on an empty Domain (slower first boot), or only explicit `seed` flags?~~ ~~Locked 2026-12-15: month plan by default on empty Domain / prepare / `services:up`.~~ **Superseded:** the default is 3 plant days (`DefaultSeedDays` in `server/internal/org/seed_staging.go`) for `seed`, prepare and `services:up`, a fast first boot. A month is opt-in with `--days 30`; `--days 0` keeps the small two-truck matrix.

## 8. Out of scope

- Formata seeds, taxonomy and catalog seeds.
- Committing the production sheet or deriving the profile from it at runtime.
- Platform changes (closing, numbering, History); any finding there becomes its own issue.
