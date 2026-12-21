# Chain 004 `indium-v2-warehouse`

## Source

Legacy Stream `6a2bf7f36f12c95446e6c174` ("Indium stream v2", 7 steps, 0 instances). Steps 1-6 are byte-identical to chain 003's source (`c161`); step 7 is a second visit by `critical`.

## Segments

| Org | Stream key | Legacy steps | Anchor kind | Inputs from | Passport (GTIN) |
| --- | --- | --- | --- | --- | --- |
| closing-the-loop | reused: chain 003 `indium-v2-collection` | 1 | `batch` | none | reused |
| due2lab | reused: chain 003 `indium-v2-analysis` | 2 | `sample` | collection batch | reused |
| critical | reused: chain 003 `indium-v2-recovery` | 3 | `recovery` | analysis sample | reused |
| dockweiler | reused: chain 003 `indium-v2-tmin` | 4 | `canister` | recovery | reused |
| ifw | reused: chain 003 `indium-v2-precursor` | 5 | `precursor` | tmin canisters (many) | reused |
| atlant-3d | reused: chain 003 `indium-v2-device` | 6 | `device` | precursor | reused |
| critical | `indium-v2-warehouse` | 7 (7.1) | `shipment` | `devices` (many, min 1) <- atlant-3d/indium-v2-device/device | warehouse shipment (09506000004013) |

The only new file is `critical--indium-v2-warehouse.yaml`. Chain tree: chain 003's line ending at `indium-v2-device`, then `indium-v2-warehouse`.

## Orgs

| slug | display name |
| --- | --- |
| critical | CRITICAL |

(the other six orgs are already listed by chain 003).

## Hard calls

- **Second visit = separate stream (checklist step 2).** `critical` already ran step 3 (recovery) in this chain; step 7 comes after atlant-3d, so it is a separate Org stream fed by a Passport, not a continuation of `indium-v2-recovery`.
- **Many devices per shipment.** The legacy step packs finished devices on pallets; `devices` is `many: true, min: 1`, so one pallet shipment can bind several DALP device Passports. No per-device quantities (the legacy has none).
- **Typed pallets.** "Packeged on" (typo kept out) is a unique multi-select of `Regular pallet`, `Small pallet`, `Large pallet`; the legacy `placeholder` field is dropped.
- **Shipment is the unit.** The shipment gets a platform-numbered id (`WH-yymmdd-n`), since the legacy has no identifier at this step. The Passport snapshot lists the device Passports and, through `$distinct`, the precursors behind them.
- **Category.** c174 has no category slugs; set to `recycling-and-recovery` (no `subCategorySlug`, as in chain 003), so the stream appears on `/my` next to its upstream streams.

## Reuse

Steps 1-6 reuse chain 003's six streams verbatim (identical legacy content, same orgs and roles). This stream is the only new Config.

## Dropped or stubbed fields

- `Photo of the packaging` (file) -> `packagingPhotoUrl` (uri link).
- `placeholder` string field dropped.

## UI evaluation

Pass 2 on a local seed (Italian chrome, demo admin of each org). Seed replay creates the demo instance (stream page, Past instances tab), the first Task form loads for the demo user, and the last Passport page renders (identity, snapshot, Inputs tree, "Used in" only when signed in as the issuing org; signed out it is absent). Every Task schema was linted statically for missing titles and unlabeled enums.

**Works.** critical packaging stream takes two Atlant devices as Passport inputs; picker is limited to the declared source, demo WH-261218-1 issues a Passport with 2 inputs; Inputs tree walks device -> precursor -> TMIn -> recovery -> analysis -> batch.

**Issues.**
- rough: array items (`devices`, `palletTypes`) had no title so the placeholder showed the raw key (fixed).

**Platform bugs (not fixed here).**
- Platform: scalar array rows are labeled `<title>-<n>` (e.g. "URL-1"), and nested object rows in arrays still render in alphabetical order (no `order` on `items`).
- Platform: the `/my` card for an Org stream shows "nessuna esecuzione" and "0 ruoli" even with closed demo instances and roles in the Config.
- Nit: Config text is English under the Italian app chrome ("Aggiungi elemento", "Da fare"); there is no per-Config locale.

**Fixed.** Config-level items marked (fixed) above, as fixups of this family's convert commit.

## Integration fixes

- `subCategorySlug: flat-screen-displays` removed (invented substitute; legacy had none).

## Demo

One shipment (`WH-...`) takes the two devices issued by chain 003's demo, via `passportFrom: atlant-3d/indium-v2-device/device` (`nth` 0 and 1). The devices are not issued here: a demo replays only when every stream it writes is empty, so this demo must not write `indium-v2-device`, and it runs after chain 003's by its declared `inputs.from`. Expected trace:

    shipment
      device (newest)
        precursor 2 -> canister TMIN-C-002 -> recovery -> sample -> batch
      device (older)
        precursor 1 -> canisters TMIN-C-001, TMIN-C-002 -> recovery -> sample -> batch

Fan-in 2 at the shipment, then 2 canisters at precursor 1, seven orgs deep.
