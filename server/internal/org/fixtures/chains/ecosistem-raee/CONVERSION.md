# Chain 019 `ecosistem-raee`

## Source

Legacy Formata Stream `6ab12febae92a46e52014216`, "Ecosistem - Trattamento RAEE gate-to-gate v0.2" (Italian, six steps, all owned by org `ecosistem`, category `recycling-and-recovery` / `power-electronics`). The legacy `dpp` block was disabled (`enabled: false`, empty GTIN, `serialStrategy: process_id_hex`). Its `productName` "Ecosistem RAEE treatment output" is reused for the output-batch Passport, which is the unit it described. Everything else in that block is discarded.

## Segments

The legacy Stream is single-org, so it splits only where the instance unit changes: inbound load, then treatment campaign, then output batch.

| Org | Stream key | Legacy steps | Anchor kind | Inputs from | Passport (GTIN) |
| --- | --- | --- | --- | --- | --- |
| ecosistem | `ecosistem-raee-intake` | 1.1, 1.2, 1.3, 2.1, 2.2 | `inboundLoad` (children `incomingBatch`, `sortedBatch`) | none (municipal collection centres are not orgs) | Carico RAEE accettato (`09506000019017`) |
| ecosistem | `ecosistem-raee-treatment` | 3.1, 3.2, 3.3, 4.1, 4.2, campaign half of 6.3 | `treatmentCampaign` (children `campaignInput`, `removedFraction`, `campaignOutput`) | `ecosistem/ecosistem-raee-intake/inboundLoad`, many, on `campaignInput.load` (one allocation row per load, with sorted batch ids and kg) | Campagna di trattamento RAEE (`09506000019024`) |
| ecosistem | `ecosistem-raee-output` | 5.1, 5.2, 6.1, 6.2, shipment half of 6.3 | `outputBatch` (child `shipment`) | `ecosistem/ecosistem-raee-treatment/treatmentCampaign`, one, `min: 1`, on `outputBatch.campaign` | Ecosistem RAEE treatment output (`09506000019031`) |

Chain tree (upstream to downstream):

```
ecosistem-raee-intake / inboundLoad   (one Passport per inbound load)
  └─ many loads, kg per load ─► ecosistem-raee-treatment / treatmentCampaign   (one Passport per campaign)
       └─ one campaign per batch ─► ecosistem-raee-output / outputBatch   (one Passport per output batch; leaves the gate)
```

