# Org expressions bind the Open Domain; an instance closes in the Commit that finishes or ends it

**Status:** accepted

Every Config expression binds the whole Domain, so evaluation and the Task form bundle grow with plant history ([ADR-0019](0019-org-domain-record-storage.md), Consequences), though plants only act on open work.

**Decision:** Config expressions bind the **Open Domain**: the records of open Org stream instances, plus plant-scoped records that were never closed. History, Passports and a closed instance's timeline read closed records by query. The store filters on a closing stamp and never evaluates Config.

**Closing.** An Org stream instance closes in one of two Commits. One is the Commit after which it is finished: its anchor Job instance and every Job instance its `each` steps select are finished, the rule `/my` already shows as done. The other is a Commit whose Task declares that the instance ends there, before the work is finished (below). In the same Domain write, the closing Commit stamps as closed the instance's Job instances, their Submissions, and every entity those Submissions minted. Closing is a Commit's recorded outcome, like a Submission, not a status: never recomputed on read or on a Config change, so [ADR-0018](0018-org-task-status-vocabulary.md) holds. Membership is evaluated once, when closing, so it cannot go stale (ADR-0019, option 2).

- **Carried entities.** An entity kind may declare `openWhile`, a predicate over one entity's facts. A minted entity whose `openWhile` holds when its instance closes stays open as a plant-scoped record. It closes in the first later Commit that touches it and leaves `openWhile` false.
- An entity closes with the instance that minted it, never with one that only patched it.
- A closed record is absent from `$domain`, so a Commit patching it fails as for a missing id.
- Records written outside every Org stream instance stay open; this ADR gives no way to close them.
- **No reopening.** A closed instance is read-only everywhere, Platform Admin included, however it was closed. Corrections after closing need their own ADR.

**Ending early.** Work that is rejected will never be finished. A Task may declare the condition under which its Commit ends the instance, the outcome, and the form field where the person writes why.

- Only a Task of the anchor Job may declare it, and never a Task that issues a Passport.
- The condition is evaluated once, in that Commit, over the Domain as the Commit leaves it. It is never recomputed.
- An error in the condition, or a missing reason, refuses the Commit and stores nothing. Closing is final, so the platform does not guess.
- The stamps and the carried entities are the same as for a finished instance. Rows that were not finished close too.
- The outcome, the reason and the person's name are kept on the anchor's Job instance alone. The label shown for the outcome comes from the Active Config.
- When the same Commit also finishes the instance, the declared outcome is kept.
- The Commit sends the person to the instance, whatever `onCommit` says, and offers no next Task.

**History is a read-side filter, not closing.** History reads entities of its kind, open or closed, and keeps those its own `closedWhen` accepts, whether or not a Passport was issued. Its rows view pages them newest first by creation time, and its totals view reads a plant-day range of creation days ([ADR-0022](0022-org-entity-refs-and-measures.md)). Closing has the instance's grain; History has the entity's. An entity can count in History while its instance is open and still reads it (a Feragame lot, whose truck's `each` row, weight check and one-open-lot rule read it until the truck ends).

**No Submissions in expressions.** `$domain.submissions` is removed from every binding, and [ADR-0008](0008-org-task-submit-cardinality.md)'s advice becomes law. The Task form bundle stops shipping Submissions ([ADR-0005](0005-org-worklist-server-projection.md)). Go projections (Recap, timeline, path availability, startsWhen) keep reading Submissions by address.

**Entity creation time.** The platform stamps each minted entity with its Commit's time. It is platform metadata outside facts, never patched and never Config-evaluated. History days and entity numbering ([ADR-0021](0021-org-entity-numbering.md)) derive from it.

**Locked:** everything above: the Open Domain as the only binding, closing by the Commit that finishes or ends the instance, the outcome on the anchor alone, minting ownership and `openWhile`, History's separate filter, no Submissions in expressions, creation time outside facts.

**May change without a new ADR:** key names, the stamp's storage shape, indexes, how closed records are queried, and a Config guard that delays closing past finished.

**Amended by** [ADR-0022](0022-org-entity-refs-and-measures.md): History's read and the Act now card. The stream page shows named measures over declared entity refs, and Act now shows the open instances that need the viewer now or later.

**Amends** [ADR-0019](0019-org-domain-record-storage.md) (reads, written records), [ADR-0008](0008-org-task-submit-cardinality.md), [ADR-0005](0005-org-worklist-server-projection.md), [ADR-0006](0006-org-operator-worklist-home.md) (where the closing Commit leads) and [ADR-0018](0018-org-task-status-vocabulary.md) (Task statuses on a closed instance).

## Considered options

1. **A `close` transform op on the Task that ends an instance.** Rejected. The last Task is not fixed: a Feragame truck ends with its weight check or its last lot's lock, in either order. Each would need a guard that re-derives finished, which the platform already computes. An op closing a carried container cannot tell whether the lot that minted it still needs it for its Passport snapshot. Ending early is not this op. The op had to say when work is *finished*, which no single Task knows. A declared early end says that somebody decided to stop, and the Task where that is decided is fixed and known to the Config author.
2. **A `closedWhen` evaluated at read time.** Rejected. Finding open instances would evaluate every instance ever recorded on every read, the cost this ADR removes, and the store would evaluate Config.
3. **Close each entity on its own (a lot at its lock).** Rejected: its open instance still reads it.
4. **A History-closed stamp at Commit, filtered by the store.** Rejected. The store would have to evaluate History's `closedWhen` or freeze it at Commit, and a Config change would strand the stamp. History stays a read-side filter; reconsider only on measured thrash of its root reads.

## Consequences

- Expressions over plant history undercount silently. Count-based ids move to [ADR-0021](0021-org-entity-numbering.md). Any other rule over history (uniqueness, running totals) needs a platform feature, not an expression.
- startsWhen `all` quantifies over open Job instances.
- Closing is checked only for the Commit's own instance, so Config must finish or end an instance through its own Tasks. Because closing is final, Config must not let an instance be finished before its work is over.
- Closed does not mean that every Task was done. A reader must not work out the state of a closed instance from its Tasks: the outcome on the anchor says whether it was ended early.
- A second try is a new instance. An ended one issues no Passport for the work it stopped, and Passports issued in it earlier stay. Its Passport inputs are not reserved ([ADR-0025](0025-org-passport-chains.md)), so another instance may take the same ones.
- The closing Commit stamps every record of the instance once (about 230 for a Feragame truck).
