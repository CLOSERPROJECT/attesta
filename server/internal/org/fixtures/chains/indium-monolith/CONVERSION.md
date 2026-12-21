# Chain 008 `indium-monolith`

## Source

Legacy Stream `69f85193ad5a32b1a615e6fd` ("Indium stream", 6 steps, single placeholder org `organization-1`, 7 instances, DPP disabled). It is the one-organisation precursor of the multi-org Indium chain.

## Segments

| Org | Stream key | Legacy steps | Anchor kind | Inputs from | Passport (GTIN) |
| --- | --- | --- | --- | --- | --- |
| organization-1 | `indium-monolith` | 1-6 (all) | `batch` | none (standalone) | indium batch (09506000008011) |

## Orgs

| slug | display name |
| --- | --- |
| organization-1 | Organization 1 |

`organization-1` is a placeholder org shared by other legacy demo families; the coordinator should merge duplicates in `chains/orgs.yaml`.

## Hard calls

- **One stream, not six.** One org and one unit (the indium batch) run through all six steps, so there is no Passport hand-off to model and nothing splits (checklist step 2). It is also not folded into chain 003: the content differs (all-in-one forms with groups of files, different role set) and it is a different org.
- **Kept deliberately plain.** Only the typing enrichments that make the data usable (`quantity` integer, `weightKg` number, `collectedOn` date, `wasteCode` pattern) are applied, mirroring chain 003's collection record. No child entities and no invented fields: it stays the faithful draft that chain 003 enriches.
- **Dates and unit assumptions** as in chain 003 (weight in kg, quantity as device count).
- **Passport added.** Legacy had `dpp.enabled: false`; per the locked decision every stream issues a Passport via a final `lock` Task (supervisor only).
- **Roles.** The legacy swaps role order between steps; all six Tasks allow `mechanic` and `supervisor`.
- **Category.** `e-waste-indium` is not in `categories.yaml`; `subCategorySlug` dropped, `categorySlug` kept.

## Reuse

None. Considered chain 003's streams: not reusable (different org, different fields).

## Dropped or stubbed fields

All file fields are uri links: `Dismantling log` -> `dismantlingLogUrl`, `Waste shipment documents` -> `wasteShipmentDocumentsUrl`, `Indium waste analysis results` -> `analysisResultsUrl`, `Indium recovery results report` -> `recoveryReportUrl`, recovery `File field` ("Process information and images") -> `recoveryProcessUrl`, `Certificate of Analysis`/`Safety data sheet`/`Transfilling document` -> `*Url`, the three precursor files -> `precursor*Url`, `Quality report of product` -> `qualityReportUrl`. The legacy text `Waste information record` -> `wasteInformationNotes`. Legacy group titles ("Group title") are flattened.

## UI evaluation

Pass 2 on a local seed (Italian chrome, demo admin of each org). Seed replay creates the demo instance (stream page, Past instances tab), the first Task form loads for the demo user, and the last Passport page renders (identity, snapshot, Inputs tree, "Used in" only when signed in as the issuing org; signed out it is absent). Every Task schema was linted statically for missing titles and unlabeled enums.

**Works.** Single-organisation stream (organization-1): demo B-IM-01 closed with Passport; Tasks are URL-stub heavy and render as link fields.

**Issues.**
- rough: field order alphabetical (fixed, 4 Tasks).

**Platform bugs (not fixed here).**
- Platform: property order is not preserved from the Config; every Task needs an explicit `ui:options.order` (this family now has it). A default of authored order would remove the footgun.
- Platform: scalar array rows are labeled `<title>-<n>` (e.g. "URL-1"), and nested object rows in arrays still render in alphabetical order (no `order` on `items`).
- Platform: the `/my` card for an Org stream shows "nessuna esecuzione" and "0 ruoli" even with closed demo instances and roles in the Config.
- Nit: Config text is English under the Italian app chrome ("Aggiungi elemento", "Da fare"); there is no per-Config locale.

**Fixed.** Config-level items marked (fixed) above, as fixups of this family's convert commit.

## Integration fixes

- `subCategorySlug` substitute (`flat-screen-displays`) removed per the coordinator rule (legacy slug absent from `categories.yaml`).
- Role names `Mechanic`/`Supervisor` aligned to the lowercase names defined first in `gallium-notarization` (one name per role slug per org).

## Demo

One batch `B-IM-01` runs through all six Tasks and is locked: one Passport, no upstream (trace depth 0).
