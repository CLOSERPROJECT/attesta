# Chain 020 `feragame-pv`: Feragame PVP v0.2

## Source

Legacy Formata Stream `6acd01f61102c6b04c6d018a` ("Feragame PVP - v0.2", Italian, 8 steps, 16 substeps, org `feragame`, DPP enabled, 3 active instances in the 2026-11-19 export; pilot data, not migrated). Comparison with master: `.scratch/passport-chains-run/research/feragame-018a-vs-master.md`.

Legacy steps 1–2 (intake, pallet weighing, reconciliation) are already covered by master's `feragame/pv-recovery` (`server/internal/org/fixtures/feragame-config.yaml`, Passport subject = lot), which this chain does not edit. Steps 3–8 become two new Org streams of `feragame`.

## Orgs

| slug | display name |
| --- | --- |
| feragame | Feragame |

## Segments

| Org | Stream key | File | Legacy steps | Anchor kind (id) | Inputs from | Passport |
| --- | --- | --- | --- | --- | --- | --- |
| feragame | `pv-recovery` (existing, unchanged) | `../../feragame-config.yaml` | 1, 2 (+ lot→container genealogy of 4.2/5.1) | `lot` | none | GTIN 09506000134352, kind `lot` |
| feragame | `pv-campaign` | `feragame--pv-campaign.yaml` | 3.1, 3.2, 4.1, 4.2, 4.3, 7.1, 7.2, 8.2 | `campaign` (`CT-yymmdd-n`) | `feragame/pv-recovery/lot` | GTIN 09506000020013, kind `campaign` |
| feragame | `pv-output` | `feragame--pv-output.yaml` | 5.1, 5.2, 6.1, 6.2, 8.1 (+ source contributions of 8.1) | `outputBatch` (`LO-yymmdd-n`) | `feragame/pv-recovery/lot`, `feragame/pv-campaign/campaign` | GTIN 09506000020020, kind `outputBatch` |

### Chain tree

```
feragame/pv-output/outputBatch                 (product or waste batch in one UDC; consumed by downstream orgs)
├── sourceCampaigns ← feragame/pv-campaign/campaign      (one per campaign that fed the UDC; kg per row: campaignContribution.contributionKg)
│   └── lots ← feragame/pv-recovery/lot                  (kg per row: allocation.netKg, pallet ids per row)
└── sourceLots ← feragame/pv-recovery/lot                (kg per row: lotShare.kg, per campaign contribution)
```

The same lot Passport appears twice under an output batch (directly and through its campaign): the tree is a DAG and the trace marks the second visit as seen.

### Inputs wiring

| Entity.field | from | many | min | Written by | Picker (`inputFields`) |
| --- | --- | --- | --- | --- | --- |
| `campaign.lots` (Passport default inputs) | `feragame/pv-recovery/lot` | yes | 1 | `campaign/open` transform: distinct `allocations[].lot` | none (no form property) |
| `allocation.lot` | `feragame/pv-recovery/lot` | no | 1 | `campaign/open` mintMany, one row per allocation, with `netKg` and `palletIds` | `allocations[].lot` |
| `outputBatch.sourceCampaigns` (Passport default inputs) | `feragame/pv-campaign/campaign` | yes | 1 | `outputBatch/contribute` transform: appends the row's campaign, distinct | none |
| `outputBatch.sourceLots` (Passport default inputs) | `feragame/pv-recovery/lot` | yes | 1 | `outputBatch/contribute` transform: appends `lotShares[].lot`, distinct | none |
| `campaignContribution.campaign` | `feragame/pv-campaign/campaign` | no | 1 | `outputBatch/contribute` mint, with initial/final UDC weighings and `contributionKg` | `campaign` |
| `lotShare.lot` | `feragame/pv-recovery/lot` | no | 1 | `outputBatch/contribute` mintMany, with `kg` | `lotShares[].lot` |

Snapshots read upstream facts through `$inputs`: the campaign Passport lists each lot's client and net weight from the lot Passport snapshot (`snapshot.lot.client`, `snapshot.lot.netWeight`) beside the allocated kg; the output Passport lists source campaigns (line, balance result from `snapshot.campaign`) and source lots (client, FIR) plus `sourceClients`.

## Hard calls

