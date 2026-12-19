# Chain 005: gallium-notarization

## Source

Legacy Stream `69b299c8077d885f85644b57` ("Gallium recycling notarization"), the most-used legacy Stream (14 instances, 5 DPPs issued). Three demo orgs, one step each: organization-1 (intake, 4 substeps), organization-2 (refinement, 2), organization-3 (QA + notarize, 2).

## Orgs

| slug | display name |
| --- | --- |
| organization-1 | Organization 1 |
| organization-2 | Organization 2 |
| organization-3 | Organization 3 |

These are placeholder names in the legacy deployment but real org slugs there; kept as-is. `organization-1` is also the first org in other families (other chain agents may add the same slug and display name; identical entries are expected).

## Segments

| Org | Stream key | Legacy steps | Anchor kind | Inputs from | Passport |
| --- | --- | --- | --- | --- | --- |
| organization-1 | `gallium-notarization-intake` | 1 (1.1-1.4) | `batch` (id = batchId) | none | `batch`, GTIN `09506000005010` |
| organization-2 | `gallium-notarization-refinement` | 2 (2.1-2.2) | `refinement` (numbered `RF-yymmdd-n`) | `organization-1/gallium-notarization-intake/batch` (`sourceBatch`, min 1) | `refinement`, GTIN `09506000005027` |
| organization-3 | `gallium-notarization-qa` | 3 (3.1-3.2) | `notarization` (numbered `NT-yymmdd-n`) | `organization-2/gallium-notarization-refinement/refinement` (`refinedBatch`, min 1) | `notarization`, GTIN `09506000005034` |

Chain: intake batch Passport -> refinement Passport -> notarization Passport (three orgs, depth 3). Files: `organization-1--gallium-notarization-intake.yaml`, `organization-2--gallium-notarization-refinement.yaml`, `organization-3--gallium-notarization-qa.yaml`.

## Hard calls

1. **Reordered org-1: batch ID first.** Legacy order was QA (1.1), incoming kg (1.2), batch ID (1.3), certification (1.4). The anchor Job needs the batch id at its first Task, so `register` (batch ID, supervisor) opens the instance, then `weigh` (mechanic), `qa` (chemist), `certification` (supervisor), `lock`. Roles per Task are unchanged. The legacy Stream's real instance order was whatever operators chose, since all Tasks were open; the new order is a sequential gate.
2. **Hand-offs are Passport inputs, not re-typed ids.** Legacy org-2 and org-3 never captured `batchId`; the DPP `lotInputKey: batchId` only resolved in step 1. Now org-2 picks the org-1 batch Passport (`sourceBatch`), org-3 picks the org-2 refinement Passport (`refinedBatch`). Each downstream Passport's `lot` is the original `batchId` read through `$inputs` (org-2 `$inputs[0].lot`; org-3 takes org-2's lot, which is the same batch id), so the lot is stable along the chain while serials are each stream's own subject id. Cardinality is one-to-one (`many: false`) as in the legacy flow; per-input quantities are not needed.
3. **Anchor ids for org-2 and org-3 are platform-numbered** (`number` with `$day` bucket), not typed. The legacy streams had no id for these steps; the only business id (`batchId`) is carried through the input and the Passport `lot`.
4. **QA form enriched** (same form at 1.1 and 3.1): enums via catalogs (`qaResults`, `riskBands`, `testMethods`; legacy `conditional_pass` / `icp_ms` / `wet_chemistry` / `visual_only` are camelCased to `conditionalPass` / `icpMs` / `wetChemistry` / `visualOnly`, no `_` in keys); `purityScore` stays `number` 0-100 and `confidenceLevel` `integer` 1-5 with Ajv bounds. Legacy `rangeWidget` sliders are not carried over (plain numeric inputs with bounds, see UI evaluation in pass 2). QA facts land on the anchor entity as `qa*` facts and are echoed in the Passport snapshot. The generic "Record formata" Task title becomes "Incoming QA record".
5. **`purityPct` bounded to 0-100.** Legacy was an unbounded number.
6. **`finalHash` kept as required free text** (legacy 3.2). The platform now freezes a digest of every Passport (and of its inputs) itself; `finalHash` is the human-entered notarization reference and could be retired or validated once the platform digest is exposed to forms (not available: `$inputs` is bound only in `dpp` expressions).
7. **Passport per segment**: the legacy single DPP (GTIN `09506000134352`, productName "Recycled Gallium Batch") becomes the terminal Passport of org-3 (same productName and description), with three-stage provenance via inputs. Org-1 and org-2 issue intermediate Passports ("Incoming gallium batch", "Refined gallium"). `serialStrategy` (empty) and `lotDefault` (empty) dropped.
8. **Cross-stage consistency not enforced.** Org-2's `refinedKg` is not compared with org-1's `incomingKg` (the upstream snapshot is readable only in `dpp` expressions, not in forms or `readyWhen`). The Passport snapshot shows both so a reader can check.

## Reuse

None across chains. The QA form and catalogs are duplicated in the org-1 and org-3 Configs (different orgs, different roles, separate Configs by design).

## Dropped or stubbed fields

| Legacy field | Treatment |
| --- | --- |
| `evidenceFile` (1.1 and 3.1; `string`, `format: data-url`, `fileField`) | `evidenceUrl`: `string`, `format: uri`, titled "Evidence file (link)" |
| `Certification` (1.4, file, no type) | `certificationUrl`: `string`, `format: uri` |
| `rangeWidget` on `confidenceLevel` / `purityScore` | dropped; default number input |
| `ui:options.help` text on QA fields | dropped (no help texts mapped) |
| `ui:options.order` | kept as `ui:options.order` |
| `batchId` (1.3) as free field | now the entity id; also stored as fact `batchId` |
| `subCategorySlug: e-waste` | dropped, not in `server/config/categories.yaml` |
| DPP `ownerName`, `lotDefault`, `serialInputKey`, `serialStrategy` | dropped (no Org equivalent) |

## Demo

`demo.yaml` runs batch `GA-2026-014` (85.2 kg incoming) through the three orgs and issues three Passports, each picking the one before it. Expected trace from the last Passport (depth 3, no fan-in, the chain is one-to-one):

    organization-3/gallium-notarization-qa  NT-... (notarization)
      organization-2/gallium-notarization-refinement  RF-... (refinement)
        organization-1/gallium-notarization-intake  GA-2026-014 (batch)

## UI evaluation

Pass 2 on a local seed (Italian chrome, demo admin of each org). Seed replay creates the demo instance (stream page, Past instances tab), the first Task form loads for the demo user, and the last Passport page renders (identity, snapshot, Inputs tree, "Used in" only when signed in as the issuing org; signed out it is absent). Every Task schema was linted statically for missing titles and unlabeled enums.

**Works.** Three streams (intake, refinement, QA) across organization-1/2/3. Demo Passports chain GA-2026-014 intake -> refinement -> QA; each upstream shows the downstream under "Used in" for its issuing org only. First forms load; QA catalogs render labeled.

**Issues.**
- nit: plain numeric inputs for purity/confidence as documented; no slider.

**Platform bugs (not fixed here).**
- Platform: the `/my` card for an Org stream shows "nessuna esecuzione" and "0 ruoli" even with closed demo instances and roles in the Config.
- Nit: Config text is English under the Italian app chrome ("Aggiungi elemento", "Da fare"); there is no per-Config locale.

**Fixed.** Config-level items marked (fixed) above, as fixups of this family's convert commit.

