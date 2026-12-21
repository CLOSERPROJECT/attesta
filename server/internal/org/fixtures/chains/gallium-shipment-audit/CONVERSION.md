# Chain 001: gallium-shipment-audit

## Source

Legacy Stream `69b299c8077d885f85644b55` ("Gallium shipment audit"), single placeholder org `org1`, 3 steps, 1 active instance. Single-org, no upstream: this chain has no Passport inputs.

## Orgs

| slug | display name |
| --- | --- |
| org1 | Org1 |

`org1` is a placeholder in the legacy deployment but a real org slug there; kept as-is.

## Segments

| Org | Stream key | Legacy steps | Anchor kind | Inputs from | Passport |
| --- | --- | --- | --- | --- | --- |
| org1 | `gallium-shipment-audit` | 1 Shipment intake, 2 Inspection, 3 Approval | `shipment` | none | `shipment`, GTIN `09506000001012` |

File: `org1--gallium-shipment-audit.yaml`. One Job `shipment` (anchor) with Tasks `register`, `report`, `outcome`, `approve`, `lock`.

## Hard calls

1. **One Job, legacy steps become Task title prefixes.** Options: three Jobs (intake, inspection, approval). A non-anchor Job in `stream.steps` needs `each` and a `seedField`, i.e. a child entity per row, which this single-unit flow does not have. A single Job keeps the timeline linear, and titles ("Intake - ...", "Inspection - ...", "Approval - ...") preserve the legacy grouping.
2. **Merged 1.1 (weight) and 1.2 (reference) into `register`, reference first.** The anchor Job needs an entity id at the first Task; the free-text `shipmentRef` is the natural id (it was also the legacy `lotInputKey`). Weight moves to the same Task. Reordering is lossless: both were required by `dep1`.
3. **Enrichments.** `shipmentKg` is `number > 0`; the inspection outcome uses a catalog (`accepted`, `needsReview`, `rejected`; legacy `needs_review` is camelCased, no `_` in keys); the legacy free-text `Approval` string became a catalog enum (`approved` / `rejected`) because the Task is an approval decision and a free string cannot be gated on; the Passport is issued by `dep3` (approver) in a separate `lock` Task.
4. **Broken legacy DPP discarded.** `lotInputKey: shipmentRef` is kept in spirit (lot = shipment ref = subject id); `serialStrategy: process_id_hex` has no Org equivalent, serial = subject id. GTIN replaced by the chain-001 placeholder `09506000001012` (legacy `09506000134352` is shared with chain 005).
5. **Approval does not require outcome `accepted`.** The legacy flow let any outcome (including `rejected`) proceed to approval; that is preserved (the approver may record `rejected`). Candidate for a Config rule later.

## Reuse

None. No other converted segment has the same content.

## Dropped or stubbed fields

| Legacy field | Treatment |
| --- | --- |
| `Report` (2.1, file, no type) | `inspectionReportUrl`: `string`, `format: uri` |
| `Approval` (3.1, string) | enum via catalog `approvals` (see hard call 3) |
| `shipmentKg` / `shipmentRef` titles equal to the key ("shipmentKg") | replaced with readable titles |
| Roles `dep1`..`dep3` | kept verbatim (placeholders) |
| `subCategorySlug: e-waste` | dropped, not in `server/config/categories.yaml` |

## Demo

`demo.yaml` registers shipment `SHIP-2026-001` (420.5 kg), attaches the inspection report link, records outcome `accepted`, approves it and issues the `shipment` Passport. One Passport, no upstream:

    org1/gallium-shipment-audit  SHIP-2026-001

## UI evaluation

Pass 2 on a local seed (Italian chrome, demo admin of each org). Seed replay creates the demo instance (stream page, Past instances tab), the first Task form loads for the demo user, and the last Passport page renders (identity, snapshot, Inputs tree, "Used in" only when signed in as the issuing org; signed out it is absent). Every Task schema was linted statically for missing titles and unlabeled enums.

**Works.** Single stream (org1): demo SHIP-2026-001 closed, Passport renders, no upstream.

**Issues.**
- nit: field order was already authored (no change).

**Platform bugs (not fixed here).**
- Platform: the `/my` card for an Org stream shows "nessuna esecuzione" and "0 ruoli" even with closed demo instances and roles in the Config.
- Nit: Config text is English under the Italian app chrome ("Aggiungi elemento", "Da fare"); there is no per-Config locale.

**Fixed.** Config-level items marked (fixed) above, as fixups of this family's convert commit.