| # | Decision | Options weighed | Why |
| --- | --- | --- | --- |
| 1 | Stream keys `pv-campaign` and `pv-output`, not `feragame-pv-campaign` / `feragame-pv-output` as ARCHITECTURE §7.2 would give | §7.2 `<chain>-<activity>` | Coordinator decision; the keys sit beside `pv-recovery` in the same org and read as one family on `/my`. Unique per org either way. |
| 2 | Campaign and output batch ids are platform-numbered per plant day (`CT-261219-1`, `LO-261219-1`); allocations, events, contributions and lot shares are numbered under their parent (`CT-261219-1.A1`, `.F2`, `LO-261219-1.K1`, `LO-261219-1.K1.1`) | Keep the operator-typed `treatmentCampaignId`, `outputBatchId`, `inputAllocationId`, `eventId`, `outputAllocationId`, `dataSourceId` | Same idiom as master's truck/lot/container numbering, unique by construction, and it removes the `treatmentCampaignId` that legacy asked again in all 11 substeps from 3.1 on. Revisit if the plant prints campaign or UDC lot labels before the instance exists (then mint from a form id, as in ARCHITECTURE Example A). |
| 3 | Inputs at two levels: rows carry each Passport with its quantity (`allocation.lot` + `netKg`, `lotShare.lot` + `kg`, `campaignContribution.campaign` + `contributionKg`); the anchor's list (`campaign.lots`, `outputBatch.sourceLots`, `outputBatch.sourceCampaigns`) is collected from the rows by the same transform | Example B as written (a separate `lots` picker beside the allocation rows); `dpp.inputs` expr over the rows | The operator picks each Passport once, and the Passport's default inputs keep the platform `min: 1` check. The anchor lists have no picker; Commit re-validates them because they change. |
| 4 | Every UDC contribution in `pv-output` names an issued campaign Passport (`min: 1`), so a campaign must be closed and issued before its contributions are recorded | Campaign optional (`min: 0`); free-text campaign id | Legacy ran 5–6 before 7–8.2 inside one instance; isolated streams cannot do that, and a product Passport without its campaign would break the genealogy. Consequence: the campaign close checklist (`allUdcContributionsAccountedFor`) and the mass-balance product/waste kg are operator attestations, not cross-checked against `pv-output`. Revisit if output Passports must be issued before the campaign closes. |
| 5 | A Passport for every released output batch, waste or product; Passport `lot` = `productBatchId` for products, else the batch id | Only PRODUCT batches with `publicDppRequired` (legacy) | Downstream orgs take waste fractions too (as waste, with EER code); legal status is on the Passport. `publicDppRequired` is dropped. |
| 6 | Event logs (3.2 data sources, 4.1 feeding, 4.2 logistics, 4.3 line control) become `submit: many` Tasks that mint one entity per event, open until the mass balance is recorded (`doneWhen: balanceResult` set) | Keep one once-only form with an event array per log | Events are logged as they happen, by different roles, and the recap shows the running log. `operatorName` is dropped: the Commit records who. |
| 7 | Mass balance: accounted total, variance (kg, %), product yield and yield-target are computed on Commit and previewed live in chrome; input kg is prefilled from the feeding events; aspiration-dust subsets are bounded by product/waste totals (Ajv `$data` + Commit `$error`). The operator still picks `balanceResult` | Typed as in legacy | Removes five derived numbers the operator had to compute by hand; the result stays a judgment. |
| 8 | Approval booleans that only restate the Commit are dropped (`closureApproved`, `genealogyApproved`, `approvedForPublication`); booleans whose "no" is an outcome are kept as recorded facts and shown on the Passport, never gating (`massBalanceApproved`, `productYieldApproved`, `allContributionsAccountedFor`, the close checklist) | Keep all as gates (a "no" would stall a once-only Task forever) | Matches the authoring rule that confirm beats are the Commit itself. |
| 9 | `materialFraction` uses master's `pv-recovery` `materials` catalog (same keys, labels, colors); `OTHER` and `otherMaterialFraction` are dropped | Keep the legacy English enum | One material vocabulary along the chain (lot containers and output batches). Mapping: GLASS_FINE_FRACTION→`polvereDiVetro`, GLASS_GRANULATE→`granellaDiVetro`/`granellaDiVetro2`, SILICON_RICH_FINE_FRACTION→`polvereDiSilicio`, PLASTIC→`plastica`, ALUMINIUM→`alluminio`, ASPIRATION_DUST→`polvereDiAspirazione`, OVERSIZE_RESIDUE→`sopravaglio`; `vetroGrosso`, `cavi` new to this flow. Revisit if the plant needs free-form fractions. |
| 10 | Material, extraction station, UDC id, volume and tare are facts of the output batch (one per UDC fill), not of each contribution row | Per row, as legacy 5.1 | A UDC holds one fraction from one station; repeating them per campaign invited inconsistent rows. |
| 11 | Qualification (6.1) is `submit: many` so an on-hold batch can be qualified again; `released` seals it, `rejected` is terminal and leaves the instance open with no Passport. Waste/product fields are conditional (`dependencies.oneOf`), mirrored by a Commit `$error`; `productQualificationBasis` sits in a branch, so it carries an authored enum duplicating the `qualificationBases` catalog | Once-only qualify; flat optional fields | Legacy had RELEASED/ON_HOLD/REJECTED; enumCatalogs only reaches top-level properties. Re-qualifying from product to waste leaves stale product facts (patch cannot unset). |
| 12 | Date-time fields are text with pattern `AAAA-MM-GG hh:mm`; date-only fields use `format: date` with `$today` default | `format: date-time`; date only | `/app` has no date-time widget, and the times matter for campaigns, events and UDC weighings. |
| 13 | Legacy role slugs kept (5 of 6; `operatorepesaeaccettazione` belongs to steps 1–2, which master models with `administration`/`logistic`/`line`); `operatorealimentazione` palette rose→pink so it differs from `operatorelogistico` | Map onto master's 3 roles | Feeding, line control, production manager and quality are distinct responsibilities with their own Tasks. The `feragame` org ends up with 8 roles. |
| 14 | GTINs 09506000020013 (`pv-campaign`) and 09506000020020 (`pv-output`); legacy `dpp` block discarded (GTIN `00000000000000` placeholder, `lotDefault: feragame-pv-pilot`, dead `lotInputKey: treatmentCampaignId`, `serialStrategy: process_id_hex`, product name/description) | — | ARCHITECTURE §7.2. |
| 15 | Pallet ids in allocations and feeding events stay free text | Pick from the upstream lot's pallets | Pallets live in `pv-recovery`'s Domain, and `$inputs` is not bound in forms (A1 H6); the upstream lot Passport snapshot already lists its pallets. |
| 16 | Per-lot kg shares are not forced to sum to the contribution delta; the genealogy Task's chrome shows both sums and warns on a difference | Commit `$error` on mismatch | Q2: quantities are recorded, not enforced; rounding at the scale makes an exact rule brittle. |

