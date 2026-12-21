# Chain 015: gallium-v2

## Source

Legacy Stream `6a2abda46f12c95446e6c164` ("Gallium stream v2", 6 steps, 6 orgs, 0 instances). It is the c161 Indium v2 template made Gallium, with `closing-the-loop` as first org. Part of family gallium-dalp (chains 015, 016, 017). The indium family (chains 002 to 004, 008) is converted by another agent with the same five downstream orgs; no reuse across families, overlaps listed below.

## Orgs

| slug | display name |
| --- | --- |
| closing-the-loop | Closing the loop |
| due2lab | Due2Lab |
| critical | CRITICAL |
| dockweiler | Dockweiler |
| ifw | IFW |
| atlant-3d | Atlant-3D |

## Segments

GTIN = `09506000` + `015` + stream index + check digit.

| # | Org | Stream key | Legacy steps | Anchor kind | Inputs from | Passport (GTIN) |
| --- | --- | --- | --- | --- | --- | --- |
| 01 | closing-the-loop | gallium-v2-collection | 1 (1.1, 1.2) | batch | none (first) | Gallium-bearing waste batch (09506000015019) |
| 02 | due2lab | gallium-v2-analysis | 2 (2.1) | sample | `sourceBatch` (one) from `closing-the-loop/gallium-v2-collection/batch` and `organization-1/gallium-ewaste-collection/batch` | Gallium waste analysis (09506000015026) |
| 03 | critical | gallium-v2-recovery | 3 (3.1, 3.2) | recovery | `samples` (many, min 1) from `due2lab/gallium-v2-analysis/sample` | Recovered gallium (09506000015033) |
| 04 | dockweiler | gallium-v2-tmga | 4 (4.1 to 4.3) | tmgaBatch | `recovery` (one) from `critical/gallium-v2-recovery/recovery` | TMGa batch (09506000015040) |
| 05 | ifw | gallium-v2-precursor | 5 (5.1 to 5.3) | precursor | `tmgaBatch` (one) from `dockweiler/gallium-v2-tmga/tmgaBatch` | Gallium precursor (09506000015057) |
| 06 | atlant-3d | gallium-v2-device | 6 (6.1 to 6.3) | device | `precursor` (one) from `ifw/gallium-v2-precursor/precursor` | DALP gallium device (09506000015064) |

Chain: `closing-the-loop` batch -> `due2lab` sample -> `critical` recovery run (many samples) -> `dockweiler` TMGa batch -> `ifw` precursor -> `atlant-3d` device.

## Hard calls

| # | Decision | Options | Why |
| --- | --- | --- | --- |
| 1 | The five downstream streams (02 to 06) are the shared downstream for chains 015, 016 and 017. Stream 02 takes `sourceBatch` from a list of two collection streams (015's `closing-the-loop` and 017's `organization-1`). | Duplicate 02 to 06 in 016 and 017 under their own keys; or share them | The legacy streams f6db and c195 are the same gallium template with a different first org; steps 2 to 6 have identical fields, roles and orgs (verified by diff). Sharing keeps one Config per real segment and one chain tree that continues past either collection. Only 02's `from` differs per variant. |
| 2 | Gallium wording fixed where copy-pasted from Indium: step 2 title "Quantification of indium content in waste sample" -> "gallium"; "Collection and dismantling of galllium waste" typo; 5.3 "Advanced indium precursor data sheet" -> "gallium"; step 5 title "Advanced In precursor production" -> "Advanced Ga precursor production"; step 6 title kept; DPP productName "Indium recycling audit" and description (copied from shipment audit) replaced per stream. | Keep legacy text | Obvious copy-paste (the c161 Indium template); the product is gallium/TMGa. |
| 3 | The legacy `dpp` block (one audit-wide GTIN, `lotInputKey: shipmentRef` that is no field of this Stream, `process_id_hex` serial) is discarded. Each segment issues its own Passport with a GTIN from the chain block, lot = serial = unit id. | Port the block | Broken copy from the shipment audit (4b55). |
| 4 | Every downstream segment gets an operator-entered unit id (`sampleId`, `recoveryId`, `tmgaBatchId`, `precursorId`, `deviceId`) on its first Task, merged into the first legacy Task so the form count stays equal to legacy. | Use `number:` counters; separate "receive" Task | The legacy Stream had one id per Stream instance only; plant-side ids (lab sample ID, batch numbers) are external labels, as in Example A. Counters would hide the external id from the operator. |
| 5 | `critical` recovery takes many analysed samples (`many: true`, min 1). Every other hand-off is one upstream Passport. | All single; all many | A recovery run commonly pools samples; the legacy Stream is silent. The input is only a reference; no quantity is enforced. Change to single if a run is per sample. |
| 6 | Enrichment: `weightTons` number (legacy string; the sibling variants c195/f6db carry `(tons)` as description and `number`, so the unit is taken as tons for 015 too), `collectedOn` with `format: date` (legacy free-text "Time of collection"), `galliumContentPct` optional number in the analysis, input fields replace free-text hand-off ids, passport snapshots show `$inputs[…].lot` and `sourceWeightTons`. | Keep strings | Typed numbers/dates make the Passport usable; free-text "time of collection" stored dates in practice. |
| 7 | Category: legacy `subCategorySlug: e-waste` does not exist in `server/config/categories.yaml`; all streams use `recycling-and-recovery` with no `subCategorySlug` (dropped at integration instead of substituting `printed-circuit-boards-pcb`). | Omit sub category; `led-lighting`; `power-electronics` | Revisit if an e-waste subcategory is added. |
| 8 | Timezone `Europe/Rome` on every stream (legacy has none). | Per-org country zones | Only affects `$today`; a platform default is safest for a demo. |
| 9 | Where a legacy Task had no `required`, fields stay optional (4.1 transfilling document, 4.2 safety data sheet, 5.2 testing report, 6.1/6.2). | Make them required | Faithful to legacy; locking is guarded by `readyWhen` on the key final artefact (analysis report, process files, CoA, data sheet, characterization report). |
| 10 | Legacy 6.1 "Device design files" is `type: string` with no file widget, so it stays a plain text field `designFiles`, not a URL. | Convert to URI | It was never a file field. |
| 11 | Lock Task roles: the role of the last legacy Task (operator; analyst; projectmanager; headofquality; projectmanager; qamanager). | A dedicated role | No approval role exists in legacy. |

