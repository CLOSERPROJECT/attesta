# Conversion: ctl-test (legacy c15b)

## Source

Legacy Stream `6a29581b6f12c95446e6c15b`, "TEST CTL" (closing-the-loop only). Four legacy steps (Collection, Dismantling, Shipment, Recycling), each with one substep carrying a single `placeholder` field. Roles `ctloperations` and `operator`. The legacy digest calls this a pure test skeleton; it is converted per the coordinator's assignment.

## Segments

| Org | Stream key | Legacy steps | Anchor kind | Inputs from | Passport |
| --- | --- | --- | --- | --- | --- |
| closing-the-loop | ctl-test | 1 to 4 (one substep each) | batch | none (single stream) | lock Task `lock` on `batch` |

The instance unit does not change across the four legacy steps (one batch through collection, dismantling, shipment and recycling), so the chain keeps one stream. The four steps are four Tasks of one Job (`batch`), not four Jobs, because they share one anchor and need no `each`.

GTIN: `09506000011011` (chain 011, stream 01).

## Orgs

closing-the-loop | Closing the loop

## Hard calls

1. **Placeholders replaced by minimal typed fields.** Each legacy substep held only a `placeholder`. Each Task now records a minimal typed fact so the batch Passport has something to show: collection (batch ID, date, collected kg), dismantling (dismantled kg), shipment (shipment reference, date), recycling (recycled kg).
2. **Fractions as one total.** "Enter different fractions" becomes a single `dismantledKg` number. Per-fraction rows would need a child entity and `mintMany` over an array, which the transform surface does not do without a count.
3. **Shipment hand-off explicit.** `shipmentRef` is a required reference instead of free text, so a later stream could bind to it.
4. **Anchor id from the collection form.** `batchId` is the mint id, set on the first Task.
5. **No category.** The legacy export has no `categorySlug` or `subCategorySlug`.
6. **Roles.** Legacy CSS-variable colours mapped to platform palettes: `ctloperations` to `fuchsia`, `operator` to `amber`.

## Reuse

None.

## Dropped or stubbed fields

- `placeholder` in all four legacy substeps: dropped.
- Legacy DPP block (`enabled: false`): replaced by a Passport on the batch, so the stream issues one.

## Demo

`demo.yaml` takes batch `CTL-T-001` (640 kg collected, 598 kg dismantled, 551 kg recycled) through all four Tasks and issues one `batch` Passport. No upstream:

    closing-the-loop/ctl-test  CTL-T-001

## UI evaluation

Pass 2 on a local seed (Italian chrome, demo admin of each org). Seed replay creates the demo instance (stream page, Past instances tab), the first Task form loads for the demo user, and the last Passport page renders (identity, snapshot, Inputs tree, "Used in" only when signed in as the issuing org; signed out it is absent). Every Task schema was linted statically for missing titles and unlabeled enums.

**Works.** Single Task chain: the Task `batch/*` forms load, demo batch CTL-T-001 and its Passport render, no upstream so the Inputs tree is empty.

**Issues.**
- rough: field order was alphabetical (fixed, order on 1 Task).

**Platform bugs (not fixed here).**
- Platform: property order is not preserved from the Config; every Task needs an explicit `ui:options.order` (this family now has it). A default of authored order would remove the footgun.
- Platform: the `/my` card for an Org stream shows "nessuna esecuzione" and "0 ruoli" even with closed demo instances and roles in the Config.
- Nit: Config text is English under the Italian app chrome ("Aggiungi elemento", "Da fare"); there is no per-Config locale.

**Fixed.** Config-level items marked (fixed) above, as fixups of this family's convert commit.

