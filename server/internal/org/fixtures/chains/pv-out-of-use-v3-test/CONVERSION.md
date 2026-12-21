# pv-out-of-use-v3-test: conversion notes

## Source

Legacy Stream `6a329c87fe7f8941cf040ae5` ("PV stream (Out Of Use) v3 test", org organization-1, 3 instances) (see `research/legacy-digest.md`). Chain 014, single Org stream, no upstream inputs and no downstream consumers in this set.

## Orgs

slug | display name
--- | ---
organization-1 | Organization 1

## Segments

| org | stream key | legacy steps | anchor kind | inputs from | Passport |
| --- | --- | --- | --- | --- | --- |
| organization-1 | `pv-out-of-use-v3-test` | 1 Registration, 2 Assessment (repeating panel list), 3 Dismantling | `batch` | none | `batch`, GTIN `09506000014012` |

Roles: chemicalanalyst (violet), chemist (blue), mechanic (blue).

## Hard calls

1. **One stream, no split.** The unit is the PV module batch from registration to dismantling; panels and fractions are rows inside the batch, so §7.4 step 2 gives no split point.
2. **Batch id stays operator-entered** (`batchId`, string) instead of a `number:` counter: the legacy id is a physical label on the pallet. The legacy `Batch ID` number type is dropped (ids are strings in the Domain).
3. **Categories** `recycling-and-recovery` / `photovoltaic-panels` set on every PV stream (they exist in `categories.yaml`) so the streams show up in `/my`, even where the legacy export had none.
4. **Passport added** (the legacy stream had none): `lock` Task, `gtin` `09506000014012`, lot = batch id, snapshot with the key facts. Lock role: chemicalanalyst.
5. **Sequencing by `readyWhen`**: Org has no implicit Task order, so each Task is gated on a fact the previous Task wrote.
6. **Test copy of v3 under the placeholder org.** Structure, fields and Passport equal `out-of-use--pv-out-of-use-v3`; changes are the org (`organization-1`), the roles (legacy `chemicalanalyst`, `chemist`, `mechanic`) and the removal of required flags in steps 1 and 3 (batch id stays required because it is the entity id).
7. With no required fields in dismantling, ordering uses a `dismantled` flag set by the dismantling Task (the lock waits for it).

## Reuse

Reuse considered deliberately and rejected for a shared file: §7.4 step 3 needs the same org, roles and content. Org and roles differ, so the Config is a separate file generated from the v3 Config with those substitutions. A later shared fragment mechanism could remove the duplication.

## Dropped or stubbed fields

- File and photo fields (transport documentation, visual condition photos, test reports, thermography, dismantling photos) became optional URL fields (`type: string, format: uri`, arrays for multi-file); there is no upload seam. Legacy `required` on files is not carried over for this reason.
- Legacy free-text field names (`Batch ID`, `Date of intake`, ...) became camelCase ids; titles keep the legacy wording.

## Demo

`demo.yaml` registers batch `TEST-V3-001` (6 modules), assesses one panel, dismantles and issues one `batch` Passport. No upstream:

    organization-1/pv-out-of-use-v3-test  TEST-V3-001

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

