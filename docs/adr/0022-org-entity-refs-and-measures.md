# Org entities declare refs, nouns and catalog bindings; the stream page computes named measures over them

**Status:** proposed

The Org stream page ([ADR-0020](0020-org-open-domain.md)) shows Act now cards and History. Both need numbers about an entity and the entities that belong to it: a lot's net weight, its pallets, the material recovered from it, a truck's lots. Today Config states those joins as JSONata over the whole `$domain` (`$count($domain.pallet.*[lotId = $id])`), and the platform guesses the rest.

- **Cost.** A per-lot expression over `$domain` scans every pallet for every lot, so a page over n lots costs O(n²). The Open Domain bounds `$domain` for Act now, but a History range binds closed records too.
- **No index.** History's related read matches an entity of the related kind when any top-level fact equals a focus id. The platform cannot tell which fact is the reference, so no index can serve it and Mongo evaluates the match per document.
- **No shared figures.** The Act now card cannot reuse History's figures. They live in History's `measures`, `ratios` and `zoom` blocks, are bound to a History window, and have no meaning for an open truck.
- **Plant nouns leak.** Zoom titles ("Lotto", "Camion"), the unit words and the number formatting sit in platform i18n and in expressions, so a second plant would inherit Italian lots.

**Decision:** entities declare what they reference, what they are called and which catalog a fact draws from. The stream block declares named **measures** over those declarations. Act now cards and History views show measures, and one evaluator computes them. The platform stores each entity's declared references so reads are exact and indexed.

## Entity kinds

All of this is declared on `domain.entities.<kind>`.

**`refs: {field: targetKind}`.** A ref field holds the id of one entity of the target kind. It is an ordinary fact (forms write it, transforms patch it, expressions read it), and a kind's facts are `fields` plus the keys of `refs`. A field is therefore listed in one place. Validation rejects an undeclared target kind, a ref field also listed in `fields`, and a ref field used as `number.field`. Nothing checks at write time that the target exists, and a ref may name a closed record: a pallet outlives its lot's passage through the Open Domain, and History reads it.

**`label: {one, other}`.** The kind's singular and plural nouns. Plant nouns live on entity kinds and nowhere in platform code or i18n. The card title is the anchor kind's `one` and the instance id. The member count is the number of members and the each-kind's `one` or `other`. The progress text is `a/b` and the label of the numerator measure.

**`catalogs: {field: catalog}`.** Declares that a fact draws its values from a named entry of Org `catalogs`. The binding is explicit and never discovered from forms. A catalog item may carry `color: <palette name>`, a name from the platform palette that roles already use for `palette`, never a hex value. The page paints a measure broken down by such a field with the catalog's order, labels and colors.

## Stream membership

An `each` step names a kind: `each: lot`. Members are the entities of that kind whose ref to the anchor kind holds the instance's id. A kind with one ref to the anchor kind needs no more. A kind with several refs to it states which: `each: {kind, via: field}`. `stream.instance.entity` names the anchor kind, the kind whose ids are the anchor Job instances' ids, so membership, the card title and the card order know it. Closing ([ADR-0020](0020-org-open-domain.md)) resolves members the same way.

## Measures

`stream.measures` is a map from key to a spec. Every measure has a required `label`. Its **root kind** is the kind one figure is computed for: `history.entity`, or the each-kind of `stream.card.items.step`. A stream that declares both requires them to be equal.

- **`sum: kind.field`.** Sums `field` over the entities of `kind` joined to the root through their ref, or reads the root's own `field` when `kind` is the root.
- **`count: kind`.** Counts the same entities.
- **`via: field`.** Picks the ref when `kind` has more than one to the root.
- **`where:`.** A JSONata filter over one joined entity (`$` is that entity, no variables are bound). Entities it rejects do not contribute.
- **`by: field`.** Splits the figure by the values of a catalog-bound field. Order, labels and colors come from the catalog, and values not in it sort last.
- **`ratio: a / b`.** Operands are measure keys or root fields. A ratio is computed after summing, so a total's ratio is never the sum of ratios. It renders as a percentage, and "—" when the denominator is 0.
- **`unit: kg | t | none`.** Declares what the figure measures, never how it prints. The page formats it, and `kg` shows as `t` from 1,000 kg up.
- **`expr:`.** The escape hatch: a JSONata expression over one root entity that returns a number. It binds `$id` and `$refs.<kind>`, the entities that reference the root, and never `$domain`, so it cannot reintroduce an unindexed scan. `by` does not combine with it.

