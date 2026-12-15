# Org entity ids come from Config-declared counters assigned at Commit

**Status:** accepted

Plants print progressive ids on labels and forms, and today Config builds them by counting the Domain. Feragame counts every truck ever, a client's lots of the day by id prefix, and every container. Under the Open Domain ([ADR-0020](0020-org-open-domain.md)) those counts see only open records and would mint duplicates. Each count already scans a whole kind, and two concurrent Commits that count the same number only collide at the duplicate-id check.

**Decision:** an entity kind may declare its numbering on the kind, `domain.entities.<kind>.number` with `bucket`, `field` and `id`.

- `bucket` is an expression over the new entity's facts and `$day`. Each distinct value has its own counter. With no bucket, the kind has one counter.
- At Commit, each mint of a numbered kind takes its bucket's next number `$n`, in the same Domain write that mints the entity ([ADR-0019](0019-org-domain-record-storage.md)). Concurrent Commits on one bucket conflict and retry like any Domain write. A failed or retried Commit consumes no number.
- `field`, when declared, receives `$n` as a fact, for example a client progressive. The transform may not set it.
- `id` is an expression over the entity's facts, `$n`, `$day` and `$yymmdd`, and its value is the entity's id. A `mint` or `mintMany` of a numbered kind may not carry its own `id`. Validation rejects it. An `as` alias sees the assigned id.
- Numbers are never reused. Counters never go back, entities are never deleted, and an id is fixed at mint, so correcting a fact does not renumber.
- `$day` is the minting Commit's date, which is the entity's creation day ([ADR-0020](0020-org-open-domain.md)). `$yymmdd` is its compact form.
- `$next.<kind>` lets chrome preview the number a mint would get from the current draft. It never reserves one, so the Commit may get a later number.

**Plant time zone.** Org Config declares a required `timezone` (an IANA name). `$today`, `$day`, `$yymmdd` and History days are computed in it, in every binding where they appear. A plant day is a legal date on transport forms and labels, and a silent UTC default would put night work on the wrong day. Changing the zone affects later mints and History grouping; assigned ids never change.

**Past buckets** are kept. A mint reads only its own bucket, so old buckets cost nothing at evaluation. Pruning buckets whose day has passed may come later without a new ADR.

**Locked:** numbering is declared once per entity kind. It is assigned at Commit in the Domain write, never reused, and numbered mints carry no id. The plant time zone is required and governs every day.

**May change without a new ADR:** key and variable spelling, the shape of `$next`, the counter record's shape, and pruning past buckets.

## Considered options

1. **Keep count-based id expressions.** Rejected. They are wrong under the Open Domain, scan a kind per mint, and surface races as duplicate-id errors.
2. **A counter op in transforms.** Rejected. Numbering is a property of the kind. Every mint site would restate it and could disagree. A per-transform override would amend this ADR if a plant ever needs two schemes for one kind.
3. **Opaque ids (ULIDs).** Rejected. Plants need human progressives that restart per day or per client.
4. **The store evaluates the bucket.** Rejected. The store stays dumb: the Commit evaluates `bucket` and `id`, and the store only increments a counter keyed by kind and bucket value inside the transaction.

## Consequences

- Feragame truck ids restart daily (`261102-1`, `-2`, …). Tests that assert ids change with the fixture.
- `$today` is bound everywhere, including chrome, where today it is unbound.
