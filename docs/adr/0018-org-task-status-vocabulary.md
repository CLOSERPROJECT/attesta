# Org Task statuses are one five-word vocabulary across Worklist and timeline

The Org Worklist and the `/my` timeline named the same Task states differently (`actionable` | `available` | `unavailable` | `done` on the server; `available` | `pending` | `locked` | `idle` | `done` on the timeline), so one state had up to four names and `available` meant opposite things per layer.

**Decision:** One projected vocabulary is shared by the server Worklist, the timeline DTO, `/my` and `/app`: **`todo`** (ready, and the viewer’s Config role may complete it), **`active`** (ready, but for another role), **`upcoming`** (not ready: readyWhen or startsWhen false, no Submission history), **`idle`** (`submit: many`, ≥1 Submission, not ready, **doneWhen** false), **`done`** (once has a Submission, or many **doneWhen** true). A closed Org stream instance ([ADR-0020](0020-org-open-domain.md)) has only two of them: **`done`** for a Task that has a Submission (also `submit: many`, whatever its **doneWhen** says) or is done by the rule above, else **`upcoming`**. The Worklist emits `idle` itself, so there is no Worklist→timeline status mapping. Statuses are projections, never persisted. **orgActionable** stays a flag, true exactly when status is `todo`; **forMyRole** is unchanged.

**Amends [ADR-0005](0005-org-worklist-server-projection.md), [ADR-0006](0006-org-operator-worklist-home.md) and [ADR-0008](0008-org-task-submit-cardinality.md):** their status words are rewritten to this vocabulary, and `idle` is a Worklist status.

**Amended by [ADR-0020](0020-org-open-domain.md):** Task statuses on a closed Org stream instance.

**Amended by [ADR-0028](0028-remove-the-formata-runtime.md):** these are the only Task statuses, since no second runtime keeps its own.

**Considered options:** (1) Keep the split server/timeline names — rejected: one state, several names, and `available` contradicting itself across layers. (2) Rename Formata statuses too — rejected: out of scope; Formata stays as is (a display-only rename would have been possible). (3) `others` or `ready` for the other-role state, keeping `active` for the viewer’s — rejected: `others` says whose, not that the work is current; operators read “To do” as theirs and “Active” as live work, with the role pill saying whose. (4) Keep `idle` out of the Worklist — rejected: the Worklist already carries per-instance Submission counts and `done` already depends on history, so a second translation layer buys nothing.

**Consequences:** One status switch per surface instead of a mapping; retired words must not reappear in Org code, copy or docs.
