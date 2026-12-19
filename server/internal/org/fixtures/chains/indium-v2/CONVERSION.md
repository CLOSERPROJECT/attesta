# Chain 003 `indium-v2`

## Source

Legacy Stream `6a2ab9bb6f12c95446e6c161` ("Indium stream v2", 6 steps, 6 orgs, 3 instances, the only Indium export with an issued DPP). Legacy `c174` (chain 004) is identical for steps 1-6 and reuses every stream below. Chain 002 (`indium-v1`) reuses them too. This is the showcase chain: it carries the richest data structures of the family.

## Segments

| Org | Stream key | Legacy steps | Anchor kind | Inputs from | Passport (GTIN) |
| --- | --- | --- | --- | --- | --- |
| closing-the-loop | `indium-v2-collection` | 1 (1.1-1.5) | `batch` | none (chain start) | waste batch (09506000003016) |
| due2lab | `indium-v2-analysis` | 2 (2.1) | `sample` | `sourceBatch` <- closing-the-loop/indium-v2-collection/batch | analysis (09506000003023) |
| critical | `indium-v2-recovery` | 3 (3.1-3.2) | `recovery` | `sourceAnalysis` <- due2lab/indium-v2-analysis/sample | recovered indium (09506000003030) |
| dockweiler | `indium-v2-tmin` | 4 (4.1-4.3) | `canister` | `sourceRecovery` <- critical/indium-v2-recovery/recovery | TMIn canister (09506000003047) |
| ifw | `indium-v2-precursor` | 5 (5.1-5.3) | `precursor` | `tminCanisters` (many, min 1) <- dockweiler/indium-v2-tmin/canister | precursor (09506000003054) |
| atlant-3d | `indium-v2-device` | 6 (6.1-6.3) | `device` | `precursor` <- ifw/indium-v2-precursor/precursor | DALP device (09506000003061) |

Chain tree: collection -> analysis -> recovery -> tmin -> precursor -> device (a line; chain 004 hangs a warehouse stream off `device`).

## Orgs

| slug | display name |
| --- | --- |
| closing-the-loop | Closing the loop |
| due2lab | Due2Lab |
| critical | CRITICAL |
| dockweiler | Dockweiler |
| ifw | IFW |
| atlant-3d | Atlant-3D |

## Hard calls

- **Typed collection record.** Legacy 1.1 held six free-text strings. Now `quantity` is an integer (device count, assumed from "Quantities"), `weightKg` a number (kg assumed; the legacy had no unit), `collectedOn` a date, `wasteCode` a pattern-checked EWC code (`16 02 13*` style) rather than a closed enum, because the legacy export names no code list. Options: keep strings (lossless), closed enum of EWC codes (invented list). Chosen: typed + pattern, since downstream snapshots can then do arithmetic and the Passport reads cleanly.
- **Batch ID is the anchor id.** Legacy "Batch IDs" (plural, a string) becomes the single id of the waste batch entity (`batchId`, minted from the form). A collection with several physical batches is several Org stream instances.
- **Fractions become a child entity.** Legacy 1.4 was an array of strings titled "Fraction A". Now an array of `{name, weightKg}` rows, minted as `fraction` entities (`refs: {batchId: batch}`, ids `<batch>.<n>`), at least one row required. The Passport carries the rows and `indiumFractionKg` total, and a History measure sums them.
- **Shipment regime enrichment.** Legacy 1.2 mentioned "Basel (hazardous) or Annex VII (non-hazardous)" only in its description. It is now a required radio `wasteRegime` (`basel` / `annexVii`).
- **Analysis gets numbers.** Legacy 2.1 was a PDF plus a text. Added optional `indiumContentMgKg` (number) and `otherElements` (text) so the sample Passport has a quantity downstream can show. Optional, never enforced.
- **Recovery gets mass and steps.** Added optional `recoveredIndiumKg` (History measure, in the Passport). The legacy `" "` (blank-titled) array of "Process A" strings in 3.2 is read as the list of process steps followed (`processSteps`), the files array becomes `supplementaryFileUrls`.
- **Canister is the TMIn unit.** The legacy is silent on the unit of Dockweiler's step; "canister preparation and usage" (4.1) makes the canister the natural anchor, identified by a physical `canisterId` entered at the transfilling Task. Added optional `purityPercent` (0-100) on the certificate of analysis ("verifies TMIn quality/purity").
- **Many canisters feed one precursor.** `ifw` takes `tminCanisters` as `many: true, min: 1` (one synthesis may consume several canisters). Quantities per canister are not modelled (legacy has none).
- **Unit ids.** Where the legacy gave no identifier (recovery, precursor, device) ids are platform-numbered per day (`REC-`/`PRE-`/`DEV-` + `yymmdd` + counter). Where operators already hold a physical id (batch, sample, canister) the id comes from the form.
- **Order enforced by readyWhen.** Legacy substeps were strictly linear; each Task after the first has a `readyWhen` on the fact written by the previous Task.
- **Category.** Legacy `subCategorySlug: e-waste-indium` is not in `server/config/categories.yaml`; dropped; `categorySlug: recycling-and-recovery` kept.
- **Time zone.** The export has none; all orgs use `Europe/Rome` (only `$today` and day-numbered ids depend on it).
- **Broken legacy DPP discarded.** Legacy `dpp` (productName "Indium recycling audit", `lotInputKey: shipmentRef`, a field that does not exist) is copy-paste from the gallium shipment audit. Replaced by a real per-stream scheme.
- **Single-role locks.** Each lock Task is gated to one role of that org: operator, analyst, projectmanager, headofquality, projectmanager, qamanager.