The shorthand forms cover the figures plants ask for. `expr` is for the rest, and a measure that needs `expr` is a signal to ask whether the shorthand should grow, not a place for joins.

**One evaluator.** A measure is the same figure wherever it is shown. Act now and History compile the measures once per projection, build a reference index over the loaded records in one pass, and evaluate every root against it. A page over n roots costs O(n).

## Card and History

**`stream.card`** configures the Act now card. `show: [measure keys]` lists totals over the instance's members. `items: {step, progress}` names the each step whose members are listed, each shown as a chip with a status dot, the member's id and its progress text. `progress: a / b` is evaluated per listed member, with that member as the root. Its operands are measure keys or the member's own fields, and it renders "a/b" and the numerator measure's label next to that member's chip, not as a ratio over all members.

**`stream.history`** keeps `entity` and `closedWhen` ([ADR-0020](0020-org-open-domain.md)). `show: [measure keys]` lists the measures. `views` declares at least one of two views, each with a Config `label`.

- **`rows`.** One row per closed root entity with its measures, its plant day and its Digital Link. Newest first by the entity's creation stamp, paged with "load more". It has no date window.
- **`totals`.** The measures summed over a date range, with each slice's share for measures that split with `by`. The range picker appears only here, in the plant time zone ([ADR-0021](0021-org-entity-numbering.md)), with presets today, the last 7 days, this month, and a custom range.

There is no zoom tree, no group-by and no drill-down. Rows and totals are the two questions plants ask of the past: what happened, and how much.

## Act now

- Every open Org stream instance gets a card, including an instance with no members yet.
- A card shows the anchor's title, the measures of `card.show` and a chip for each of its members with a status rollup: **done** when the member's Job instances are finished, **todo** when the viewer has a Task to do on it or can start one, otherwise **active** ([ADR-0018](0018-org-task-status-vocabulary.md)).
- **For you.** A list of the Task titles the viewer can act on across the instance, deduplicated with a count when several members repeat one Task ("Pesa bancale ×3"). It is empty for Platform Admin, who has no Config roles, and Platform Admin sees the same card without it.
- **Order.** Cards with something for the viewer first, then oldest anchor first, by the anchor entity's creation stamp.
- The whole card is one link, to the instance timeline. There are no per-Task links and no wait time on the page.

## Storage

On every entity write, the Commit stores a platform-owned `refs` array on the record, computed from the kind's declared refs, one value per set ref field. The store indexes it with the record's scope and kind, and a read of the entities referencing a set of ids is an exact lookup. The array is platform metadata beside creation time and the closing stamp, outside facts and never patched by Config. It replaces the match on any fact value.

## Example

The Feragame plant, as the illustration. The plant's names are payload ([ADR README](README.md)); the keys are the platform's.

```yaml
stream:
    key: pv-recovery
    instance:
        job: intake
        entity: truck
    steps:
        - job: intake
        - job: lot_processing
          each: lot
    measures:
        netto:      {label: Netto, sum: lot.netWeight, unit: kg}
        bancali:    {label: bancali, count: pallet, where: '$exists(weight)'}
        recuperato: {label: Recuperato, sum: container.weight, via: sourceLotId, by: material, unit: kg}
        resa:       {label: Resa, ratio: recuperato / netto}
    card:
        show: [netto]
        items:
            step: lot_processing
            progress: bancali / palletCount
    history:
        entity: lot
        closedWhen: '$.locked = true'
        show: [netto, recuperato, resa]
        views:
            rows: {label: Lotto}
            totals: {label: Periodo}
domain:
    entities:
        truck:
            label: {one: Camion, other: Camion}
            fields: [truckWeight, lastScaleReading, fullyUnloaded]
            number:
                bucket: $day
                id: $yymmdd & '-' & $string($n)
        lot:
            label: {one: lotto, other: lotti}
            refs: {truckId: truck}
            fields: [client, clientProgressive, numeroFir, wasteCode, palletCount, netWeight, notes, status, locked, issued]
            number:
                bucket: client & '/' & $day
                field: clientProgressive
                id: client & '-' & $yymmdd & '-' & $string($n)
        pallet:
            label: {one: bancale, other: bancali}
            refs: {lotId: lot}
            fields: [weight, tareKind, customTareWeight, idoneita, panelCount, progress]
        container:
            label: {one: contenitore, other: contenitori}
            refs: {sourceLotId: lot, secondarySourceLotId: lot}
            fields: [weight, material, incomplete]
            catalogs: {material: materials}
            number:
                id: "'C-' & $string($n)"
            openWhile: incomplete = true
catalogs:
    materials:
        - {key: polvereDiVetro, label: Polvere di vetro, color: cyan}
        - {key: granellaDiVetro, label: Granella di vetro, color: blue}
        - {key: granellaDiVetro2, label: Granella di vetro 2, color: indigo}
        - {key: polvereDiSilicio, label: Polvere di silicio, color: purple}
        - {key: plastica, label: Plastica, color: orange}
        - {key: alluminio, label: Alluminio, color: teal}
        - {key: sopravaglio, label: Sopravaglio, color: green}
        - {key: polvereDiAspirazione, label: Polvere di aspirazione, color: amber}
```

