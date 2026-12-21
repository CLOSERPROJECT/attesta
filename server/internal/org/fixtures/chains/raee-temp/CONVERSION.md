# Conversion: raee-temp (legacy 7c8f)

## Source

Legacy Stream `6aad13650e66a0e43cf27c8f`, "RAAE temp" (Italian and English mix). One org (`organization-1`), three steps (Raccolta / Collection of PV modules; Re-use and safety testing; Dismantling of PV modules). Roles `supervisor` and `mechanic`. Zero instances in the production export. The digest suggests not converting it or folding it into Ecosistem; it is converted here per the coordinator's assignment, so the coordinator may drop it.

## Segments

| Org | Stream key | Legacy steps | Anchor kind | Inputs from | Passport |
| --- | --- | --- | --- | --- | --- |
| organization-1 | raee-temp | 1, 2, 3 | batch | none (single stream) | lock Task `lock` on `batch` |

The three steps share one anchor (the batch of modules), so they are three Tasks of one Job (`batch`).

GTIN: `09506000018010` (chain 018, stream 01).

## Orgs

organization-1 | Organization 1

## Hard calls

1. **Batch id added.** The legacy description says step 1 creates the batch record, but no id field exists. Added `batchId` as the mint id.
2. **EER code free text dropped.** `Codice rifiuto (EER)` duplicated the closed-list choice. Kept only the enum `eerGroup`, values as legacy. `20.01.36` appears under two labels (R2 and R4), so both are kept verbatim.
3. **Closed lists as enums.** `safetyResult` is `PASS` or `FAIL`.
4. **Typed numbers.** Degradation %, measured Wp and the five dismantling weights are `type: number`, replacing legacy strings. `testDate` is `format: date`.
5. **Final classification kept as text.** The legacy values are unknown, so no enum is invented.
6. **Files stubbed.** Test report becomes `testReportUrl` (uri). Thermography and before/after photos become uri arrays (Q3).
7. **Lock Task.** Issues the Passport on `batch`, with readyWhen on the dismantling weight.
8. **Legacy `inputKey` strings dropped.** Including "descriviamo la Raccolta".

## Reuse

None.

## Dropped or stubbed fields

- `placeholder` (legacy): dropped.
- `Codice rifiuto (EER)`: dropped (covered by `eerGroup`).
- `inputKey` on all three substeps: dropped.
- `Test report`, `Thermography images / photos`, `Photos before/after dismantling`: stubbed as URL fields.
- Legacy DPP block (disabled, empty): replaced by a Passport on the batch.

## Demo

`demo.yaml` collects batch `RAEE-2026-003`, records the test and dismantling weights and issues one `batch` Passport. No upstream:

    organization-1/raee-temp  RAEE-2026-003

## UI evaluation

Pass 2 on a local seed (Italian chrome, demo admin of each org). Seed replay creates the demo instance (stream page, Past instances tab), the first Task form loads for the demo user, and the last Passport page renders (identity, snapshot, Inputs tree, "Used in" only when signed in as the issuing org; signed out it is absent). Every Task schema was linted statically for missing titles and unlabeled enums.

**Works.** Single stream (organization-1): demo RAEE-2026-003 closed with Passport; PASS/FAIL results render as radio tiles.

**Issues.**
- rough: field order alphabetical (fixed, 3 Tasks); URL array items untitled (fixed).
- nit: `PASS`/`FAIL` and EER group labels are raw English keys/codes.

**Platform bugs (not fixed here).**
- Platform: property order is not preserved from the Config; every Task needs an explicit `ui:options.order` (this family now has it). A default of authored order would remove the footgun.
- Platform: scalar array rows are labeled `<title>-<n>` (e.g. "URL-1"), and nested object rows in arrays still render in alphabetical order (no `order` on `items`).
- Platform: the `/my` card for an Org stream shows "nessuna esecuzione" and "0 ruoli" even with closed demo instances and roles in the Config.

**Fixed.** Config-level items marked (fixed) above, as fixups of this family's convert commit.

