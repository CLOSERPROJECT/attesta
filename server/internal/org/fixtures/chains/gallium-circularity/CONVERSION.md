# Chain 006: gallium-circularity

## Source

- Legacy Formata Stream `69e886a89c9a659739b9f345` ("Gallium circularity trace", English, 6 steps, 6 orgs, 0 instances in the 2026-11-19 export). Its byte-identical re-import `…c192` is ignored.
- It is the only legacy Stream with explicit hand-off fields: `destinationOrg`/`recipientOrg` enums and shared identifiers (`shipmentReference` → `receivedShipmentReference`, Sample IDs → `feedSampleIds`, `lotNumber` → `secondaryGaLot`, `waferLotId` → incoming `waferLotId`). Every one of them became a Passport input.
- Converted against the Config contract in ARCHITECTURE §3 and §7 (pass 1: authoring; validation with `inputs`/`inputFields` stripped).

## Orgs

| slug | display name |
| --- | --- |
| organization-1 | Organization 1 |
| organization-2 | Organization 2 |
| critical | CRITICAL |
| dockweiler | Dockweiler |
| ifw | IFW |
| closing-the-loop | Closing the loop |

`atlant-3d` (Atlant-3D) appears only as a destination value in the ifw release catalog and owns no stream in this chain.

## Segments

| # | org | stream key | legacy steps | anchor kind (instance id) | inputs from | Passport (GTIN, lot / serial) |
| --- | --- | --- | --- | --- | --- | --- |
| 01 | organization-1 | `gallium-circularity-scrap-sorting` | 1 (1.1–1.3) | `scrapBatch` (numbered `SB-yymmdd-n`), child `fraction` | none (chain head) | scrapBatch, `09506000006017`, shipmentReference / batch id |
| 02 | organization-2 | `gallium-circularity-sampling` | 2 (2.1–2.3) | `samplingRun` (numbered `SR-yymmdd-n`); `each: sample` Job per sample | `samplingRun.receivedShipment` ← organization-1/…-scrap-sorting/scrapBatch (one, min 1) | **sample**, `09506000006024`, sampling run id / sample id |
| 03 | critical | `gallium-circularity-recovery` | 3 (3.1–3.3) | `recoveryBatch` (numbered `RB-yymmdd-n`), child `feed` | `recoveryBatch.feedSamples` (many, min 1) and `feed.sample` (one per row) ← organization-2/…-sampling/sample | recoveryBatch, `09506000006031`, batch id / batch id |
| 04 | dockweiler | `gallium-circularity-refining` | 4 (4.1–4.3) | `purificationBatch` (id = `batchIdentifier`) | `purificationBatch.feedIntermediate` ← critical/…-recovery/recoveryBatch (one, min 1) | purificationBatch, `09506000006048`, lotNumber / batch id |
| 05 | ifw | `gallium-circularity-wafers` | 5 (5.1–5.3) | `growthBatch` (id = `growthBatchId`) | `growthBatch.secondaryGaLot` ← dockweiler/…-refining/purificationBatch (one, min 1) | growthBatch, `09506000006055`, waferLotId / batch id |
| 06 | closing-the-loop | `gallium-circularity-mems-deposition` | 6 (6.1–6.2) | `depositionRun` (numbered `DR-yymmdd-n`) | `depositionRun.waferLot` ← ifw/…-wafers/growthBatch (one, min 1) | depositionRun, `09506000006062`, run id / run id |

Every stream ends with a `lock` Task (`onSubmit.passport: {}`, `readyWhen` on the last required fact). Stream keys are prefixed `gallium-circularity-`.

### Chain tree (what a demo trace from the terminal Passport shows)

```
MEMS deposition run DR-…            closing-the-loop   waferLot
└─ wafer lot WL-… (growth batch)    ifw                secondaryGaLot
   └─ refined Ga lot (purif. batch) dockweiler         feedIntermediate
      └─ recovery batch RB-…        critical           feedSamples (many)
         ├─ sample SR-…-S1          organization-2     (dpp.inputs: run's receivedShipment)
         │  └─ scrap shipment SHP-… organization-1
         └─ sample SR-…-S2          organization-2
            └─ scrap shipment SHP-… (same node, DAG sharing)
```

The fan-in at critical (several samples from one shipment) is the showcase diamond for trace (`Seen` nodes). One wafer-lot Passport may also feed several deposition runs (fan-out, visible in "used in").

