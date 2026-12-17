# Org Worklist is server-projected; SPA does not re-gate

Operator chrome needs startsWhen and readyWhen. Copying those rules into the SPA would create a second rule body beside Cerbos-authoritative Commit.

**Decision:** Go evaluates Submission relations and Task readyWhen into a viewer-scoped **Worklist** on org Load and Commit. Load is keyed by **(org, stream, Org stream instance)** ([ADR-0014](0014-org-config-as-stream.md)); the Worklist is always filtered to that instance. The SPA reads Task statuses (`todo` | `active` | `upcoming` | `idle` | `done`) and Job `canStart`; it must not re-implement startsWhen, readyWhen, or “mine” eligibility. Path availability is only done or not done (platform Unlock / Worklist `locked` removed; Config rejects `unlockFrom`). `upcoming` (and `idle` for a many Task with history) means readyWhen false (visible, not navigable); when readyWhen passes, role eligibility splits `active` (handoff) vs `todo` (this viewer). Load/Commit do not ship full Domain or Org Config; server-evaluated display chrome the SPA cannot invent is projected, and live draft/operator chrome may stay client-side. Worklist may stamp act-now nest hints (`expanded` for todo/active); nest Collapsible open (first paint, Show-all sticky) is SPA Timeline presentation, not Worklist law ([ADR-0023](0023-worklist-expanded-act-now.md)). A `submit: once` Task becomes `done` after Submission on the instance (Domain reads fill forms but do not reopen Worklist status).

**Amended by [ADR-0006](0006-org-operator-worklist-home.md):** home Load is lazy for Task form bundles; post-Commit navigation is server-directed.

**Amended by [ADR-0008](0008-org-task-submit-cardinality.md):** `submit: many` stays readyWhen-gated; a single Commit does not finish it—Worklist/stream **done** follows authored **doneWhen**.

**Amended by [ADR-0014](0014-org-config-as-stream.md):** Load key and Worklist scope as above.

**Amended by [ADR-0018](0018-org-task-status-vocabulary.md):** the status words above are the shared Worklist and timeline vocabulary.

**Amended by [ADR-0020](0020-org-open-domain.md):** Task form bundles bind only the Open Domain and ship no Submissions.

**Amended by [ADR-0023](0023-worklist-expanded-act-now.md):** `expanded` stays act-now only; nest Collapsible open is Timeline presentation.

**Rejected:** Production TypeScript copies of startsWhen/readyWhen; a parallel viewer-id list beside status; shipping full Domain or Org Config for the SPA to re-project; stamping `expanded` from forMyRole or projected children.