## Reuse

No segment of this family exists elsewhere. `pv-recovery` is reused as the upstream node unchanged. Reused from master's Feragame fixture: the `materials` catalog, Italian plant copy, numbering idioms (`$yymmdd`, per-parent suffixes like pallet `<lot>.<n>`), the `Verifica dati ed emetti DPP` lock title, `dataReport`-shaped snapshots with `rows` (so the Lock preview renders), A+B numeric bounds, and the safe-sum and `$append([], …)` JSONata idioms.

## Dropped or stubbed fields

Files (URL stubs, `type: string, format: uri`, arrays for lists):

- 3.2 `dataSources[].csvFiles` → `dataSource.csvFileUrls`
- 4.3 `lineEvidence` (substep-level list) → `lineEvent.evidenceUrls` (per event)
- 6.2 `laboratoryReports`, `conformityDeclarations`, `productSpecifications`, `wasteClassificationDocuments`, `authorizationExtracts` → `outputBatch.*Urls` (per batch, not per campaign)

Dropped or replaced:

- Every substep: repeated `treatmentCampaignId` (the instance is the campaign); `outputBatchId`/`udcId`/`materialFraction` repeated in 6.1 and 8.1 (anchor facts).
- 3.1: `treatmentCampaignId`, `inputAllocationId` (numbered ids); `inboundLoadId` → `allocation.lot` Passport input; `totalAllocatedInputKg` → computed `totalInputKg`; `campaignStartDateTime` → `startedAt`; `campaignNotes` → `notes`.
- 3.2: `dataSourceId` (numbered); `exportedAt`, `intervalStart`, `intervalEnd` kept as text date-times.
- 4.1: `eventId` (numbered), `operatorName` (Commit author), `destinationMachine` → `machine`, `fedWeightKg` → `fedKg`, `eventDateTime` → `eventAt`.
- 4.2: `eventId` (numbered), `physicalUnitId` → `unitId`, `measuredGrossWeightKg`/`tareWeightKg`/`measuredNetWeightKg` → `grossKg`/`tareKg`/`netKg`.
- 4.3: `eventId` (numbered), `recoveredMaterialKg` → `recoveredKg`.
- 5.1: `outputAllocationId` (numbered); `treatmentCampaignId` → `campaignContribution.campaign` Passport input; `currentSourceLoadIds` → `lotShares[].lot` Passport inputs with per-lot kg; `priorSourceLoadIds` dropped (the batch's earlier contributions already name them); `campaignContributionKg` → computed `contributionKg`; `measurementStartDateTime`/`EndDateTime` → `measuredFrom`/`measuredTo`; `udcStatusAfterAllocation` → `udcStatusAfter` (drives `contribute`'s doneWhen); `otherMaterialFraction` and the `OTHER` fraction dropped (hard call 9).
- 5.2: `reviewedOutputBatchIds` (the instance is the batch), `genealogyApproved` (the Commit); added `reviewedOn` date.
- 6.1: `outputQualifications[]` array → one qualification per batch; `confirmedLegalStatus` → `legalStatus`; `publicDppRequired` (hard call 5); `reviewer` → `qualificationReviewer`; `wasteEerCode` → `wasteCode` (pattern `NN NN NN*`).
- 7.1: `totalNetPanelInputKg` → `inputKg`; `totalProductContributionKg`/`totalWasteContributionKg`/`documentedProcessLossKg` → `productKg`/`wasteKg`/`processLossKg`; `totalAccountedKg`, `massBalanceVarianceKg`, `massBalanceVariancePct`, `productYieldPct`, `productYieldTargetMet` computed; `acceptedMassBalanceTolerancePct` → `tolerancePct`; `expectedProductYieldPct` → `expectedYieldPct`.
- 8.1: `productPassportCandidates[]` array → one candidate per batch; `approvedForPublication` (the lock Commit); `netProductWeightKg` → `netKg` (prefilled from the last UDC weighing); `sourceContributions[]` → the `contribute` rows; `productSpecificationReference` (asked once in 6.1).
- 8.2: `closureApproved` (the Commit); `campaignEndDateTime` → `endedAt`.
- Legacy `dpp` block (hard call 14).