## Reuse

- Streams 02 to 06 are used by chain 017 (and via 017, 016): chain 017's collection feeds `due2lab/gallium-v2-analysis`.
- Stream 01 is not reusable by 016/017: different org (`closing-the-loop` vs `organization-1`), a second Task (1.2 shipment documentation) and a different 1.1 form.
- Overlap with the indium family (another agent): the same five orgs (`closing-the-loop`, `due2lab`, `critical`, `dockweiler`, `ifw`, plus `atlant-3d`) and same role slugs/palettes appear there; stream keys are chain-prefixed so they cannot clash. Role names and palettes here match the legacy exports (identical to the Indium ones), so `orgs.yaml` / identity role unions should agree. Step 3 (`critical` recovery) and step 4 (TMGa vs TMIn) are material-specific, so not merged across families.

## Dropped or stubbed fields

| Stream | Field | Legacy | Now |
| --- | --- | --- | --- |
| collection | Waste information record | native file | `wasteInformationRecordUrl` (uri) |
| collection | Waste documentation | native file | `wasteDocumentationUrl` (uri) |
| analysis | Analysis report (pdf) | native file | `analysisReportUrl` (uri) |
| recovery | Recovery report | native file | `recoveryReportUrl` (uri) |
| recovery | Process supplementary files | file list | `processFileUrls` (array of uri) |
| recovery | blank-titled array " " of "Process A" strings | junk Composer default | dropped |
| tmga | Transfiling document, Safety data sheet, Certificate of Analysis | native files | `transfillingDocumentUrl`, `safetyDataSheetUrl`, `certificateOfAnalysisUrl` (uri) |
| precursor | Testing report, Precursor data sheet | native files | `testingReportUrl`, `precursorDataSheetUrl` (uri) |
| precursor | "Supplementatry process informationString field" (typo, generic default title) | string | `synthesisConditions` (textarea, titled from the legacy `inputKey`) |
| device | Final product characterization report | native file | `characterizationReportUrl` (uri) |
| all | legacy `inputKey` descriptions | free text | used only as titles, not keys |

## UI evaluation

Pass 2 on a local seed (Italian chrome, demo admin of each org). Seed replay creates the demo instance (stream page, Past instances tab), the first Task form loads for the demo user, and the last Passport page renders (identity, snapshot, Inputs tree, "Used in" only when signed in as the issuing org; signed out it is absent). Every Task schema was linted statically for missing titles and unlabeled enums.

**Works.** Showcase. Six streams (collection, analysis, recovery, TMGa, precursor, device). Passports chain batch -> sample -> recovery -> TMGa -> precursor -> device with correct counts (recovery takes 2 samples); "Used in" visible to issuing org only.

**Issues.**
- rough: field order alphabetical (fixed, 6 Tasks); `samples[]` and `processFileUrls[]` items untitled (fixed).

**Platform bugs (not fixed here).**
- Platform: property order is not preserved from the Config; every Task needs an explicit `ui:options.order` (this family now has it). A default of authored order would remove the footgun.
- Platform: scalar array rows are labeled `<title>-<n>` (e.g. "URL-1"), and nested object rows in arrays still render in alphabetical order (no `order` on `items`).
- Platform: the `/my` card for an Org stream shows "nessuna esecuzione" and "0 ruoli" even with closed demo instances and roles in the Config.
- Nit: Config text is English under the Italian app chrome ("Aggiungi elemento", "Da fare"); there is no per-Config locale.

**Fixed.** Config-level items marked (fixed) above, as fixups of this family's convert commit.

## Integration fixes

- `subCategorySlug: printed-circuit-boards-pcb` removed from all six Configs (coordinator rule).

## Demo

`demo.yaml` issues 10 Passports: a collection batch, two analysis samples (`S-GA-01` bound to that batch with `passportOf`, `S-GA-02` bound to chain 017's `organization-1/gallium-ewaste-collection/batch` with `passportFrom`), one recovery taking both samples, then one TMGa batch, one precursor and one device. It replays after chain 017's demo. Trace from the device:

    device DEV-GA-01
      precursor PRE-GA-01
        TMGa batch TMGA-01
          recovery REC-GA-01
            sample S-GA-01
              batch B-GA-V2-01 (closing-the-loop)
            sample S-GA-02
              batch B-GA-EW-01 (organization-1, chain 017)

Six orgs deep (seven with the ewaste collector), fan-in 2 at the recovery, two different collection streams feeding one analysis stream.