## Hard calls

| # | Decision | Options weighed | Why |
| --- | --- | --- | --- |
| 1 | Six Org streams, one per legacy step; no merge | Merge the two placeholder orgs (organization-1/2) into one stream | Each step is a different org and a different unit; the architecture rule is one stream per (org, contiguous run). |
| 2 | organization-2 issues one Passport **per sample** (`each: sample` Job with its own dispatch + lock); the sampling run is the stream instance and holds the shipment input | One Passport per sampling run listing sample ids; anchor = sample (one instance per sample) | The legacy recovery step picks individual samples (`feedSampleIds`), so critical must bind sample Passports. The plan creates N samples from one shipment, so the run stays the instance (Feragame truck → lot shape). The shipment input is reached from each sample Passport with `dpp.inputs` (Example D). Cost: dispatch moves from one batch form (Sample IDs list, one custody seal) to one short form per sample (custody seal per sample). |
| 3 | Every prepared sample must get a dispatch record; `recipientOrg` gains `retained` (Retained by the lab) | Let undispatched samples stay open | An `each` member without a finished Job keeps the run open forever (closing rule). A retained sample still gets its Passport; it simply never shows up as an input downstream. |
| 4 | critical uses Example B: one `feeds[]` array of `{sample, massG}` rows (child entity `feed` with input `sample`), and the transform derives the anchor's `feedSamples` list from the rows | Example B literally (separate `lots` list plus allocation rows: double entry); rows only with a `dpp.inputs` expr | One picker per row, no double entry, and the anchor still declares `many: true, min: 1` so the Passport's default inputs and `min` work without `dpp.inputs`. `massG` (grams fed per sample) is an enrichment: it makes the snapshot compute "estimated Ga fed" and "yield on estimated Ga fed" from the sample Passports' `estimatedGaContentPct` via `$inputs`. Duplicate samples are rejected in a `bind`. |
| 5 | Legacy `destinationOrg`/`recipientOrg` enums stay as informational catalog fields of real org slugs plus `other`; the binding is always the downstream Passport input | Drop them (the input already says who consumed it); keep the raw legacy values | The intended recipient is part of the release record and lands in the snapshot, while consumption is proven by the downstream input. Mapping (ARCHITECTURE §7.3): `erp` → `organization-2` (step 2's org; "erp" was the legacy label for the sampling partner), `critical` → `critical`, `dockweiler-chemicals` → `dockweiler`, `freiberger` → `ifw` (step 5's org), `atlant3d` → `atlant-3d`. |
| 6 | The ifw release offers `closing-the-loop` (default), `atlant-3d`, `other` | `atlant-3d` only, as the legacy enum said | Legacy step 6 (the actual consumer) belongs to closing-the-loop, running an ATLANT 3D platform (`atlant3d-flow`). The enum predates or contradicts the step owner; offering both keeps the legacy value and the real flow. The single-value legacy enums at 4.3 and 5.3 also gained `other` for consistency. |
| 7 | Passport `lot` = the human hand-off id; `serial` = the subject id | `lot = serial = subjectId` everywhere | The id printed on transport documents and packages is what a receiver scans or searches in the picker: `shipmentReference` (01), the sampling run (02, lot = batch, serial = item), `lotNumber` (04), `waferLotId` (05). Streams without a legacy hand-off id (03, 06) use the numbered id for both. These ids and the form-minted batch ids get a pattern (≤ 20 letters, digits, `.`, `-`), are uppercased, and are re-checked in a `bind` because a `/` or space would corrupt the Digital Link. |
| 8 | Instance ids: numbered (`SB-`, `SR-`, `RB-`, `DR-` + `yymmdd-n`) where the legacy step had no id; form-minted where it had one (`batchIdentifier`, `growthBatchId`) | Ask for an id everywhere | Keeps legacy ids where they existed and avoids invented free-text ids elsewhere (ADR-0021 numbering). |
| 9 | Single inputs for refining, wafers and deposition; `many` only at recovery | `many` everywhere "to be safe" | The legacy carries one id at each of those hand-offs and a list only at 3.1. Reuse (one upstream Passport feeding several downstream units) needs no `many`: it is unlimited by design (Q2). |
| 10 | Upstream cross-checks live in the snapshot as warning rows (dockweiler declared feed type vs the intermediate's form; deposition `wafersUsed` vs the wafer lot's `releasedWaferCount`), not as Commit errors | Block the Commit | `$inputs` is bound only in `dpp` expressions (A1 H6), so transforms and `readyWhen` cannot read upstream facts. The warning is frozen with the Passport. Revisit if H6 opens `$inputs` to transforms. |
| 11 | Enrichments | Keep the legacy shapes | Typed rows and checks where the domain is clear: `fraction` child entity for accepted fractions + mass balance `bind` (accepted + rejected ≤ gross) + unique fraction codes; `keyImpurities` free text → `[{element, ppm}]`; purity grade catalog with `minPct` and a `bind` rejecting a measured purity below the grade; release gated on a `releasable` disposition (catalog flag, with `blockedReason`); `releasedWaferCount ≤ waferCount` (Ajv `$data` + `bind`, A+B pattern); `netMassKg` added to the dockweiler transfer (the lot had no quantity); `wafersUsed` added to the deposition recipe (a wafer lot can feed several runs); `nominalSampleMassG` required (it seeds each sample's mass) and `sampleCount ≤ 50`; per-sample measured mass at dispatch; dates as `format: date` with `default: $today`; closed single-select lists as catalogs (labels reused in snapshots), multi-selects as inline enums. |
| 12 | Timezone `Europe/Brussels` for all six orgs | Per-org zones | The legacy export carries none; all orgs are in CET, and the zone only drives `$today` and numbering days. |
| 13 | `categorySlug: recycling-and-recovery`, no `subCategorySlug` | Map `e-waste` to `printed-circuit-boards-pcb` | `e-waste` is not in `server/config/categories.yaml`; inventing a mapping would misfile the streams. |
| 14 | Role slugs kept; lowercase legacy names capitalized (`supervisor` → Supervisor, `analyst` → Analyst). Lock roles: the role of the release Task (ifw: `projectmanager`) | — | Naming rule §7.3. |
| 15 | Legacy `analysisReport` (2.2) stays a text field | Treat it as a file | It is `type: string` with a textarea widget in the export, not a file field. |
| 16 | History boards and measures on every stream, with `unit: none` for grams and wafer counts; no Act now `card` on the sampling stream | Card with sample chips | `card.items.progress` is mandatory and samples have no meaningful a/b progress. |

## Reuse

None. The critical, dockweiler, ifw and closing-the-loop segments of this chain have different fields from the Indium and Gallium-DALP families (those use generic "report" file fields and a TMGa/precursor flow), so no content-identical stream exists to reference, and no other chain references these.

## Dropped or stubbed fields

File fields stubbed as URL fields (`format: uri`, Q3):

| legacy step.field | Config field |
| --- | --- |
| 1.2 `Sorting Photos` (file list) | `scrapBatch.sortingPhotoUrls` (array) |
| 1.3 `transportDocument` | `scrapBatch.transportDocumentUrl` |
| 2.2 `Sample Photo Set` | `samplingRun.samplePhotoUrls` (array: the legacy title says "set") |
| 3.2 `Assay Certificate` | `recoveryBatch.assayCertificateUrl` |
| 3.3 `releaseDocument` | `recoveryBatch.releaseDocumentUrl` |
| 3.3 `safetyAttachment` | `recoveryBatch.safetyDataSheetUrl` |
| 4.2 `certificateOfAnalysis` | `purificationBatch.certificateOfAnalysisUrl` |
| 4.3 `transferSpecSheet` | `purificationBatch.transferSpecSheetUrl` |
| 5.2 `metrologyReport` | `growthBatch.metrologyReportUrl` |
| 5.3 `releasePackage` | `growthBatch.releasePackageUrl` |
| 6.1 `runSheet` | `depositionRun.runSheetUrl` |
| 6.2 `microscopyAttachment` | `depositionRun.microscopyUrl` |

Replaced by Passport inputs (free-text hand-off ids dropped):

- 2.1 `receivedShipmentReference` → `samplingRun.receivedShipment` input.
- 2.3 `Sample IDs` → one dispatch per sample (the sample id is the Job instance).
- 3.1 `feedSampleIds` → `feeds[].sample` inputs (+ `massG`), derived `recoveryBatch.feedSamples`.
- 5.1 `secondaryGaLot` (free text) → `growthBatch.secondaryGaLot` input.
- 6.1 `waferLotId` (incoming, free text) → `depositionRun.waferLot` input.

Reshaped: 3.2 `Key Impurities (ppm)` (free text) → `keyImpurities` rows; legacy keys with spaces (`Recovered gallium mass (g)`, `Recovery Yield (%)`, `Assay Method`) → camelCase (`recoveredGaG`, `recoveryYieldPct`, `assayMethod`); `custodySealId`, `dispatchDate`, `dispatchNote` and `recipientOrg` move from the run to each sample.

Discarded: the legacy `dpp` block (shared GTIN `09506000134376`, `lotDefault: GA-SECONDARY`, `lotInputKey: lotNumber`, `serialInputKey: waferLotId`, `serialStrategy: process_id_hex`, `ownerName`) in favor of one Passport scheme per stream; the prose `inputKey` strings; `subCategorySlug: e-waste`. No placeholder fields existed. No masked or opaque value was copied (none was found around line 461 of the export either: that region holds only enum values).

## Demo

`demo.yaml` replays one realistic run: scrap shipment `SHP-GA-0001` (organization-1) is split into three samples by organization-2 (`SR-260105-1-S1`, `-S2` dispatched to critical, `-S3` retained, each with its own Passport; the run closes because all three are dispatched). critical's recovery batch feeds S1 and S2 (498.2 g and 503.7 g), then dockweiler refines to `PB-GA-0001` (5N, lot `GA-5N-0001`), ifw grows wafer lot `WL-GA-0001` (24 of 25 released) and closing-the-loop deposits on 12 wafers. Eight Passports are issued; the retained sample S3 is not consumed downstream. Sample ids embed the run id (`SR-yymmdd-1`, the plant day of the replay clock), so the dispatch steps take them with `{entityOf: sr, kind: sample, nth: n}` instead of literals; the ids and dates below are what a replay on 2026-01-05 shows and shift with the clock.

Expected upstream trace from the MEMS deposition Passport (depth 5, one `Seen` node):

```
DR-260105-1       closing-the-loop  mems-deposition
└─ GB-GA-0001     ifw               wafers            (waferLot)
   └─ PB-GA-0001  dockweiler        refining          (secondaryGaLot)
      └─ RB-260105-1  critical      recovery          (feedIntermediate)
         ├─ SR-260105-1-S1  organization-2  sampling  (feedSamples)
         │  └─ SB-260105-1  organization-1  scrap-sorting  (receivedShipment)
         └─ SR-260105-1-S2  organization-2  sampling  (feedSamples)
            └─ SB-260105-1  (seen: same shipment, the diamond)
```

## UI evaluation

Pass 2 on a local seed (Italian chrome, demo admin of each org). Seed replay creates the demo instance (stream page, Past instances tab), the first Task form loads for the demo user, and the last Passport page renders (identity, snapshot, Inputs tree, "Used in" only when signed in as the issuing org; signed out it is absent). Every Task schema was linted statically for missing titles and unlabeled enums.

**Works.** Showcase. Six streams across six orgs. Field order was already authored here. Demo chain: foundry scrap -> sample (3 per run) -> recovery (feeds 2) -> refining -> wafer -> MEMS deposition. Deepest Passport (DR-261218-1) trace: wafer -> refined gallium -> intermediate -> two samples -> scrap batch, the scrap batch's second visit marked "già mostrato sopra". Pickers filter by declared source.

**Issues.**
- rough: scalar array items had no title so placeholders showed raw keys (`keyOperations`, `suspectedContaminants`, `majorCoElements`, photo URLs) (fixed).
- nit: multi-select options are raw lowercase keys (`alkaline-leach`, `solvent-extraction`, `arsenic`); labels need `enumNames` on the items schema, which I could not verify the SPA honors.
- nit: `producedWaferCount` has no title (appears in the authored order; looks chrome-bound, left alone).

**Platform bugs (not fixed here).**
- Platform: scalar array rows are labeled `<title>-<n>` (e.g. "URL-1"), and nested object rows in arrays still render in alphabetical order (no `order` on `items`).
- Platform: the `/my` card for an Org stream shows "nessuna esecuzione" and "0 ruoli" even with closed demo instances and roles in the Config.
- Nit: Config text is English under the Italian app chrome ("Aggiungi elemento", "Da fare"); there is no per-Config locale.

**Fixed.** Config-level items marked (fixed) above, as fixups of this family's convert commit.

