# Org Domain is stored as records written in Mongo transactions

**Status:** proposed

Each Org stream's Domain is one Mongo document holding every entity, Submission and Job instance, and every Commit reads it whole and rewrites it whole. A synthetic Feragame history reaches Mongo's 16 MB document limit at about 230 trucks, a few months of plant work. Each Commit rewrites megabytes to persist a few hundred bytes. Measurements and the read-path inventory are in [`org-domain-storage.md`](../research/org-domain-storage.md) (answers [#293](https://github.com/CLOSERPROJECT/attesta/issues/293)).

**Decision:** an Org stream's Domain is stored as one record per entity, one per Submission and one per Job instance, plus a small per-stream head that holds the Domain revision. A Domain write is one Mongo multi-document transaction. It writes only the records the write changed and moves the head from revision r to r + 1. Mongo's write-conflict detection on the head replaces today's compare-and-swap on the whole document. Reads assemble the whole Domain in one snapshot-read transaction. Every deployment's Mongo runs as a replica set (one node is enough) so that transactions exist.

`DomainStore`'s interface does not change. `Get` still returns the whole Domain, because Config expressions bind all entity kinds and all Submissions (`$domain`) and Go projections read all Job instances. The store derives what a write changed from what `Update`'s callback appended: the one Submission, its `entitiesTouched`, and any new Job instance. `Put` replaces a stream's records inside one transaction.

**Locked:**

- Records per entity, Submission and Job instance, written in transactions.
- One revision per Org stream, kept in the head, +1 per write ([ADR-0015](0015-org-domain-change-feed.md)).
- A write persists only what it changed.
- The logical Domain stays one per Org stream ([ADR-0014](0014-org-config-as-stream.md)), and `$domain`'s shape is unchanged.
- Records hold no Config-evaluated state.
- Mongo runs as a replica set.

**May change without a new ADR:** collection and field names, indexes, Submission ordering keys, record batching, and any read cache keyed by Domain revision.

## Considered options

1. **Revision log on standalone Mongo.** One append-only record per write, uniquely keyed by revision, as the concurrency check, then idempotent materialization with a watermark and replay on read. Rejected. A unique insert gives ordering but not atomic visibility, so correctness rests on a hand-built healing protocol. Review found the protocol's holes:
   - A watermark advanced past a revision that is still being materialized hides that revision's changes from readers.
   - Baselines can resurrect deleted records.
   - With no retryable writes, a lost acknowledgement re-runs an already-applied Commit.

   A one-node replica set costs one `--replSet` flag, a one-time `rs.initiate()` and a connection-string change. That buys transactions and retryable writes.
2. **One document per stream instance.** Rejected. ADR-0014 rejected a Domain per instance, because plant-wide entities and rules belong to no single instance (carry-over containers, plant-wide id counters). Instance membership is evaluated from Config. The store would have to evaluate Config to place a record, breaking the dumb executor, or Commit would stamp instance ids that go stale when `each` selects differently. Every read would still need every instance document.
3. **A summary kept up to date as Submissions arrive.** Rejected as storage. The Domain still has to be stored somewhere. It persists Config-evaluated status, which [ADR-0018](0018-org-task-status-vocabulary.md) forbids, and goes stale on every Active Config change. Because readiness can be plant-wide, keeping summaries current costs the same evaluation as computing them. A cache keyed by Config version and revision may still sit in front of the stream list later.
4. **Move only Submissions out.** Submissions are 81% of the bytes, so this moves the ceiling to roughly 1,200 trucks, near where whole-Domain evaluation runs out of CPU and memory anyway. It is the cheapest way to defer. Rejected as the end state, for two reasons. Each Commit still rewrites every entity (13 MB at 1,000 trucks). And bounding the live Domain later (see Consequences) needs entities as queryable records, so this step would be redone.
5. **Compress the document, or store it as a GridFS blob.** Rejected. Compression only delays the limit, and decoding gets slower. GridFS keeps the whole rewrite on every Commit and has no concurrency check.

## Invariants

- **Dumb executor:** records are keyed by kind, id and revision, all already in the Domain. The store never evaluates Config.
- **Progress keys:** entity kinds and ids become field values, so they are stored verbatim and leave the `.`→`_` rewrite. Its decode turns every `_` into `.`. Top-level fact keys of entities and Submissions are still map keys (weigh Submissions key facts by pallet id `<lot>.<n>`). They keep `.`→`_` at write and are normalized on read, at today's seam. Nested fact keys stay unencoded, as today.

## Migration

1. **Guard release.** A release that refuses to read or write an `org_domains` document marked migrated ships first. A rolled-back binary then fails loudly instead of serving a frozen Domain.
2. **Migrating release.** The store migrates a stream lazily, on its first access, inside one transaction. It reads the old document (under 16 MB by construction), writes the records in array order, writes the head at the old revision, and marks the old document migrated. Documents written before revisions existed migrate to revision 1. Every process that opens the store goes through the same path, the seed CLIs included.

Rolling back past the migrating release needs a reverse export that must exist before release, and it only works while the stream would still fit in one document.

## Consequences

- Removes the 16 MB ceiling and the whole-document rewrite.
- Turning every Mongo into a replica set is an ops change for the Coolify compose, the local compose and dev scripts. It does not amend ADR-0015: change streams become possible, but the change feed stays in-process.
- **Cold reads get slower, not faster:** about 220,000 small records at 1,000 trucks cost more than decoding one 72 MB document. A revision-keyed cache can absorb repeat reads, but callers mutate shared maps, so a cached `Get` still pays a deep clone.
- **Not fixed:** evaluation still binds the whole Domain, so per-projection CPU and memory (decoding 1,000 trucks allocates about 450 MB) still grow with plant history. So does the Task form bundle, which ships every entity and Submission to the browser. Bounding this needs Config to say what a stream's live Domain is (for example, finished stream instances leaving `$domain`). That is Config law and needs its own ADR. Record storage is its precondition.
- The store relies on every Commit write appending exactly one Submission whose `entitiesTouched` names every entity it minted or patched. Tests must check the derived change against the next Domain.