## Reuse

Chain 002 and chain 004 reuse the six streams of this chain (see their CONVERSION.md). No stream here was reused from elsewhere.

## Dropped or stubbed fields

All file fields are `type: string, format: uri` links (no attachment storage):

- 1.1 `Waste information record` (file) -> `wasteRecordUrl`; the duplicate text field `"Waste information record "` (trailing space) -> optional `wasteRecordNotes`.
- 1.2 `Shipment documents` -> `shipmentDocumentsUrl`; 1.3 `Dismantling report` -> `dismantlingReportUrl`; 1.5 `Waste documentation` -> `wasteDocumentationUrl`.
- 2.1 `Analysis report (pdf)` -> `analysisReportUrl`; 3.1 `Recovery report` -> `recoveryReportUrl`; 3.2 `Process supplementary files` -> array `supplementaryFileUrls`.
- 4.1 `Transfiling document` -> `transfillingDocumentUrl`; 4.2 `Safety data sheet` -> `safetyDataSheetUrl`; 4.3 `Certificate of Analysis` -> `certificateOfAnalysisUrl`.
- 5.2 `Testing report` -> `testReportUrl`; 5.3 `Precursor data sheet` -> `dataSheetUrl`; 5.1 text field with the doubled title "Supplementatry process informationString field" -> `synthesisConditions`.
- 6.1 `Device design files` (a string in the legacy) -> uri `designFilesUrl`; 6.3 `Final product characterization report` -> `characterizationReportUrl`.
- Legacy `inputKey` free-text descriptions are not carried over (they were instructions, not keys).

## UI evaluation

Pass 2 on a local seed (Italian chrome, demo admin of each org). Seed replay creates the demo instance (stream page, Past instances tab), the first Task form loads for the demo user, and the last Passport page renders (identity, snapshot, Inputs tree, "Used in" only when signed in as the issuing org; signed out it is absent). Every Task schema was linted statically for missing titles and unlabeled enums.

**Works.** Showcase. Six streams across closing-the-loop, due2lab, critical, ifw, dockweiler, atlant-3d. Verified: due2lab sample picker offers only the declared source (`closing-the-loop/indium-v2-collection/batch`; the gallium batch is not offered and a pasted gallium path gives "Nessun Passaporto emesso"); selected value shows an "Apri Passaporto" link; demo Passports exist for every stream (precursor PRE-261218-1 takes two canisters, devices take one precursor each). Deepest Passport (warehouse WH-261218-1, signed in as critical): device -> precursor -> TMIn canister -> recovered indium -> analysis -> waste batch; the second device's branch shows the shared ancestors as "già mostrato sopra" once, not repeated. "Used in" lists downstream Passports for the issuing org only.

**Issues.**
- rough: field order alphabetical (fixed, 9 Tasks); `tminCanisters[]` item untitled (fixed).
- nit: English Config text under Italian chrome.

**Platform bugs (not fixed here).**
- Platform: property order is not preserved from the Config; every Task needs an explicit `ui:options.order` (this family now has it). A default of authored order would remove the footgun.
- Platform: scalar array rows are labeled `<title>-<n>` (e.g. "URL-1"), and nested object rows in arrays still render in alphabetical order (no `order` on `items`).
- Platform: the `/my` card for an Org stream shows "nessuna esecuzione" and "0 ruoli" even with closed demo instances and roles in the Config.

**Fixed.** Config-level items marked (fixed) above, as fixups of this family's convert commit.

## Integration fixes

- `subCategorySlug` substitute (`flat-screen-displays`) removed per the coordinator rule.

## Demo

`demo.yaml` issues 11 Passports: one waste batch, one sample, one recovery, two TMIn canisters (`TMIN-C-001`, `TMIN-C-002`) from that recovery, two precursors (the first takes both canisters, the second only `TMIN-C-002`), and two devices (one per precursor). The warehouse chain ships both devices. Trace from the first device:

    device DEV-1
      precursor PRE-1
        canister TMIN-C-001
          recovery
            sample S-IN-2601-A
              batch B-IN-2601
        canister TMIN-C-002
          recovery (same Passport)
            ...

The second device traces through precursor 2 to `TMIN-C-002` and the same recovery, sample and batch: six orgs deep, fan-in 2 at the precursor.