## `pv-recovery` gaps for legacy steps 1–2 (follow-up, not this stack)

Legacy fields `pv-recovery` does not record, as of base `e05e4042`:

- 1.1: `carrierName`, `vehicleReference`, `weighingTicketReference`; `eerCode` choice `16 02 13*` and `OTHER` with `otherEerCode` (`pv-recovery` pins `160214`); `printedLabelId` (labels are generated, the printed id is not stored); `arrivalDate`/`arrivalTime` (only implicit in Commit time and the truck id); explicit `truckTareWeightKg` and `netLoadWeightKg` (`pv-recovery` derives each lot's net from successive truck weighings).
- 1.2: `firDocuments`, `weighingTickets`, `intakeLabelPhotos` (files), `evidenceNotes`.
- 2.1: `paperWorkSheetReference`; per pallet `palletLabelReference`, `scaleId`, `storageLocation`, `weighingDateTime`, `notes`, and the stored gross vs net split (`pv-recovery` stores one weight with the tare resolved from a catalog).
- 2.2: stored reconciliation facts `totalNetPalletWeightKg`, `varianceKg`, `variancePct`, `acceptedTolerancePct`, `reconciliationResult` (PASS / REVIEW_REQUIRED / FAIL), `discrepancyReason`, `approvedBy` (`weightCheck` shows truck net vs Σ lot nets as chrome only and stores nothing but the seal), and a reviewer role (`responsabileproduzione`).

Covered differently, no gap: `customerName` (client catalog), `dailyCustomerSequence` (numbered `clientProgressive`), `inboundLoadId` (numbered lot id), `palletCount`, `firReference` (`numeroFir`), `intakeNotes` (`notes`), pallet tare and panel count.

## Validation (pass 1)

Both files are valid YAML. With `inputs` and `inputFields` stripped they parse with `ParseFeragameConfigFixture` and pass `ValidateOrgConfig`. A throwaway Commit-path test (memory stores, fake Digital Link paths in the input fields) also ran one instance of each stream end to end: every Task's form bundle builds (enumCatalogs, chrome, initialData), every transform commits, both Passports issue with the expected identity and snapshot, and both instances close on lock. The `productName` identity is still dropped until the yaml-tag fix (A1 PR 1).

## Demo (pass 2)

`demo.yaml` replays after the Builtin Feragame staging and takes the two newest `feragame/pv-recovery/lot` Passports (`passportFrom`, `nth` 0 and 1):

- `pv-campaign`: one campaign allocating both lots (1800 kg with pallets P-01, P-02; 1200 kg with P-03), a data source, two feedings, a UDC weighing and a line check, mass balance (pass), approval, close, lock. Issues one `campaign` Passport.
- `pv-output`: one output batch (granella di vetro, UDC-17) with one campaign contribution (0 to 1500 kg) and lot shares of 900 and 600 kg for the same two lots, genealogy, product qualification (end of waste, released), evidence links, public candidate, lock. Issues one `outputBatch` Passport.

Expected upstream trace from the output Passport (lot ids vary with the staged plant days; the trace expands a node at its shallowest occurrence, so the lots are expanded as direct inputs and marked seen under the campaign):

```
feragame/pv-output/outputBatch LO-...
├── sourceCampaigns: feragame/pv-campaign/campaign CT-...
│   ├── lots: lot A (seen)
│   └── lots: lot B (seen)
├── sourceLots: lot A
└── sourceLots: lot B
```

Test changes this needed (generic, not Feragame-specific): the default one-day staging locks no lot, so `TestEmbeddedChainDemos` seeds a 5-day plan (`FeragameSeedPlan(5, ...)`); and the Feragame-only seed tests (short or wiped plant window) seed from `noDemoSet`, the embedded set without demos, since a demo that references lots fails there as documented.

## UI evaluation

Pass 2 on a local seed (Italian chrome, demo admin of each org). Seed replay creates the demo instance (stream page, Past instances tab), the first Task form loads for the demo user, and the last Passport page renders (identity, snapshot, Inputs tree, "Used in" only when signed in as the issuing org; signed out it is absent). Every Task schema was linted statically for missing titles and unlabeled enums.

**Works.** Showcase. `pv-campaign` and `pv-output` beside the Builtin `pv-recovery`. After the local workaround for the seed blocker below, the demo replays: campaign CT-261218-1 takes two lots (in=2) and output GR-261219-1 takes the campaign plus both lots (in=3); "Used in" on the lot Passports shows both the campaign and the output.

**Issues.**
- blocker (platform): `mise run services:up` / `seed` fail with `commit feragame/pv-campaign campaign/lock ... campaign.lots: must be a list of Digital Link paths`. `parsePassportInputValue` (passport_inputs.go) type-switches on `[]any`/`[]string`, but a `many` input read back from Mongo is `bson.A` (a named slice type), so the check rejects it. I worked around it locally with a reflect conversion and did not commit it.
- rough: field order alphabetical (fixed, 14 Tasks).
- rough (platform): Inputs tree of the output marks the nested lots under the campaign as "già mostrato sopra" although the direct `sourceLots` entries expand later (see report).

**Platform bugs (not fixed here).**
- Platform: the `/my` card for an Org stream shows "nessuna esecuzione" and "0 ruoli" even with closed demo instances and roles in the Config.

**Fixed.** Config-level items marked (fixed) above, as fixups of this family's convert commit.

## Integration fixes

- `feragame` added to `chains/orgs.yaml`: the set lint requires every org that owns a file under `chains/` to be listed, even though the Feragame fixture itself is Builtin.
- Tests that assumed `feragame` owns a single Org stream now accept the three feragame-pv streams (`internal/org/seed_test.go`, `cmd/server/org_my_streams_test.go`).