The output Passport names its campaign through `$inputs`, and reads the campaign's frozen snapshot for the batch's EER, HP and End-of-Waste classification and the source load ids. Nothing downstream of the gate is wired: destinations are free-text company names, and no other converted stream shares a key with them (the digest's possible Ecosistem → Feragame link has no shared identifier).

## Orgs

| slug | display name |
| --- | --- |
| ecosistem | Ecosistem |

## Hard calls

| # | Decision | Options weighed | Why |
| --- | --- | --- | --- |
| 1 | Three streams: intake (load), treatment (campaign), output (output batch) | One stream with six Jobs (the digest's suggestion); two streams (load, then campaign with outputs as children); four (a separate sorting or shipment stream) | The instance unit changes twice: a campaign merges several loads, and each output batch is released, shipped and passported on its own. The legacy `dpp` described treatment outputs, so the output batch has to be a Passport subject. Sorting and shipments do not change the unit. |
| 2 | Sorting (step 2) stays in the intake stream: sorted batches are children of their load | A separate sorting stream fed by load Passports | Legacy split and merge happen inside one load's instance (`parentIncomingBatchIds` names that load's incoming batches). A campaign can still combine sorted batches from several loads through its allocation rows. Cross-load merges before treatment are not modelled. |
| 3 | Legacy 6.3 (campaign closure) is split. The campaign attestation (date, all outputs accounted for, approval, responsible person, open deviations) closes the treatment stream before its Lock. "All shipments documented" becomes a per-batch seal in the output stream, set by the gate-out documents Task and required by the output Lock | Keep 6.3 at the end of the output stream; add a fourth "campaign closure" stream that takes every output-batch Passport back | Output batches can only bind an issued campaign Passport. A campaign step that waits for every shipment would therefore need a second campaign stream, which is too heavy for one attestation. |
| 4 | Load Passports are bound on allocation rows (`campaignInput.load`, inputFields `inputLoads[].load`), and `dpp.inputs` gathers them (Example D) | Example B: a `treatmentCampaign.loads` list plus allocation rows that repeat each load | It avoids picking every load twice. `min` is covered by `minItems: 1` and by a Lock `readyWhen` that needs at least one allocation row, because `dpp.inputsMin` does not exist. Revisit if the platform enforces `min` only for default inputs and a missing load must block issue server-side. |
| 5 | The output stream re-keys batch id, material and kg when it registers a batch. Classification is not re-keyed: the Passport snapshot reads it from the frozen campaign snapshot (`$inputs[field="campaign"][0].snapshot.outputs[id = $subjectId]`) | Re-key every 4.1 field; keep outputs only as campaign children (no per-batch Passport) | H6 keeps `$inputs` out of forms and transforms, so a form cannot list the campaign's output rows. Kg is re-keyed on purpose (a release re-weighs). Risk: a mistyped batch id leaves EER, HP and EoW empty on the Passport. Revisit once forms can read a bound Passport. |
| 6 | Mass balance totals (input, waste output, product output, variance kg and %) are computed from the Domain. The operator enters losses, tolerance, verdict and notes. `PASS` is rejected (`$error`) when the absolute variance % exceeds the tolerance | Keep the eight legacy manual numbers | The figures already exist on entities, and typing them again invites mismatches. Removed depollution fractions are shown but not counted as outputs, because legacy 3.2 rows also name the waste batch they become, which would count them twice. |
| 7 | Enrichments: EER codes as enums with Italian labels (legacy list kept), plus a `NN NN NN[*]` pattern for "other" and output EER codes; RAEE groups R1–R5 as a catalog with DM 185/2007 labels (drives the "Accettato by raggruppamento" measure); R/D operation codes as a closed enum (2008/98/EC Annexes I–II) for the authorized operation and the destination operation; dates as `format: date`; arrival time with an `hh:mm` pattern; masses as numbers (they already were); transform rules: WASTE output ⇒ EER required, PRODUCT ⇒ qualification basis required, RELEASED ⇒ approved classification, shipped kg ≤ batch kg; campaign total input = sum of allocation kg | Free text as in the legacy form | Closed regulatory lists are what Passports and measures read. The rules mirror the legacy field descriptions ("Compilare solo se … PRODUCT"). They compare fields with each other or with the Domain, which the server's check of each value against the form schema cannot do, so a breach would otherwise reach a Passport. |
| 8 | Scrub-flagged values are not copied. Role slugs `resp…` become `responsabileaccettazione` and `responsabileambientale` (display names kept). Field `dest…` becomes `destinationPermitReference` | Keep them (the hits are identifiers, not secrets) | The run rule says masked values are never copied. Renaming costs nothing before seed. |
| 9 | Classification review (2.2), output release (5.1) and campaign closure are `submit: many` with `doneWhen` on the positive decision | `submit: once` as in the legacy | A "not approved", `ON_HOLD` or not-yet-approved decision must be re-decidable after corrective action. A rejected load (2.1) or batch (5.1), and a campaign whose mass balance is `FAIL`, close without a Passport (`onSubmit.close`), with the reason taken from that Task's notes field. The intake and compliance evidence Tasks stand before the deciding Task, so the evidence can be uploaded before a rejection. A rejected load with accepted batches is refused (`$error`). |
| 10 | Personal data stays off Passports: vehicle reference, carriers, reviewers and responsible persons are facts only. `publicPassportRequired` is recorded but not enforced | Copy every fact into snapshots | The legacy form warns against personal data in the public view. The platform makes every Passport public by link, so the flag cannot make one private. |
| 11 | Shipment entity ids are numbered per batch (`<batch>-S<n>`). The legacy `shipmentId` is kept as `shipmentReference`. `outputBatchIds` and the per-shipment `legalStatus` are dropped | Mint shipments with the legacy id | One legacy shipment carries several batches, so the same id would collide across batch instances. The batch is implicit, and its confirmed legal status is the shipment's. |

## Reuse

None. `ecosistem` appears in no other legacy Stream. Chain 018 (`raee-temp`, 7c8f) shares the RAEE R1–R5/EER vocabulary but belongs to another family. The two `raeeGroups` lists, the `legalStatuses` catalog and the R/D code list are candidates for shared Config fragments if the platform gains them.

## Dropped or stubbed fields

File fields (`type: string, format: file`, arrays for lists), under their legacy names:

- 1.3 `weighingTickets`, `transportDocuments`, `intakePhotos`.
- 3.3 `treatmentReport` (single file), `treatmentPhotos`, `equipmentLogs`.
- 5.2 `laboratoryReports`, `classificationDocuments`, `endOfWasteDeclarations`, `authorizationExtracts`.
- 6.2 `firDocuments`, `deliveryNotes`, `outboundWeighingTickets`, `otherDocuments`.

Re-keyed instance ids are dropped (the Job instance carries them): `inboundLoadId` in 1.2, `treatmentCampaignId` in 3.2, 4.1, 4.2 and 6.3, and `outputBatchId` inside 5.1 `outputDecisions` (5.1 is now one decision per batch instance, not an array).

Replaced or moved:

- 3.1 `inputBatchIds` (free strings) → `inputLoads[]` rows with `load` (load Passport, the chain input), `sortedBatchIds` and `weightKg`. `totalInputWeightKg` is computed from them.
- 4.2 `totalInputKg`, `totalWasteOutputKg`, `totalProductOutputKg`, `balanceVarianceKg`, `balanceVariancePct` are computed, not entered (hard call 6).
- 2.2 `approved` → `classificationApproved`; 5.1 `notes` → `releaseNotes`; 5.2 `evidenceNotes` → `complianceEvidenceNotes`.
- 6.1 `shipmentId` → `shipmentReference`. `outputBatchIds` and `legalStatus` are dropped, and `destinationAuthorizationReference` is renamed (hard calls 8, 11).
- 6.3 `allOutputsAccountedFor`, `closureApproved`, `responsiblePerson`, `closureDate`, `unresolvedDeviations` and `closureNotes` → treatment `close` Task. `allShipmentsDocumented` → output `shipmentsDocumented` seal (hard call 3).
- 4.1 `outputs[]` stay on the campaign (`campaignOutput`). The output stream re-keys only id, material, kg and storage unit (hard call 5).

## UI evaluation

Pass 2 on a local seed (Italian chrome, demo admin of each org). Seed replay creates the demo instance (stream page, Past instances tab), the first Task form loads for the demo user, and the last Passport page renders (identity, snapshot, Inputs tree, "Used in" only when signed in as the issuing org; signed out it is absent). Every Task schema was linted statically for missing titles and unlabeled enums.

**Works.** Showcase. Intake, treatment and output streams. Verified in the SPA: treatment instance CT-2026-018 shows Task recaps and the Passport panel (inputs: two inbound loads; used in: output batch); the Passport picker lists both accepted load Passports from the declared source with "Usato in" counts, selected value shows an "Apri Passaporto" link and drafts autosave ("Bozza"). Fresh-instance create path works: CT-TEST-1 (treatment, first Task committed, depollution opens) and CAR-TEST-1 (intake; rejecting the load then left it open, which `onSubmit.close` now ends). Output Passport OUT-018-1 carries EER code (19 12 02), legal status, End-of-Waste basis and declaration, campaign operation code R4 and source loads, taken from the campaign snapshot; inputs tree is output -> campaign -> two loads. No HP codes appear because both demo output batches are non-hazardous (the demo does not exercise HP).

**Issues.**
- rough: field order alphabetical (fixed, 14 Tasks); URL and id array items untitled (placeholders such as "Inserisci sortedBatchIds…") (fixed).
- nit: both load Passports share the name "Carico RAEE accettato" and the instance panel lists them without ids; the id only shows in the picker and on the Passport page.
- nit: demo snapshot dates precede issue date (closureDate 2026-11-19, issued 2026-12-18).
- nit: output Passport name is English ("Ecosistem RAEE treatment output") in an Italian chain.

**Platform bugs (not fixed here).**
- Platform: scalar array rows are labeled `<title>-<n>` (e.g. "URL-1").

**Fixed.** Config-level items marked (fixed) above, as fixups of this family's convert commit.

## Demo

`demo.yaml` issues five Passports and rejects a third load (CAR-2026-0419) at acceptance, after its evidence notes. Two inbound loads are accepted, sorted, approved and locked (CAR-2026-0412: 3,200 kg accepted of 3,300 declared; CAR-2026-0415: 2,200 kg). Campaign CT-2026-018 takes both on allocation rows with their sorted batch ids and kg (5,400 kg in), registers a product output (3,000 kg, End of Waste, EER 19 12 02) and a waste output (1,900 kg, EER 19 12 04), records 450 kg of losses (variance 50 kg, 0.93 %, tolerance 2 %, verdict PASS) and locks. Output batch OUT-018-1 takes the campaign Passport, is released as a product and shipped (2,990 kg), then locks. Its Passport reads EER, HP and End-of-Waste basis from the frozen campaign snapshot.

Expected upstream trace from the OUT-018-1 Passport:

```
ecosistem-raee-output / outputBatch OUT-018-1
  └─ ecosistem-raee-treatment / treatmentCampaign CT-2026-018
       ├─ ecosistem-raee-intake / inboundLoad CAR-2026-0412
       └─ ecosistem-raee-intake / inboundLoad CAR-2026-0415
```

Depth 3, fan-in 2 at the campaign.
