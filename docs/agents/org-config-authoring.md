# Org Config authoring

Platform authoring reference for **any** Org Config: gates, transforms, and post-Commit navigation. Not a plant fixture checklist.

Product nouns: [`docs/org/GLOSSARY.md`](../org/GLOSSARY.md) (**Dumb executor**, **readyWhen**, **startsWhen**, **doneWhen**, **Commit navigation**, **submit cardinality**, **Chrome**, **Org stream**, **anchor Job**, **each**, **blockedReason**). Stream **measures** are authored here ([ADR-0022](../adr/0022-org-entity-refs-and-measures.md)). Transform keys (`bind`, `reads`, `derived`, `dynamicProperties`) are authored here—not glossary entries. Decisions: [`docs/adr/`](../adr/) (especially 0005–0008, 0010–0014). Contract: [`done-when-spec.md`](../org/done-when-spec.md). Feragame fixture edits: [`feragame-fixture-authoring.md`](feragame-fixture-authoring.md).

## Rules

- **Dumb executor:** plant business rules live in Config (`domain.entities`, transforms, `readyWhen`, `doneWhen`, `onCommit`). Go and `/app` only evaluate—no plant-named branches in executors. Only config-declared transforms write Domain entities.
- **Transforms:** a `mint` / `mintMany` needs an `id` expression unless its kind declares [`number`](#entity-numbering-domainentitieskindnumber). `bind` rebinds `$` for later ops in that list (no Domain mutate by itself). `reads` (Domain reads) project Domain at open time—never bake instance ids into Config; optional [`sort`](#domain-reads-readssort) orders the id list. `derived` may persist on successful submit when configured. Chrome is display-only and stripped before Submission facts. Schema fields with `ui:options.submit: false` (hidden bound peers for Ajv `$data`) are stripped the same way—do not mark continuation ids or other transform inputs. Chrome entries may set `hideIfNull: true` (default false); compile stamps `ui:options.hideIfNull` so the SPA readonly chrome field omits itself when the live display value is null. `dynamicProperties` keys come from Domain reads. `enumReads` injects Domain read ids into schema `enum`; when a read gives no ids the form has no `enum`, and a Commit refuses any value for that property. `enumCatalogs` maps a property to an Org catalog list (`{key,label}` rows, or `{from, append}` for form-only extras) and stamps schema `enum` + uiSchema `enumNames` at form project / prep — prefer this over mirrored authored enums when a catalog covers the field.
- **Chrome kinds:** a Task's `chrome` entry has one of three kinds: `readonly` (client-evaluated), `dataReport` and `measures` (both painted by the server into the form bundle). The DPP snapshot is the only other entry. An unknown `kind` fails Config load; it is never dropped silently.
- **Field order:** a form lists fields in the order `schema.properties` lists them, including nested objects and array `items`; so do recap columns. Do not write `ui:options.order`: the parser fills it in. A property that a `dependencies` branch adds comes right after the property that reveals it, one that only `allOf` / `anyOf` / `oneOf` / `then` / `else` add comes after the schema's own, and chrome is placed with `before` / `after` (without either, at the end). Author `ui:options.order` only when the form must differ from the schema, and end it with `"*"` if it does not list every field, or the form fails to render.
- **Form columns:** author `ui:options.layout: cols-2` or `cols-3` on an object uiSchema; on a property, `layoutSpan: true` (full-bleed) or `layoutNewRow: true` (start a new grid row so the previous row can stay short). Same shortcuts are accepted on chrome entries (`placeholder`, `layoutNewRow`) and stamped onto the chrome field uiSchema. Task form compile expands these into `layouts` + `form-cols-*` classes and strips the shortcuts so they never collide with sjsf’s attribute `layout` object. Do not put Tailwind classes in YAML `layouts` (not `@source`d).
- **Domain gates:** plant **`readyWhen`** and **`doneWhen`** key off **entity Domain** (and catalogs / `$instance` / `$stream`). Encode exclusivity and open/close in **`readyWhen`**, not in **`startsWhen`**. Read an entity's children with [`$referencing`](#entity-refs-labels-and-catalog-bindings-domainentitieskind), not a filter over the whole kind. Do not author **`unlockFrom`** (Config rejects it; sibling/Domain gates belong in **`readyWhen`**). `$domain` binds the **Open Domain** only (entity kinds of open Org stream instances, plus plant-scoped records that never closed); Config validation rejects any expression that reads `$domain.submissions` ([ADR-0020](../adr/0020-org-open-domain.md)).
- **Plant time zone:** `timezone` is a required top-level IANA name (`Europe/Rome`; not `Local`) — Config validation rejects a missing or unloadable zone. `$today` is the plant day in that zone in every expression (transforms, `readyWhen`, `doneWhen`, reads, labels, `each`, `initialData`, `dataReport`, DPP, QR, `onSubmit.http`, boot preview), never UTC. Commit uses its own clock; reads use the wall clock at request time. The SPA does not compute a day: it takes `$today` from the Task form bundle (`bindings.today`), and with no `bindings.today` it drops `$today` defaults and never guesses. Changing the zone affects later days only ([ADR-0021](../adr/0021-org-entity-numbering.md)).
- **Submit cardinality:** multi-pass same-form work uses leaf Tasks with `submit: many` + Domain **`readyWhen`** + mandatory **`doneWhen`**, not Task groups ([ADR-0008](../adr/0008-org-task-submit-cardinality.md)).
- **Empty once-only schema / chrome confirmation:** when a `submit: once` Task has no Submission facts (chrome / passport / transform only), prefer `schema: { type: object, properties: {} }` — authoring convention, not a validate rule. Confirm-and-Commit beats belong in chrome and Task title/copy, not schema properties. See [Empty once-only schema](#empty-once-only-schema).
- **JSONata:** chrome / transform / QR / HttpPort bodies use jsonata-go — see [`jsonata-org.md`](jsonata-org.md) before blaming the executor.
- **Copy tracks:** SPA chrome vs Config product copy vs English engine errors — [ADR-0013](../adr/0013-org-app-locale-tracks.md) and [`app-i18n.md`](app-i18n.md). Plant Italian labels stay in YAML.

## What the server checks against the schema

Every Commit (form, seed, demo) is checked against the same schema the form shows: catalog and read enums, one property for each row of `dynamicProperties`, file fields in their uploaded shape. The check uses the Domain as it is when the Commit arrives, before preparation, so a choice somebody else has used in the meantime is refused. It decides as the form's validator does (Ajv; `testdata/form_schema.json` holds both to it), and the refusal has code `schema` with one entry in `fields` for each error, up to a limit. When a read or catalog gives no choice at all, the form shows the field without a list and the Commit refuses any value sent for it. What follows for a Config:

- **Defaults belong to the form.** The server fills in no `default`, so a seed or demo step writes every `required` value itself.
- **`format` is not checked**, on either side: it picks the widget. Use `pattern` when the text must have a shape.
- **`$data` works on `minimum`, `maximum`, `exclusiveMinimum`, `exclusiveMaximum` and `multipleOf`** only, as `1/peer` (levels up, then the path) or `/path` from the root. A missing peer means no bound; a peer that is there but is no number refuses every value.
- **A peer with `submit: false` proves nothing.** The browser computes it and sends it. An API client can leave it out or make it up, so a rule that must hold also needs the `$error` of part B below.
- **A schema the server cannot read is refused with the Config**: an unknown type, a `$ref` to another document (a `$ref` within the schema is fine, and keywords beside it apply too), a `pattern` that Go's regular expressions do not know (no look-ahead).

## Dynamic numeric bounds (A+B pattern)

When a numeric input must stay above/below another Domain or draft value (not a static schema constant), author **both** layers in Config—no new platform keyword (`boundsFrom` / `validWhen` stay parked).

**A — schema `$data`.** Stamp a **hidden derived number** into the form, declare it on the schema, hide it with `ui:components` `*Field: hiddenField`, mark `ui:options.submit: false` so prep strips it from Facts (like chrome), and point the bound keyword at it:

```yaml
derived:
  priorBinWeight:
    expr: …   # number; use 0 when there is no peer (an absent peer means no bound)
schema:
  properties:
    priorBinWeight: {type: number}
    weight:
      type: number
      exclusiveMinimum: {$data: '1/priorBinWeight'}
uiSchema:
  priorBinWeight:
    ui:components:
      numberField: hiddenField
    ui:options:
      submit: false
```

**B — Commit `$error`.** Mirror the same comparison in an `onSubmit` `bind`, reading the Domain: the server checks `$data` too, but against the peer the client sent. Prefer `$error("…")` with plant copy; maps to HTTP 400 `config-rule` ([`jsonata-org.md`](jsonata-org.md)).

**Authoring rules**

- **Naming:** peer key ≠ chrome id (chrome ids collide with authored properties). Prefer a `*Number` / descriptive derived name (`priorBinWeight`, `truckWeightBeforeNumber`, `resolvedTareWeight`).
- **0 vs null:** for exclusive floors, derived `0` means “no peer / floor at zero” and keeps `$data` active; chrome that should hide when there is no prior maps `0` → `null` with `hideIfNull: true` (do not show a zero prior).
- **One keyword value:** the same JSON Schema keyword cannot be both static and `$data` (e.g. do not pair `exclusiveMinimum: 0` with `exclusiveMinimum: {$data: …}`). Choose one; when the peer is `0`, `$data` already enforces `> 0`.
- **Mint / patch `set`:** list only Domain facts. Do not echo hidden bound peers into entity writes.
- **Siblings:** when several exprs need the same Domain pick, sift once into a derived id and `$lookup` from that id (or the draft `$` peer)—do not repeat `$sift` in chrome / peer / bind.
- **Parked:** platform `boundsFrom` / declarative `validWhen` are not Config keywords today; stay on A+B until a platform ADR lands.

Feragame examples: `containerReg.weight` ← `priorBinWeight`, `register.truckWeightAfter` ← `truckWeightBeforeNumber` ([`feragame-fixture-authoring.md`](feragame-fixture-authoring.md)).

## Entity numbering (`domain.entities.<kind>.number`)

A kind that needs progressive ids (a truck per day, a lot per client and day, a plant-wide container) declares its numbering on the kind ([ADR-0021](../adr/0021-org-entity-numbering.md); glossary **Entity number**). Commit takes the next number in the same Domain write that mints the entity, so concurrent Commits never mint the same number and a failed or retried Commit consumes none. Do not count `$domain` in an `id` expression.

```yaml
domain:
  entities:
    lot:
      fields: [client, clientProgressive, …]
      number:
        bucket: client & '/' & $day          # optional; one counter per distinct value
        field: clientProgressive             # optional; receives $n as a fact (must be in fields)
        id: client & '-' & $yymmdd & '-' & $string($n)
```

- **`bucket`** is evaluated over the new entity's facts (`$` is the minted `set`, after evaluation). With no `bucket`, the kind has one counter. It must evaluate to a non-empty string.
- **`id`** is required and evaluated over the same facts. Its value is the entity id.
- **Variables:** `bucket` may read only `$day`; `id` may read only `$n`, `$day` and `$yymmdd`. `$day` is the plant day of the Commit (`$today`), `$yymmdd` its compact form (`261029`). Validation rejects any other variable, including `$domain`, `$today` and local `$x :=` or lambda parameters, because an unbound variable is undefined and `'C-' & $nn` would silently mint `C-`. Variables inside quoted literals are not read.
- **Transforms:** a `mint` or `mintMany` of a numbered kind must not carry `id` (Config rejects it; an unnumbered kind still requires one). No op may `set` the kind's `number.field`. The `as` alias sees the assigned id and the field. `mintMany` numbers each mint in order. Config load checks this by parsing every Task transform against `domain.entities`.
- **Never reused.** Counters only go forward, entities are not deleted, and an id is fixed at mint, so correcting a fact does not renumber. Past buckets are kept.
- **Changing `number`** on a kind that already has entities can mint an id that collides with an existing one (Commit then fails with `duplicate-id`). Reseed the Domain with the Config, or keep new ids disjoint from old ones.
- **`$next.<kind>` in readonly chrome** previews the number a mint would get from the current draft. It must name a numbered kind (validated across the whole Config). The server peeks the bucket over the draft (`POST /api/org/task-form/numbering`, and once at bundle build over the seeded draft) and ships the number; the SPA never evaluates `bucket` or `$day`. The bucket therefore reads the draft's fields of the same name (Feragame: `client`). It never reserves a number, so the Commit may get a later one. Boot preview has no counters, so `$next` paints empty there. A kind whose `bucket` and `id` read neither `$day` nor `$yymmdd` (a plant-wide container) needs no plant day to mint or peek.

## Entity refs, labels and catalog bindings (`domain.entities.<kind>`)

A kind declares what its facts reference, what it is called, and which catalog a fact draws from ([ADR-0022](../adr/0022-org-entity-refs-and-measures.md)).

```yaml
domain:
  entities:
    lot:
      label: {one: lotto, other: lotti}
      refs: {truckId: truck}
      fields: [client, netWeight, …]
    container:
      refs: {sourceLotId: lot, secondarySourceLotId: lot}
      fields: [weight, material, …]
      catalogs: {material: {catalog: materials, label: {one: materiale, other: materiali}}}
catalogs:
  materials:
    - {key: plastica, label: Plastica, color: orange}
```

- **`refs: {field: targetKind}`.** A ref field holds the id of one entity of the target kind. It is an ordinary fact: forms write it, transforms `set` it, expressions read it. A kind's facts are `fields` plus the keys of `refs` and of [`inputs`](#passport-inputs-domainentitieskindinputs), so list a field in one place only. Config rejects an undeclared target kind, a ref field also in `fields`, a ref field that is not an identifier, and a ref field used as `number.field`. Task `recap` columns may name a ref field.
- **No write-time check.** Nothing verifies that the target exists, and a ref may name a closed record (a pallet outlives its lot's time in the Open Domain). Config that needs a stricter rule states it in `readyWhen`.
- **Stored refs.** Every entity write stamps a platform `refs` array on the record, one `field`+id value per ref field that holds a non-empty string, recomputed from the merged facts on each patch. It is metadata beside creation time and the closing stamp: never a fact, never patched by Config. The store indexes it, and a read of the entities referencing a set of ids is an exact lookup. A record written before its kind declared the ref has no array and is invisible to ref reads, so changing a kind's `refs` while it has entities leaves stale arrays until a patch rewrites them. Reseed the Domain with the Config.
- **`$referencing("kind", "refField", id)`.** In a Task's `readyWhen`, `blockedReason` and `doneWhen` expression: the entities of `kind` in the Open Domain whose `refField` holds `id`, in id order, and an empty list when there are none or `id` is undefined. Filter the result as usual: `$count($referencing("pallet", "lotId", $instance.id)[$not($exists(weight))]) >= 1`. Use it instead of `$domain.pallet.*[lotId = $instance.id and …]`: these expressions run once per row on every page load, and a filter over `$domain.<kind>.*` reads the whole plant each time. The kind and the field must be quoted text, and the field a declared ref of the kind; Config load rejects anything else, and rejects `$referencing` in any other expression (transforms, chrome, `reads`, the set form of `doneWhen`), where it is not bound.
- **`label: {one, other}`.** The kind's singular and plural nouns. Both must be non-empty when `label` is present. Plant nouns live here and nowhere in platform code or i18n.
- **`catalogs: {field: catalog}` or `{field: {catalog, label: {one, other}}}`.** Declares that `field` draws its values from Org `catalogs.<catalog>`. The optional `label` names one such value ("materiale"); a measure split by `field` is headed with the measure's label and that noun ("Recuperato per materiale"), or the measure's label alone when no label is authored. Both nouns must be non-empty. The field must be in `fields` (a ref holds an entity id, not a catalog key), and the catalog must be a list of `{key, label}` rows. The binding is explicit and never inferred from forms.
- **`color` on a catalog row.** Optional, and a palette name (`red`, `cyan`, …; the keys in `server/internal/palette`, the same ones roles use for `palette`), never a hex value. `fallback` is not authorable.

## Passport inputs (`domain.entities.<kind>.inputs`)

A stream chains to another when its unit is made from the other's **issued** Passports ([ADR-0025](../adr/0025-org-passport-chains.md)). The input is an entity fact, declared beside `refs`, because the Passport snapshot, `readyWhen` and the Commit check all read entity facts. Example: due2lab's sample takes a closing-the-loop waste batch Passport.

```yaml
domain:
  entities:
    sample:
      fields: [analysisSummary, locked]
      inputs:
        sourceBatch:
          from: closing-the-loop/indium-v2-collection/batch   # or a list of org/stream[/kind]
          min: 1                  # checked when this sample's Passport is issued
          label: {one: Waste batch, other: Waste batches}
steps:
  sample:
    substeps:
      - id: receive
        inputFields: {sourceBatch: sample.sourceBatch}   # picker on this schema property
        schema:
          type: object
          properties:
            sourceBatch: {type: string, title: Source waste batch}
        onSubmit:
          transform:
            - {op: mint, entity: sample, as: sample, id: $.sampleId, set: {sourceBatch: $.sourceBatch}}
```

- **Value.** The host-free Digital Link path of an issued Passport (`/01/{gtin14}/10/{lot}/21/{serial}`), exactly as issue writes it. `many: true` stores a list of paths; `max` (many only, 0 = unbounded) caps it.
- **Source path.** `org/stream` admits every Passport that stream issues; `/kind` narrows to the upstream `dpp.subject.entity`. A named stream need not be loaded when this Config is: Configs load in any order, and Commit checks what was actually picked.
- **Field name.** camelCase letters and digits, and in one place only: not also in `fields` or `refs`. The transform alias `inputs` is reserved for the `$inputs` binding of Passport expressions.
- **Commit.** Every input value a Commit changes must be one canonical path (or a list without duplicates, up to `max`) of an issued Passport from a declared source; otherwise the Commit fails with an `input` error and writes nothing. `min` waits for issue because a field is usually filled over several Tasks; mirror it in the lock's `readyWhen` so the button disables instead of erroring.
- **`inputFields`.** Maps a schema property (`prop`, or `arrayProp[].prop` for a row field) to `<kind>.<field>`. The property must be `type: string` for a single input and an array of strings for `many`. Quote an `arrayProp[].prop` key in a flow mapping (`{"rows[].lot": row.lot}`); `[` ends a flow key otherwise.

### At issue: what freezes, and `$inputs`

When the Lock issues the Passport, the platform gathers its inputs, checks `min`, and freezes one edge per upstream Passport on the record: link, identity, kind, the downstream field that held it, and a digest of the upstream record. It never copies the upstream snapshot; read what you need from it in the snapshot expression instead.

- **Which inputs.** By default, the subject entity's own input fields, in field order. Set `dpp.inputs` when they sit elsewhere (Example D).
- **`$inputs`.** An array of the gathered upstream records, each with `field`, `digitalLink`, `org`, `stream`, `kind`, `subjectId`, `gtin`, `lot`, `serial`, `productName`, `description`, `issuedAt`, `configVersion`, `digest` and its frozen `snapshot`. It is bound in `dpp.identity` and `dpp.snapshot.expr` only, at issue and in the Lock preview. Transforms, `readyWhen`, `derived` and other chrome never see it. An input that no longer resolves shows as the preview's error and blocks the Lock.
- **`min`.** Checked on every entity whose inputs feed the Passport: the subject, and with `dpp.inputs` also each entity one declared ref away from it (rows that ref the subject, and an entity the subject refs). Each such entity must hold `min` Passports in the field, so an allocation row without its lot blocks the Lock. How many rows a Passport needs is not an input rule: state it with `minItems` and the lock's `readyWhen`.

**Example B: many of one kind, with per-input quantities.** A campaign takes several batch Passports and says how many kg it draws from each on allocation rows. The quantities are ordinary facts: the platform reserves nothing, and one batch may feed any number of campaigns.

```yaml
domain:
  entities:
    campaign:
      fields: [line, locked]
      inputs:
        lots: {from: lab-a/chain-collect/batch, many: true, min: 1}
    allocation:
      refs: {campaignId: campaign}
      fields: [netKg]
      inputs:
        lot: {from: lab-a/chain-collect/batch, min: 1}
dpp:
  subject: {entity: campaign}
  identity:
    description: '"Blend of " & $join($inputs.lot, ", ")'
  snapshot:
    expr: |-
      ( $allocs := $domain.allocation.*[campaignId = $subjectId];
        {"lots": $inputs.lot, "sourceKg": $sum($inputs.snapshot.weightKg), "allocatedKg": $sum($allocs.netKg)} )
steps:
  campaign:
    substeps:
      - id: open
        inputFields:
          lots: campaign.lots
          allocations[].lot: allocation.lot
        # schema: lots (array of strings), allocations (array of {lot: string, netKg: number})
        onSubmit:
          transform:
            - {op: mint, entity: campaign, as: campaign, id: $.campaignId, set: {lots: $.lots}}
            - op: mintMany
              entity: allocation
              count: $count($.allocations)
              id: "$campaign.id & '-A' & $string($index + 1)"
              set: {campaignId: $campaign.id, lot: '$.allocations[$index].lot', netKg: '$.allocations[$index].netKg'}
```

The campaign Passport freezes `campaign.lots` (the default). The full Config is `server/internal/org/testdata/chains/lab-b--chain-blend.yaml`.

**Example D: inputs bound on another entity than the subject.** When the operator picks each upstream Passport once, on a row, `dpp.inputs` gathers them for the parent's Passport. It is a JSONata expression over the same bindings as the snapshot (without `$inputs`) that returns Digital Link paths; empty values are skipped and repeats are frozen once.

```yaml
dpp:
  subject: {entity: campaign}
  inputs: '$domain.allocation.*[campaignId = $subjectId].lot'
```

A gathered path is tagged with the input field that holds it on the subject or a linked entity (`lot` here). A path that no such field holds is frozen with an empty `field`, and must still come from a source declared somewhere in this Config.

### What people read: the facts of a Passport

At issue the platform turns `dpp.snapshot.expr` into the Passport's **facts**: lines with a label and a value, frozen with the record. The raw snapshot is kept as well, because downstream Configs read it as `$inputs.snapshot`.

The Task that issues the Passport shows it first: the facts, the product name, description, lot and serial, what `dpp.untp` states, and the files. A part of `dpp.identity` that reads a name bound by the transform of that very Task (`as`) is not known yet and is not shown. The preview reads the Domain as it is before the Task's own changes. So a value that this Task changes shows as it was, while the Passport gets the new one.

**A Passport is public and cannot be taken back. Never put a person's name in the snapshot**, nor a contact, nor free text such as notes and comments, where people write names. No program can recognise a name, so this is the author's duty. Name the values one by one; do not copy a whole entity (`"lot": $lot`), because it brings along every field, also those added later. The facts stay in the Domain either way.

- **With `rows`.** When `dpp.snapshot.expr` writes the key `"rows"` (a list of `{label, value}`), those are the facts, in your order and with your words, and `title` is their heading. Every other key of the snapshot is left out of the facts, also when `rows` comes to nothing: then the Passport has no facts, and the server log says so. The platform looks for the quoted key in the expression, so write it out also when the rows come from elsewhere (`"rows": $report.rows`), and do not use that key for something else. A row without a label is left out.
- **Without `rows`.** Each key is a fact, also one called `rows` that the expression does not write but copies from the data. Its label is the `title` of the Task form field with the same name, otherwise the key in words (`sourceBatchKg` becomes "Source batch kg"). The fields come first, in the order of the forms, then the other keys by name. So name a key like its form field, or write `rows`, to get good words.
- **Objects and lists.** An object becomes a group of facts. A list of plain values is joined with commas. A list of objects becomes groups numbered from 1.
- **Codes.** A value from a list of choices is shown with that list's label (`enumNames`, `oneOf` titles or `enumCatalogs`) when the key has the field's name and stands where the form has the field: at the top of the snapshot for a field at the top of a form, inside the same object for a field inside an object. The `title` of the field is found in the same way. So in `"qa": {"grade": $lot.grade}` the grade stays a code when no form has a field `qa` with `grade` in it, even if a form has a field `grade`. In `rows` you write the label yourself.
- **Errors in `rows`.** A row is left out of the Passport when its `error` is a text that is not blank, `true`, or a list or object that is not empty. Anything else, a number included, is no error. The server log names the position of the row. The preview still shows it with its error, and says that it will not be in the Passport. The Passport is issued all the same. If it must not be, refuse the work with the rules of the Task: a `readyWhen`, or `$error` in its `onSubmit` transform.
- **Left out.** Empty values, files, and any value or label that holds an e-mail address, also one written as in a link (`ada%40example.org`). For the last one the server log names the key.
- **Refused.** The Passport is not issued when the subject id, `lot`, `serial`, `productName` or `description` holds an e-mail address, or when `lot` or `serial` is only `.` or `..`, which no browser can open.

### Which files of a Passport become public (`dpp.files`)

```yaml
dpp:
    files: [certificateOfAnalysis, qa.evidence]
```

The files at these keys open for anyone who has the Passport, at `{digital link}/file/{sha256}`.

Each entry is a key of the snapshot. Dots go down into objects, and lists are passed through: `panels.photo` names the photos of every row. An entry must lead to the file itself; the key of an object that holds files names nothing. An empty or missing key is fine.

**A file named here becomes public with the Passport and cannot be taken back.** The Task that issues the Passport lists these files before the operator confirms. A file sent in that very Task cannot be listed there yet, so ask for it in an earlier Task.

- **Files you do not name** stay private. The Passport still lists them, with label, type, size and SHA-256, also when the snapshot has `rows`. Leave a file out of the snapshot if nobody should know of it.
- **Label.** The `title` of the File field as you write it, or the name of the field in words if it has no title, never the name of the uploaded file. Files with the same title are numbered.
- **What counts as a file.** Only an upload that a Task of the same Org stream instance took, or a file that a Passport input names. Anything else that looks like a file is left out, and the server log names the key. To pass on a file of other work, take its Passport as an input.
- **Files of an input** become public only if the Passport they come from made them public. Otherwise they are listed as private, whatever `files` says.

### What UNTP asks for (`dpp.untp`)

```yaml
dpp:
    untp:
        category: {code: "41601", name: "Tungsten, molybdenum, tantalum, magnesium, cobalt, cadmium, titanium, zirconium, beryllium, gallium, hafnium, indium, niobium, rhenium and thallium, germanium and vanadium, unwrought, and powders thereof, except powders of magnesium; waste and scrap of gallium, hafnium, indium, niobium, rhenium, germanium and vanadium; cobalt mattes and other intermediate products of cobalt metallurgy", scheme: {id: "https://unstats.un.org/unsd/classifications/Econ/cpc", name: "UN CPC Ver. 2.1"}}
        facility: {id: "https://example.org/facilities/demo-refinery", name: Demo refinery}
        country: IT
```

The category, the place and the country of production, which UNTP requires and no Task records. The block and each of its parts are optional: the credential says "Not stated" for what is missing. **State only what is true for every Passport of the stream.** The values are plain text, not expressions, and they become public with the Passport. A facility at a person's home address does not belong here, and a Config with an e-mail address in this block does not load.

- **`category`** needs `code`, `name` and `scheme`. The code is text and stays as you write it, with or without quotes (`0123` keeps its zero).
- **`facility`** and `scheme` need a `name` and an `id`, which is a full web address or another URI. Write a space or an accented letter in it as `%20`, `%C3%A8` and so on.
- **`country`** is the ISO 3166 code of two capitals (`GB`, not `UK`).

### Chain fixture set (`server/internal/org/fixtures/chains/`)

`mise run seed` puts every Config of the embedded set (the Feragame fixture plus `chains/**`) as its stream's Active Config. `TestEmbeddedConfigSet` parses, lints (`ValidateChainSet`, `LintTaskKeys`) and chain-checks the whole set.

- **Layout.** `chains/<chain>/<org>--<stream.key>.yaml`, one Org stream per file; the file stem equals the YAML `id`. `chains/orgs.yaml` is `orgs: [{slug, name}]` for every org that owns a file; `canonifySlug(name)` must equal `slug`. `demo.yaml` beside a chain's files is not a Config.
- **Set lint.** Every `inputs.from` names an Org stream in the set that has a `dpp` block, and a given `kind` equals that stream's `dpp.subject.entity`. A literal `dpp.identity.gtin` has a valid GS1 check digit (the error names the right one) and is unique across the set. A role slug has one name and palette per org. Inside `{…}`, a value that holds a comma is in quotes, because YAML would end it at the comma.
- **GTIN blocks.** `09506000` + chain number (3 digits) + stream index in the chain (2 digits, from 01) + check digit.
- **Versions.** A parsed file's Config version is a short digest of its content, so an edited file seeds as a new version and becomes the Active one. A stored version is never overwritten; older versions stay until the stream is deleted.
- **Seed.** A stream that leaves the set is pruned (Config, Domain, Passports) only in orgs the set contains. `--replace` empties each stream's Domain and Passports per scope. The default seed creates each listed org with a demo org admin `<slug>@demo.attesta.test` (password = email) holding every role its Configs name.
- **Demo script (`demo.yaml`).** Optional, beside a chain's files; an ordered list of Commits the seed replays through `TaskCommitter.Commit` (the HTTP entry point) as the org's demo user, so a step is checked as a person's Commit is (role, form schema, input check, `min` at issue, `startsWhen`, `readyWhen`, a Task already done) and the chain shows a traced tree after seeding. The Feragame fixture's staged plant day is not a demo script: it skips `startsWhen`, `readyWhen` and "already done". Clock is fixed, one minute per step. A step names `org`, `stream`, `task` (`<jobId>/<taskId>`), optional `role`, the one the demo person holds in that step and the Submission records (default: the first role the Task lists; a role the Task does not allow stops the replay), `values` (the form submission), and one of `start: true` (mint a Job instance), `of: <stepId>` (the instance that step minted) or `instance: <id>`. In `values`, `{passportOf: <stepId>}` is that step's host-free Digital Link path and `{instanceOf: <stepId>}` its Job instance id. `{entityOf: <stepId>, kind: <entityKind>, nth: <n>}` is the id of the n-th (0-based, default 0) entity of that kind the step's Commit minted, in transform order; use it for ids the Config derives from the plant day or a counter, never spell them literally. It is also accepted as `instance:` to act on a minted child instance. A missing step or entity errors naming the step. `{passportFrom: "<org>/<stream>[/<kind>]"}` is the host-free Digital Link path of the newest Passport already issued by that source (`nth: <n>` picks the n-th newest, 0-based), so a demo can take inputs from another chain or from the Builtin Feragame stream (`feragame/pv-recovery/lot`); with no such Passport the error names the step, except in the seed, which logs a warning naming the demo and the source, skips that demo, and carries on. In a File field, `{file: "<name>"}` (a list field takes a list of them) makes the seed generate a small sample that says it is demo data, save it as an upload of the step's person, Task and field, and commit it; the extension picks the content (`pdf`, `png`, `jpg`, `zip`, `csv`, `json`, `txt`, `pem`, `jwt`) and must give a type the field accepts, any other extension is an error. Ids are local to one file; a failure names the file and step.
- **Replay order and idempotence.** Demos replay in dependency order: a demo whose streams declare `inputs.from` a stream another demo writes runs after that demo; otherwise by file path; a cycle is an error. `SeedDemo` replays after the Feragame stage, so `feragame/pv-recovery/lot` Passports from the staged plant day exist (the Feragame-only scopes that wipe the Domain leave none, so a demo that references them is skipped there). A chain replays only when every stream its steps **write** has no Domain records and no Passports, so `--replace` or a new stack replays and a plain re-seed does not; streams it only references through `passportFrom` do not count. `TestEmbeddedChainDemos` replays every embedded demo in memory over a five-day Feragame plan and checks each chain's last step issued a Passport, so a skipped demo fails it: run it before committing a demo.

```yaml
steps:
  - {id: b1, org: lab-a, stream: chain-collect, task: batch/register, start: true, values: {batchId: B-1, weightKg: 12}}
  - {org: lab-a, stream: chain-collect, task: batch/lock, of: b1}
  - {id: s1, org: lab-b, stream: chain-analyse, task: sample/receive, start: true, values: {sampleId: S-1, sourceBatch: {passportOf: b1}}}
```

## Domain reads (`reads.*.sort`)

Task `reads` project matching Domain entity ids (or keyed string facts) at form open / row projection / stream membership. Shape: `entity`, optional `where`, `key`, optional `sort`.

```yaml
reads:
  pallets:
    entity: pallet
    where: lotId = $instance.id and $not($exists(weight))
    key: id
    sort: natural   # optional; omit or lex for lexicographic
```

| Value | Meaning |
| ----- | ------- |
| *(omitted)* / `lex` | Lexicographic string order (`sort.Strings`). Default — preserves historical behavior. |
| `natural` | Named **suffix-numeric** contract (v1): compare the segment after the last `.` as an integer; when suffixes are equal or either is non-numeric, tie-break with full-string lexicographic order. Same idea as Feragame label `$sort` via `$number($split($id, ".")[-1])`. |

`natural` is a **named, swappable contract**: callers go through one Go helper (`sortReadIDs`). Authors may keep `sort: natural` when the algorithm changes; do not inline a second comparator at call sites. Invalid values are rejected at parse. Task **recap** order is separate (latest / submission timestamp) and does not use `reads.*.sort`.


## Roles catalog (`roles`)

Optional top-level authored catalog for Identity seed and timeline role badges. Membership remains Identity/Appwrite at runtime (ADR-0002/0003)—this block is catalog shape only (`slug`, `name`, palette key such as `blue` / `cyan` / `emerald`, not CSS vars). Task `roles: [slug]` gates stay slug lists. When a person holds more than one of them, the Commit must name the one they act in; the choices are offered in the Task's order ([ADR-0029](../adr/0029-what-a-submission-records.md)). When the block is present, a Config is refused if a Task has no `roles`, names a role that is not in the block, or if `roles` is not a list of non-empty strings. `OrgConfig.Roles` is the block's slugs in order; without a block it is derived from the Tasks.

```yaml
roles:
  - slug: administration
    name: Administration
    palette: blue
```

## Stream section (`stream`)

Every Org Config has a required `stream` block ([ADR-0014](../adr/0014-org-config-as-stream.md)). It names the Org stream for `/my` and lists timeline steps over Jobs.

```yaml
stream:
  key: pv-recovery            # slug; unique per org; not reserved /app segments i or new
  title: Recupero materiali da pannelli fotovoltaici
  description: …             # optional
  categorySlug: …             # optional /my discovery
  subCategorySlug: …
  materials: [pet]            # optional; see below
  instance:
    job: intake               # anchor Job (repeatable); Play starts it
    entity: truck             # the kind whose ids are the anchor Job instances' ids
  steps:
    - job: intake             # once per Org stream instance
    - job: lot_processing
      each: lot               # one timeline row per lot whose ref to truck holds the instance id
      # each: {kind: lot, via: truckId}   # when lot has several refs to truck
```

Validation (`ValidateOrgConfig` when a Config is parsed and when it is stored — stream, DPP, and Task `recap`): `stream` present; `key` is a slug and not `i`/`new`; `instance.job` is a repeatable Job listed in `steps`; every `steps[].job` exists; `instance.entity` is in `domain.entities` and is required once any step has `each`; `each` is a kind in `domain.entities` that declares a ref to `instance.entity` (`each: {kind, via}` names the ref when it declares several, and `via` must be a ref to that kind). The old `each: {entity, where}` is rejected. An unknown key anywhere under `stream` is rejected with its full path, such as `stream.card.items.progres`. `$stream` is accepted in expressions here and bound when evaluating under an Org stream instance. `stream.outcomes` (optional) names the ways to [end work early](#ending-work-early-onsubmitclose).

### `stream.materials` (optional)

A list of slugs naming what the stream is about, not everything it outputs ([ADR-0026](../adr/0026-calculated-streams.md)). It shapes the calculated Streams: a last Stage that lists several materials makes one Stream per material, and a Stage that lists none fits every material.

### `stream.measures` (optional)

Named figures over entity kinds and their refs ([ADR-0022](../adr/0022-org-entity-refs-and-measures.md)). Each entry has a required `label`. The **root kind** is `history.entity`, or the each-kind of `stream.card.items.step`; a stream that declares both requires them equal. One evaluator serves Act now and History.

```yaml
stream:
  measures:
    netto: {label: Netto, sum: lot.netWeight, unit: kg}
    bancali: {label: bancali, count: pallet, where: '$exists(weight)'}
    recuperato: {label: Recuperato, sum: container.weight, via: sourceLotId, by: material, unit: kg, of: netto, rest: {label: Non recuperato}}
    resa: {label: Resa, ratio: recuperato / netto}
```

- **`sum: kind.field`** — sum `field` over entities of `kind` joined to the root through their ref, or the root’s own field when `kind` is the root.
- **`count: kind`** — count those entities.
- **`via: field`** — pick the ref when `kind` has more than one to the root.
- **`where:`** — JSONata filter over one joined entity (`$` is that entity).
- **`by: field`** — split by a catalog-bound field; order, labels and colors come from the catalog.
- **`of: measure`, `rest: {label}`** — on a `by` measure, shares become fractions of another plain sum or count in the same unit (never a ratio or a split measure); with `rest`, the unsplit remainder of that measure is appended as a last neutral slice. A split larger than its base shows no remainder.
- **`ratio: a / b`** — operands are measure keys or root fields; computed after summing; renders as a percentage (`—` when denominator is 0).
- **`unit: kg | t | none`** — what the figure measures; the page formats it (`kg` shows as `t` from 100 kg up).
- **`expr:`** — JSONata over one root entity returning a number; binds `$id` and `$refs.<kind>`, never `$domain`; read `$refs` only as `$refs.<kind>` for a kind that declares a ref to the root. Does not combine with `by`.

Plant nouns and number formatting live in Config labels and the page, never in platform i18n.

#### Measures in Task-form Chrome

A Task's `chrome` can show stream measures through `kind: measures`; the server paints it, so the form carries no figure arithmetic.

```yaml
chrome:
  lotSummary:
    kind: measures
    title: Riepilogo lotto
    show: [netto, bancali / palletCount, pesoBancali, completati / palletCount, recuperato, incompleti, resa]
```

- **`show`** is required. Each item is a `stream.measures` key or `a / b` (operands are measure keys or root fields, painted as `done/total` under the numerator's label). A measure with `by` paints its total first, then one row per slice. Rows carry the measure labels; there is no per-item label override.
- **Root:** the Task's `$instance.id`. On a step's `each` Job the instance is the root entity; on the anchor Job the figure sums the anchor instance's members over `stream.card.items.step`, as the Act now card does (with no card step, the one each step of the root kind; a second fails Config load). A Job with no path to the root fails Config load. Resolution reads `stream.instance` and `stream.steps` only.
- **Formatting:** the same `org.FormatQuantity` as the stream page, but kilograms print exact (“4,850 kg” in English, never tonnes), in the request locale. An undefined figure or an instance not yet known prints `—`.
- **`$measures.<key>`** is bound only in `dataReport` exprs (not in `readonly`, `measures`, or anywhere else) and reads the measure's value for the same root, for example `$lotSum := $measures.netto`. It must be read as `$measures.<key>` for a key under `stream.measures`; both are validated at Config load.

### `stream.card` (optional)

Act now card layout over open instances ([ADR-0022](../adr/0022-org-entity-refs-and-measures.md)).

```yaml
stream:
  card:
    show: [netto]
    items:
      step: lot_processing
      progress: bancali / palletCount
```

- **Default view** — History opens on `views.totals` when configured, else `views.rows`; a link to the rows view names `view=rows`.
- **`show: [measure keys]`** — totals over the instance’s members.
- **`items.step`** — the `each` step whose members are listed as chips.
- **`items.progress: a / b`** — per listed member (that member is the root); operands are measure keys (never a ratio) or the member’s fields; paints `a/b` and the numerator measure’s label next to the chip.
- Chips, progress and the viewer's For you follow [ADR-0022 Act now](../adr/0022-org-entity-refs-and-measures.md#act-now): a chip is `done` when the member's Job instance is finished, `todo` when the viewer has a todo Task on it, else `upcoming` while its Job has not started and `active` once it has; chips show on Act now and Platform Admin cards, not in Coming up, and progress shows on chips that are not done; the card is one link to the instance timeline, with no per-Task links.

### `stream.history` (optional)

Read-side closed-entity board ([ADR-0020](../adr/0020-org-open-domain.md); [ADR-0022](../adr/0022-org-entity-refs-and-measures.md)). When present: `entity`, `closedWhen`, non-empty `show`, and `views` with at least one of `rows` / `totals` (each with a required Config `label`). There is no zoom tree, related list, History-local measures list, ratios block, or drill.

```yaml
stream:
  history:
    entity: lot
    closedWhen: '$.locked = true'
    show: [netto, recuperato, resa]
    views:
      rows: {label: Lotto}
      totals: {label: Periodo}
```

- **`show: [measure keys]`** — measures on each History row / totals slice; keys must exist under `stream.measures`.
- **`views.rows`** — one row per closed root entity, newest first (creation stamp, id as tiebreak), twenty at a time with "load more" up to 200. Columns: the entity's id (linked to its stream instance timeline), its plant day, every **split** measure (one with `by`) as a stacked bar in catalog order with a legend, then every scalar measure, both in `show` order, then the Digital Link badge when issued. No date window of its own.
- **`views.totals`** — `show` summed over the closed roots created in a plant-day range (today, last 7 days, month or custom; default 7 days); the range picker belongs here. Totals sum each measure first and compute ratios from the sums; a split measure also gets a breakdown card with each slice's share, headed with the measure's label and the noun of the `by` field's [catalog binding](#entity-refs-labels-and-catalog-bindings-domainentitieskind) ("Recuperato per materiale").
- View **labels are Config strings** painted verbatim on the present-board — never platform message keys, never `t`.

Retired History keys (`related`, list-form `measures`, `ratios`, `zoom`) are rejected at Config load.

**Membership is by ref only** ([ADR-0022](../adr/0022-org-entity-refs-and-measures.md)): a Job instance belongs to Org stream instance S when it is the anchor instance with id S, or when its Job step has `each` and its id is the id of an entity of that kind whose ref field (`via`, or the kind's only ref to `instance.entity`) holds S. There is no `where` to narrow it. Membership rests on one id rule that validation cannot check statically, so author it that way: the `instance.entity` kind's ids are the anchor Job instance ids (Feragame: `intake.instanceId: $truck.id`), and the row Job’s `instanceId` equals the member entity id after Commit (Feragame: derived pallet→lot lookup still yields the lot id). Authors often use a simple `instanceId: $.field`; derived ids still work when Commit facts yield the same entity id.

### Seed-bound provisional start

Provisional `each` timeline rows open the Job start Task with query seed `?seed.<field>=` from the row entity id. The seed key is authored `Job.seedField` when set; otherwise only a simple `instanceId: $.field` expression (Config load rejects a derived `instanceId` with empty `seedField` on Jobs under stream `each`). Feragame: `seedField: lotId` even though `instanceId` is a pallet→lot lookup. Keep flat `instanceId` + `seedField` (no nested identity object). Fields present in that URL/QR seed for the form open are operator-locked (readonly or hidden)—not re-picked. Platform seam: Commit `jobInstanceId` stays empty (`startingNew`); the same `seed.<seedField>` value is the projection seed (`ProjectionSeedID` in code) on the form bundle — bound as `$instance.id` for reads / `enumReads` / chrome **and** for provisional each-row first-Task `readyWhen` / `blockedReason`. Board `canStart` for a `seedField` Job is existential over provisional each-rows (any row without a Job instance whose seed-bound `readyWhen` passes). `startingNew` Commit pre-binds prospective `instanceId` (from Commit value) as `$instance.id` for the readyWhen gate. Config keeps `$instance.id` (no `$row` / `$seed` / `$scope` binding). Unseeded Worklist `startLabel` / Play start without seed keeps the Config enum or select when `canStart` allows. Plant law stays in Config; this is platform seed UX, not a plant-named executor branch. Do not shrink membership to hide provisional rows: accordion select-in-row is fixed by seeding start.

### QR rules (`qr`)

Top-level `qr.rules` (ordered) resolve Scan / cold `?entityId=` against the unfiltered Worklist ([ADR-0011](../adr/0011-org-qr-resolve.md)). Prefer Worklist instance todos and seed-bound `provisionalStarts` (same each-row readyWhen as board `canStart`). Optional `stream:` is only a jump hint when the match does not already carry `StreamInstanceID`. Feragame seeds `palletId` + `lotId` (`seedField`); stream comes from the Worklist provisional / instance match. Classic first-Task synthesis outside Worklist remains only for Jobs without `seedField`. When `seedField` applies and eligible passed but Worklist omitted the provisional todo, resolve returns ineligible (Domain gate), not zero. Keep `eligible` to scan-specific constraints (entity exists / matches code); Domain exclusivity lives in `readyWhen`, not triplicate QR law.

**Finished rule (no new field):** a Job instance is finished when every `submit: once` Task on it is done **and** every `submit: many` Task’s **`doneWhen`** is true ([ADR-0008](../adr/0008-org-task-submit-cardinality.md); glossary **finished**). End a Job with a once-only closing Task when the chapter needs a terminal once beat; many leaves still must seal via **`doneWhen`**.

### Closing and the Open Domain

Expressions, Commit gates, Worklist and the stream list bind the **Open Domain** only ([ADR-0020](../adr/0020-org-open-domain.md)). An Org stream instance **closes in the Commit that finishes it**, by the same finished rule `/my` already uses (anchor Job instance finished, and every Job instance each `each` step selects finished), or in a Commit that [ends it early](#ending-work-early-onsubmitclose). That Commit stamps the instance's Job instances, their Submissions, and every entity those Submissions **minted**. An entity the instance only patched is never stamped with that close. Records written outside every stream instance stay open; this ADR gives no way to close them. Closing is final—no reopen.

Because `$domain` omits closed records, **counts and uniqueness over plant history undercount silently**. Do not encode running totals or “how many X ever” in expressions; numbered ids use [`number`](#entity-numbering-domainentitieskindnumber) ([ADR-0021](../adr/0021-org-entity-numbering.md)). Any other history rule needs a platform feature, not a Config expression.

**`repeatable: false` and Job `startsWhen`** (including `all`) quantify over **open** Job instances only. A closed instance no longer blocks starting another of the same Job.

Closing is checked only for the Commit's own instance, so Config must finish or end an instance through its own Tasks, and must not let the finished rule become true before the instance's work is over.

### Ending work early (`onSubmit.close`)

Use it when somebody decides that the work stops here and will never be finished, such as a rejected delivery. Name the outcomes under `stream`, and declare `close` on the Task where the decision is taken:

```yaml
stream:
  outcomes:
    rejected: {label: Rejected}
# ...
# a later Task of the anchor Job
- id: decide
  title: Accept or reject the delivery
  roles: [inspector]
  schema:
    type: object
    required: [decision]
    properties:
      decision: {type: string, title: Decision, enum: [accepted, rejected]}
      rejectionReason: {type: string, title: "Reason (needed to reject; rejecting ends the work)"}
  onSubmit:
    transform:
      - {op: patch, entity: delivery, id: $instance.id, set: {decision: $.decision}}
    close:
      outcome: rejected               # a key of stream.outcomes
      when: '$.decision = "rejected"' # JSONata
      reason: rejectionReason         # a field of this form
```

`when` is evaluated once, over the Domain after this Commit's transform. `$` is the submitted facts, and `$domain` and the transform's `as` names are bound as in the transform. On a first Task (the one that starts the instance) `$instance` is unbound: use `$` or an `as` name. An error in `when` refuses the Commit. When `when` holds and the reason is empty or only spaces, the Commit is refused with `reason-required` and the message is shown on that field. An ending Commit sends the person to the instance, whatever `onCommit` says. `onSubmit.http` still runs. What closing does is in [ADR-0020](../adr/0020-org-open-domain.md).

Validation refuses:

- a missing or empty `outcome`, `when` or `reason`, and any other key under `close`;
- `close` on a Task outside `stream.instance.job`, or on a Task with `onSubmit.passport`;
- an `outcome` that `stream.outcomes` does not declare, or a declared outcome without a `label`;
- a `when` that does not parse or reads `$domain.submissions`;
- a `reason` that is not a top-level `type: string` property of the Task schema, is a file, a Passport input or a choice (`enum`, `const`, `oneOf`, `anyOf`, `enumCatalogs`, `enumReads`), uses `allOf`, `if` or `$ref`, is left out of the facts (chrome, `submit: false`), has a `default`, or is listed under `derived`;
- `close` on a Task with `dynamicProperties`;
- an unknown key under `onSubmit` (known: `transform`, `http`, `passport`, `close`), with or without `close`.

How to use it:

- **Only for a final decision.** A decision that can be taken again, such as "on hold" or "request changes", is not an outcome. Keep the work open and gate it with `readyWhen` / `doneWhen`.
- **Evidence first.** A closed instance takes no uploads, so a Task that uploads evidence for the decision comes before the deciding Task.
- **Say it on the form.** The reason field's `title` or `description` says that it is needed for this decision and that the work then ends. It is not `required` in the schema, because other decisions need no reason. `initialData` cannot fill it: the form leaves it empty, so that the person who closes the work says why.
- **No guards downstream.** Later Tasks need no `readyWhen` against the rejected value.
- **A second try is a new instance.** The id of the ended one is not used again.
- **Keys are kept.** The stored value is the outcome key, and the label comes from the Active Config. A removed key is shown as it is.

### `openWhile` (entity kind)

An entity kind may declare `openWhile`, a boolean expression over that entity's facts (`$` is the entity; no `$variables`, no `$domain`). When the minting instance closes, each minted entity whose `openWhile` still holds stays **open and carried** (owned by the instance, still in `$domain`). It closes in the first later Commit that patches it and leaves `openWhile` false (or when the kind no longer declares `openWhile`). Evaluation is Commit-time only; a runtime error fails the Commit.

```yaml
domain:
  entities:
    container:
      fields: [weight, material, incomplete, …]
      openWhile: incomplete = true
```

### `doneWhen` (Task, required on `submit: many`)

Authored gate that makes a many leaf Worklist/stream **done** when true (glossary **doneWhen**; [ADR-0008](../adr/0008-org-task-submit-cardinality.md)). Same Domain bindings as **`readyWhen`**. Use entity Domain seals and set completion; `$domain.submissions` is rejected at validation.

Validate (`ValidateOrgConfig`): every `submit: many` Task **must** author **`doneWhen`** (reject missing); **`doneWhen`** on `submit: once` is **forbidden** (reject present). Once stays Submission-done only.

Two shapes (exactly one):

**Boolean Domain expression** — seal / flag. Feragame patterns in [`feragame-config.yaml`](../../server/internal/org/fixtures/feragame-config.yaml): `intake.register` on truck `fullyUnloaded`; `lot_processing.containerReg` on lot `status = "fullyProcessed"`.

```yaml
doneWhen: $lookup($domain.truck, $instance.id).fullyUnloaded = true
```

**Set completion** — keys `entity` / `where` / `each`. Means: at least one entity matching `where`, **and** every such entity satisfies `each`. Empty match → not done (platform owns non-empty; do not hand-write vacuous `$count = 0` traps). Feragame: `weigh` (`each: $exists(weight)`), `markProgress` (`each: progress = "done"`)—both over `pallet` where `lotId = $instance.id`.

```yaml
doneWhen:
  entity: pallet
  where: lotId = $instance.id
  each: $exists(weight)
```

### Empty once-only schema

When a `submit: once` Task collects no Submission facts—operator confirm via chrome, passport issue, and/or `onSubmit` transforms only—prefer an empty object schema:

```yaml
schema:
  type: object
  properties: {}
```

This is an **authoring convention**, not a platform validate: Config does not require empty `properties` for once-only Tasks. Author real properties when the operator must enter facts. Feragame examples: `intake.weightCheck`, `lot_processing.closeLot`, `lot_processing.lock`.

**Chrome vs schema confirmation:** a confirm-and-Commit beat that does not mint Domain facts from the form belongs in chrome and Task title/copy, not schema properties (no ack checkbox, no boolean the operator must tick). Schema stays empty; seals and passport freeze live on `onSubmit` transform / `passport`. [ADR-0007](../adr/0007-org-dpp-production.md) still requires an explicit Lock Task Commit—the chrome and title are the UX of that operator beat, not a substitute for the Lock leaf. Feragame: `lot_processing.closeLot` (chrome summary + transform seal) and `lot_processing.lock` (title/copy + transform + passport).

### `blockedReason` (Task, optional)

JSONata string evaluated when `readyWhen` is false; shown next to the `upcoming` Task on the `/app` timeline. Compile-checked at Config load; evaluation happens with Worklist projection.

### `recap` (Task, optional)

Optional overview table over a Domain entity kind ([ADR-0016](../adr/0016-org-task-recap-entities.md) server projection). Field names are validated against the kind's facts: `domain.entities.<kind>.fields` plus its `refs` keys (allowlist of names only — not JSON Schema). Reserved column `field: id` is the entity map key (`TaskRecapRow.key`); title defaults to `Id` when omitted. Optional `labelsFrom: <catalogId>` (plain catalog id string — not `{from,append}`) resolves string Domain fact keys to that catalog’s `label` in entity-mode cell scalars. Optional column `format: check` (v1 only value) tells `/app` to render a check for `true` and hide the mark for `false`/absent; other boolean columns keep check/X. Submission-mode (no authored `recap`) has neither option. To split rows by a catalog key, use the Task-level [`scope`](#scope-task-optional).

**Primary column convention:** the first column is always reserved `field: id` with a plant noun title for the entity kind (e.g. Feragame `Lotto` / `Bancale` / `Contenitore`). Do not put a scoping FK first (e.g. `lotId`, `truckId`). Never author `labelsFrom` on `id` — the platform rejects it.

```yaml
recap:
  entity: container
  columns:
    - field: id
      title: Contenitore   # plant noun; omit title → platform default Id
    - field: material
      title: Materiale
      labelsFrom: materials  # optional; string column, catalog must be a {key,label} list
    - field: weight
      title: Peso
    - field: incomplete
      title: Incompleto
      format: check         # optional; true → check, false/absent → empty
```

Rules when authored: `entity` must be a declared `domain.entities` kind that declares `fields` or `refs`; at least one column; each `columns[].field` must be one of the kind's facts (or be reserved `id`); no duplicate fields; unknown column keys are rejected. `labelsFrom` must name an existing list-of-`{key,label}` catalog and is rejected on reserved `id`. `format` accepts only `check`, cannot combine with `labelsFrom`, and is rejected on reserved `id`. Omit `labelsFrom` / `format` or set them to YAML null to leave the column unmapped / default-boolean; empty or non-string values when the key is present are parse errors. At projection: mapped string keys become label strings; unknown catalog keys stay raw; missing facts omit the cell; non-string values (including booleans) and columns without `labelsFrom` are unchanged; `format` is carried on `TaskRecapCol` for the SPA. Submission-mode recap does not use `labelsFrom` or `format`. Omit `recap` (or leave it empty) when the Task has no overview table.

### Required choices (Task form)

A multi-choice (`uniqueItems: true`, with the options in `items.enum` or as `items.oneOf` constants) listed in `required` needs at least one option in the form; write `minItems: 0` to let it stay empty. A required switch or checkbox only needs an answer, and may be sent as "no": for a consent that must be given, add `const: true`.

### File fields (Task form)

A **File field** ([ADR-0027](../adr/0027-org-task-form-files.md)) stores what a person uploads. One file, or several:

```yaml
photo: {type: string, format: file, title: Photo, accept: [image/*, application/pdf]}
reports:
    type: array
    title: Reports
    items: {type: string, format: file, accept: [application/pdf]}
    minItems: 1
    maxItems: 5
```

- **Where:** a property of the form, of a nested object, or of an object that is a list item. Anywhere else (`additionalProperties`, `if`/`then`/`oneOf`, a Task with `dynamicProperties`) the Config is refused, with the path in the message. A Task with `derived` cannot have a File field inside list items either: each recalculation rebuilds the rows, and a file still uploading in one would be lost. Outside list items the two work together.
- **`accept`** is optional; without it every type is taken. Entries are MIME types or `type/*`. The server decides the type from the content, so list what it can tell: the image formats (iPhone photos are `image/heic`), `application/pdf`, `text/csv`, `text/plain`, `application/json`, `application/zip`, the full MIME types of Office (old and new) and OpenDocument files, and the common audio and video formats (iPhone videos are `video/quicktime`). An exact type that the server never reports, such as `image/jpg`, is refused when the Config loads; the full list is `reportedTypes` in [`file_type.go`](../../server/internal/org/file_type.go). `image/*` also takes SVG, which is stored but only ever downloaded.
- **Required:** list the property in `required`; an empty list then counts as missing. `minItems` alone does not make a list required.
- **In transforms** the value is one object, `{fileId, name, type, size, sha256}`, or a list of them. Copy it whole (`photo: $.photo`): the file opens only where a Submission or an entity still holds its `fileId`.
- **`initialData` cannot fill a File field:** the form leaves it empty, because a file that a record already holds cannot be submitted again.
- `fileId` is reserved as a property name in every form, and a Commit that sends an object with that key outside a File field is refused.

### `scope` (Task, optional)

Task-level tab selector over a catalog. Picking a tab (a) filters the Task recap rows (entities, or Submissions without `recap`) whose `scope.field` fact equals the key and (b) fills the form field `scope.field` with that key and hides it.

```yaml
- id: containerReg
  submit: many
  scope:
    field: material      # form schema property the tab fills; also the entity (or Submission) fact it filters on
    from: materials      # catalog id: tab order, labels, palette color
  recap:
    entity: container
    columns:             # no column for scope.field — the tab already says it
      - {field: id, title: Contenitore}
      - {field: weight, title: Peso}
```

Rules: allowed only when `submit: many`; `field` and `from` are required non-empty strings and unknown keys are rejected; `from` must name a list-of-`{key,label}` catalog; `field` must be a top-level property of the Task `schema` and listed in schema `required`. With a `recap`, `field` must also be a fact of `recap.entity` (fields or refs) and no recap column may use it.

Runtime: `/app` renders one tab per catalog row at the top of the Task (catalog order, label, catalog `color` palette), including keys with no entity yet so the first one can be registered. The recap endpoint takes `scope=<key>` (missing, empty or unknown → first catalog key) and returns `scope: {field, active, options: [{key, label, palette?, count}]}`; rows are narrowed by the active key inside the server projection, before paging, and `count` is the whole-set size per key. The same narrowing applies to a submission-mode Task (a `scope` but no `recap`): Submission rows are matched on `facts[scope.field]` and carry per-tab counts. The endpoint always pages at a server-owned size (`org.TaskRecapPageSize`), newest first: an optional `offset` (clamped past the end) selects the page, `limit` is ignored, and the response carries `total` (rows in the active tab), `offset` and `limit`. `/app` paints the page it receives and reads the size from the response; it never re-pages or filters. The Task form bundle carries `scope: {field, options: [{key, label, palette?}]}` (same options as the recap, without `count`) so the form and its tabs work without a recap: `/app` takes the tabs from the bundle and overlays counts by key from the recap once it lands. The selection lives in one page-wide `?scope=` URL key: panels of Tasks sharing the catalog follow it, and a Task whose catalog lacks the key shows its first tab.

## Commit navigation (`onCommit`)

Per Task, optional `onCommit` keys control **server-side** post-Commit routing ([ADR-0006](../adr/0006-org-operator-worklist-home.md); glossary **Commit navigation**).

| Key             | Values                                      | Default   |
| --------------- | ------------------------------------------- | --------- |
| `navigation`    | `home` \| `overview` \| `advance` \| `stay` | `advance` |
| `advanceTarget` | bool                                        | `true`    |

- **`navigation`:** `advance` keeps role-eligible auto-advance on the Job instance; `home` / `overview` force that destination (`overview` maps to **home** on the wire); `stay` parks on the submitted Task (download links; many-submit loops typically stay) and Commit ships deferred **Continue**. When Commit is **`mint.startingNew`** with authored `stay`, the wire first returns **`task`** + same-Task minted form bundle so the client lands on the real Job instance; subsequent `none`+`stay` Commits park ([ADR-0006](../adr/0006-org-operator-worklist-home.md)).
- **`advanceTarget: false`:** never auto-advance to the next Task after this Commit. When nothing else is authored, land on **Worklist** home.

A Commit that [ends the instance early](#ending-work-early-onsubmitclose) ignores both keys.

The SPA follows Commit `navigation` only—it must not infer stay from links or invent navigate-from-stay to adopt a minted instance.