The truck's card reads "Camion 261102-1 · 3 lotti · Netto 4.8 t". Each lot chip shows its status and, for example, "3/5 bancali", and For you lists the viewer's Task titles. Rows shows one line per closed lot with Netto, Recuperato split by material in the catalog's colors, Resa and its Digital Link. Totals sums Netto and Recuperato over the range, computes Resa from the sums, and splits Recuperato by material.

## Locked

- Refs, the entity `label`, and catalog bindings with palette-named colors are declared on the entity kind.
- Membership resolves through refs, never through a Config expression over `$domain`.
- Measures are named, evaluated by one platform evaluator, and root over one entity. `expr` never binds `$domain`.
- The unit declares the quantity and the page formats it. Plant nouns and number formatting never live in platform i18n.
- History has two views, rows and totals, and the range picker belongs to totals.
- Every open instance has an Act now card.
- The platform stores declared refs on the record and reads by them exactly, never by matching arbitrary facts.

## May change without a new ADR

Key and variable spelling, which shorthand forms exist, the exact `unit` set beyond `kg`, `t` and none, the palette's names, the status rollup's wording, the stored array's shape, its index, page sizes, the preset list, and how the page formats a quantity.

## Replaces

Shipped Config keys: `stream.history.related`, `stream.history.measures` (the list form), `stream.history.ratios`, `stream.history.zoom`, `each.entity` and `each.where`. The store's match on any fact value goes with them. Plant nouns in platform i18n (`stream_history_zoom_*`) and the Act now wait time go as well. Config that uses them is rejected. Attesta is not in production, so persistence is reseeded and there is no migration.

**Amends** [ADR-0020](0020-org-open-domain.md): History's read, now the rows and totals views over measures, and the Act now card.

## Considered options

1. **Keep JSONata over `$domain`, with unit keys.** The smaller alternative: keep the expressions, and add `$byLot`-style keyed lookups so each per-lot figure is a lookup, not a scan. Rejected. It keeps every join as plant-authored code, so each plant re-derives the same index in expressions, and the platform still cannot tell which fact is the reference. The store read stays a match on any fact value. A declared ref gives the index, the validation (a measure over an unrelated kind fails at Config save), and the join in one place.
2. **Infer joins from field names** (`lotId` joins to `lot`). Rejected. A name convention is invisible in Config, breaks for `sourceLotId` and `secondarySourceLotId`, and moves a plant's naming into platform law.
3. **Authored zoom trees** (the shipped `zoom` with `groupBy` and `drill`). Rejected. Each level restates its measures and grouping, the platform carries a navigation grammar, and the plant's nouns end up in platform i18n. Rows and totals answer the two real questions without a tree.
4. **A wildcard index over all facts.** Rejected. Refs are declared, so the index can be exact. A wildcard index would index every fact of every entity on every write and still could not tell which one is the reference.

## Consequences

- A Config that adds a join declares a ref and a measure, and the platform gives the index and the evaluation. An `expr` that needs another kind's entities reads `$refs.<kind>`, not `$domain`.
- Existing Configs must declare refs and move their History blocks to measures, views and card. The fixture and the authoring guides change in the same pull requests as the code.
- A ref to a missing record is allowed, so a bad id yields a zero figure and not an error. Config that needs more writes it in `readyWhen`.
- Every entity write computes the refs array. An old record without it is invisible to ref reads until reseeded, which the not-in-production policy accepts.
