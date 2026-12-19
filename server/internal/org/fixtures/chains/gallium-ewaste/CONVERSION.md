# Chain 017: gallium-ewaste

## Source

Legacy Stream `6a6cbd573c9e9e30c4bcc195` ("Gallium from e-waste, DALP 3D printing", 6 steps, 6 orgs, 0 instances), the cleanest of the gallium family. Family gallium-dalp (015, 016, 017). Chain 016 (`gallium-loops-demo`) is the same Stream and reuses this chain.

## Orgs

| slug | display name |
| --- | --- |
| organization-1 | Organization 1 |

(The downstream orgs `due2lab`, `critical`, `dockweiler`, `ifw`, `atlant-3d` are listed in chain 015's CONVERSION.md.)

## Segments

GTIN = `09506000` + `017` + stream index + check digit.

| # | Org | Stream key | Legacy steps | Anchor kind | Inputs from | Passport (GTIN) |
| --- | --- | --- | --- | --- | --- | --- |
| 01 | organization-1 | gallium-ewaste-collection | 1 (1.1) | batch | none (first) | Gallium-bearing e-waste batch (09506000017013) |
| 02 to 06 | due2lab, critical, dockweiler, ifw, atlant-3d | reused from chain 015 (`gallium-v2-analysis`, `-recovery`, `-tmga`, `-precursor`, `-device`) | 2 to 6 | | `due2lab/gallium-v2-analysis` takes `organization-1/gallium-ewaste-collection/batch` as a second source of `sourceBatch` | see chain 015 |

Chain: `organization-1` batch -> `due2lab` sample -> `critical` recovery -> `dockweiler` TMGa batch -> `ifw` precursor -> `atlant-3d` device.

## Hard calls

| # | Decision | Options | Why |
| --- | --- | --- | --- |
| 1 | Steps 2 to 6 are not rewritten; chain 015's streams are reused (see Reuse). | Duplicate five Configs | Same fields, roles and orgs as 015 (diff of the legacy exports: only step 1 and the Stream name differ). |
| 2 | `organization-1` keeps its placeholder slug (committed as-is, per the locked decision) with roles `chemicalanalyst` (violet) and `machineoperator` (yellow) from c195. | Rename to a real org | Locked: real slugs as-is; there is no real org in the export. |
| 3 | Legacy 1.1 fields kept: Batch IDs, Device model/type, Quantities, Date of collection (date picker), Waste code, Weight (tons, number) and the waste information record; all required. `weightTons` is a number, `collectedOn` `format: date`, the file a URL. Batch ID becomes the batch id (mint). | Auto-numbering | The batch id is an external label. |
| 4 | Lock Task added, roles = both legacy roles; guarded by the record link existing. | Single role | Both roles are listed on 1.1 and there is no later step. |
| 5 | Same category fallback as chain 015 (`e-waste` is not in `categories.yaml`; `subCategorySlug` dropped). | | See chain 015, hard call 7. |
| 6 | Fixes of indium copy-paste text live in chain 015's downstream Configs (see its hard call 2). The legacy DPP block is discarded for the same reason as 015 hard call 3. | | |

## Reuse

- Reuses chain 015 streams 02 to 06 (`due2lab--gallium-v2-analysis` and the four after it). The only edit to the shared files is the `from` list on `due2lab--gallium-v2-analysis` (`sample.sourceBatch`), which names both collection streams.
- Chain 016 reuses this chain's stream 01 (see its CONVERSION.md).
- Overlap note: `organization-1` is the placeholder first org in many demo families (PV, PID-less demos); other converters may give it different roles. This chain's roles are `chemicalanalyst` (violet) and `machineoperator` (yellow); the identity role union must accept both.

## Dropped or stubbed fields

| Field | Legacy | Now |
| --- | --- | --- |
| Waste information record (two properties, one untyped file, one `"Waste information record "` string with a trailing space title) | native file + stray string | single `wasteInformationRecordUrl` (uri); the stray string duplicate dropped |
| Weight description `(tons)` | description | folded into the title "Weight (tons)" |

## UI evaluation

Pass 2 on a local seed (Italian chrome, demo admin of each org). Seed replay creates the demo instance (stream page, Past instances tab), the first Task form loads for the demo user, and the last Passport page renders (identity, snapshot, Inputs tree, "Used in" only when signed in as the issuing org; signed out it is absent). Every Task schema was linted statically for missing titles and unlabeled enums.

**Works.** Collection stream: demo batch B-GA-EW-01 closed; its Passport lists "Used in" the due2lab analysis sample (signed in as organization-1 only).

**Issues.**
- rough: field order alphabetical (fixed, 1 Task).

**Platform bugs (not fixed here).**
- Platform: property order is not preserved from the Config; every Task needs an explicit `ui:options.order` (this family now has it). A default of authored order would remove the footgun.
- Platform: the `/my` card for an Org stream shows "nessuna esecuzione" and "0 ruoli" even with closed demo instances and roles in the Config.
- Nit: Config text is English under the Italian app chrome ("Aggiungi elemento", "Da fare"); there is no per-Config locale.

**Fixed.** Config-level items marked (fixed) above, as fixups of this family's convert commit.

## Integration fixes

- `subCategorySlug: printed-circuit-boards-pcb` removed (coordinator rule).

## Demo

One e-waste batch `B-GA-EW-01` is registered and locked: one Passport, no upstream. Chain 015's demo consumes it as the second source of the analysis `sourceBatch`.
