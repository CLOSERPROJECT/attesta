# pv-v1: conversion notes

## Source

Legacy Stream `69ee439a0b481595a079d022` ("PV stream", organization-1, 2 instances) (see `research/legacy-digest.md`). Chain 007, single Org stream, no upstream inputs and no downstream consumers in this set.

## Orgs

slug | display name
--- | ---
organization-1 | Organization 1

## Segments

| org | stream key | legacy steps | anchor kind | inputs from | Passport |
| --- | --- | --- | --- | --- | --- |
| organization-1 | `pv-v1` | 1 Collection, 2 Re-use and safety testing, 3 Dismantling (all three, one substep each) | `batch` | none | `batch`, GTIN `09506000007014` |

Roles: mechanic (blue), supervisor (cyan).

## Hard calls

1. **One stream, no split.** The unit is the PV module batch from registration to dismantling; panels and fractions are rows inside the batch, so §7.4 step 2 gives no split point.
2. **Batch id stays operator-entered** (`batchId`, string) instead of a `number:` counter: the legacy id is a physical label on the pallet. The legacy `Batch ID` number type is dropped (ids are strings in the Domain).
3. **Categories** `recycling-and-recovery` / `photovoltaic-panels` set on every PV stream (they exist in `categories.yaml`) so the streams show up in `/my`, even where the legacy export had none.
4. **Passport added** (the legacy stream had none): `lock` Task, `gtin` `09506000007014`, lot = batch id, snapshot with the key facts. Lock role: supervisor.
5. **Sequencing by `readyWhen`**: Org has no implicit Task order, so each Task is gated on a fact the previous Task wrote.
6. **Flat test record.** The original has one test per batch (no panel list), so test results stay as batch facts (`measuredWp`, `degradationPct`, `safetyResult`, `classification`). Numbers are typed (`number`, 0 to 100 for degradation, `PASS`/`FAIL` enum for safety); weights are numbers in kg; dates are `format: date`.
7. **Oldest version of the PV family.** Kept as a faithful draft, lightly typed; panels as child entities and the dismantling skip live only in `pv-out-of-use` (v4).

## Reuse

Not reused: org `organization-1` with roles mechanic/supervisor and a flat test form is a different Config from every other PV segment.

## Dropped or stubbed fields

- File and photo fields (transport documentation, visual condition photos, test reports, thermography, dismantling photos) became optional URL fields (`type: string, format: uri`, arrays for multi-file); there is no upload seam. Legacy `required` on files is not carried over for this reason.
- Legacy free-text field names (`Batch ID`, `Date of intake`, ...) became camelCase ids; titles keep the legacy wording.

## Demo

`demo.yaml` registers batch `PV-2026-001` (24 modules, 480 kg), records the batch test and dismantling fractions and issues one `batch` Passport. No upstream:

    organization-1/pv-v1  PV-2026-001

## UI evaluation

Pass 2 on a local seed (Italian chrome, demo admin of each org). Seed replay creates the demo instance (stream page, Past instances tab), the first Task form loads for the demo user, and the last Passport page renders (identity, snapshot, Inputs tree, "Used in" only when signed in as the issuing org; signed out it is absent). Every Task schema was linted statically for missing titles and unlabeled enums.

**Works.** Single stream: demo instance closed with Passport; test panels array (with nested report URLs) renders as repeatable rows.

**Issues.**
- rough: field order alphabetical (fixed, 3 Tasks); URL array items untitled (fixed).
- rough: nested `panels[]` rows still list fields alphabetically (no `order` on `items`).
- nit: `safetyResult` `PASS`/`FAIL` shown as raw keys.

**Platform bugs (not fixed here).**
- Platform: property order is not preserved from the Config; every Task needs an explicit `ui:options.order` (this family now has it). A default of authored order would remove the footgun.
- Platform: scalar array rows are labeled `<title>-<n>` (e.g. "URL-1"), and nested object rows in arrays still render in alphabetical order (no `order` on `items`).
- Platform: the `/my` card for an Org stream shows "nessuna esecuzione" and "0 ruoli" even with closed demo instances and roles in the Config.

**Fixed.** Config-level items marked (fixed) above, as fixups of this family's convert commit.

