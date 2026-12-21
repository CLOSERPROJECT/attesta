# pv-out-of-use: conversion notes

## Source

Legacy Stream `6a422714887c4ed15fd6f630` ("PV stream (Out Of Use) v4", org out-of-use, 2 instances). The identical export `6a6cbba63c9e9e30c4bcc190` is ignored. (see `research/legacy-digest.md`). Chain 013, single Org stream, no upstream inputs and no downstream consumers in this set.

## Orgs

slug | display name
--- | ---
out-of-use | Out of Use

## Segments

| org | stream key | legacy steps | anchor kind | inputs from | Passport |
| --- | --- | --- | --- | --- | --- |
| out-of-use | `pv-out-of-use` | 1 Registration, 2 Assessment, 3 Dismantling (split into `decide` + `fractions`) | `batch` | none | `batch`, GTIN `09506000013015` |

Roles: operator (amber), processengineer (indigo), mechanic (blue).

## Hard calls

1. **One stream, no split.** The unit is the PV module batch from registration to dismantling; panels and fractions are rows inside the batch, so §7.4 step 2 gives no split point.
2. **Batch id stays operator-entered** (`batchId`, string) instead of a `number:` counter: the legacy id is a physical label on the pallet. The legacy `Batch ID` number type is dropped (ids are strings in the Domain).
3. **Categories** `recycling-and-recovery` / `photovoltaic-panels` set on every PV stream (they exist in `categories.yaml`) so the streams show up in `/my`, even where the legacy export had none.
4. **Passport added** (the legacy stream had none): `lock` Task, `gtin` `09506000013015`, lot = batch id, snapshot with the key facts. Lock role: operator.
5. **Sequencing by `readyWhen`**: Org has no implicit Task order, so each Task is gated on a fact the previous Task wrote.
6. **Best-enriched of the PV family.** Panels become child entities (`panel`, `refs: {batchId: batch}`), minted from the repeating list with `mintMany` (id `<batch>.<panelId>`), so the Passport and measures can aggregate them. `classification` is a closed enum (`reuse`, `repair`, `recycle`; the legacy was free text) and `safetyResult` PASS/FAIL.
7. **Dismantling decision made explicit.** The legacy boolean "Mechanical dismantling needed" starts Task `decide`; Task `fractions` is `readyWhen` it is true. The Passport lock accepts either `dismantlingNeeded = false` or recorded fractions, so skipped batches can still be locked. `fractionsKg` (sum of the five fractions) is derived at commit.
8. **Stream measures and card**: modules, intake kg, recovered fractions kg, panels tested, re-usable panels, fractions share of intake (ratio); History shows them per batch and per period.
9. **Passport snapshot** summarizes panels (counts by classification, safety failures, mean degradation) and the fraction weights when dismantled.
10. **Date defaults** `$today` on intake and test dates.

## Reuse

Written in full: it is the reference PV Config. v3 and v3-test are mechanical earlier variants (see their folders); none of them could be referenced instead because the content differs (v4 changes the Task list).

## Dropped or stubbed fields

- File and photo fields (transport documentation, visual condition photos, test reports, thermography, dismantling photos) became optional URL fields (`type: string, format: uri`, arrays for multi-file); there is no upload seam. Legacy `required` on files is not carried over for this reason.
- Legacy free-text field names (`Batch ID`, `Date of intake`, ...) became camelCase ids; titles keep the legacy wording.
- `serialNumbers` stays free text (one per line) rather than an array: batches can have many modules.

## Demo

`demo.yaml` registers batch `OOU-V4-001` (18 modules), mints two `panel` entities (reuse, repair), decides dismantling is needed, records the fractions and issues one `batch` Passport. No upstream:

    out-of-use/pv-out-of-use  OOU-V4-001

## UI evaluation

Pass 2 on a local seed (Italian chrome, demo admin of each org). Seed replay creates the demo instance (stream page, Past instances tab), the first Task form loads for the demo user, and the last Passport page renders (identity, snapshot, Inputs tree, "Used in" only when signed in as the issuing org; signed out it is absent). Every Task schema was linted statically for missing titles and unlabeled enums.

**Works.** Single stream: demo instance closed with Passport; test panels array (with nested report URLs) renders as repeatable rows.

**Issues.**
- rough: field order alphabetical (fixed, 3 Tasks); URL array items untitled (fixed).
- rough: nested `panels[]` rows still list fields alphabetically (no `order` on `items`).

**Platform bugs (not fixed here).**
- Platform: property order is not preserved from the Config; every Task needs an explicit `ui:options.order` (this family now has it). A default of authored order would remove the footgun.
- Platform: scalar array rows are labeled `<title>-<n>` (e.g. "URL-1"), and nested object rows in arrays still render in alphabetical order (no `order` on `items`).
- Platform: the `/my` card for an Org stream shows "nessuna esecuzione" and "0 ruoli" even with closed demo instances and roles in the Config.

**Fixed.** Config-level items marked (fixed) above, as fixups of this family's convert commit.

