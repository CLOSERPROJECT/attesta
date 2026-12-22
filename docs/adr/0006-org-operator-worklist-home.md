# `/app` instance home is a single Worklist act-now list

Operators need a place to act next without a second rule engine or a list of finished work. Legacy multi-band homes and overview-as-handoff fight that. Discovery and finished work live on `/my` ([ADR-0014](0014-org-config-as-stream.md)).

**Decision:** Everyone lands on `/my`. `/app` is scoped to one **Org stream instance**; its home is one **act-now** Worklist for that instance: viewer **`todo`** Tasks and **Can start** Jobs. Working a Task uses the Task route. After Commit, the server chooses the next destination (`task` | `home` | `stay`, including authored Config overrides); a Commit that ends the instance with an outcome ([ADR-0020](0020-org-open-domain.md)) leads `home` whatever Config authors, and offers no next Task. Commit navigation **`home`** means that instance home—the SPA follows that outcome only—no Worklist re-walk and no inferring stay from links. Authored **`stay`** parks form UX (many-recap / Continue) once the client is on a real Job instance; when Commit was **`mint.startingNew`**, the server first returns **`task`** with a same-Task form bundle for the minted id so the SPA adopts that address without inventing navigate-from-stay—later `none`+stay Commits park. Home Load ships viewer-scoped Worklist chrome; Task form bundles hydrate on Task open or Commit advance. readyWhen stays Commit-path law ([ADR-0005](0005-org-worklist-server-projection.md)). **Archive** and **Job instance overview** are removed for Org streams; the `/app` instance timeline and Past instances on the stage page under `/my` replace them. Task-group hubs remain out of this Decision.

**Amended by [ADR-0008](0008-org-task-submit-cardinality.md):** multi-pass same-form work uses `submit: many` (+ stay), not Task groups; many-submit history may appear under act-now rows.

**Amended by [ADR-0014](0014-org-config-as-stream.md):** landing, instance-scoped home, and removal of Archive / overview for Org streams as above.

**Amended by [ADR-0018](0018-org-task-status-vocabulary.md):** act-now Task status word is `todo`.

**Amended by [ADR-0028](0028-remove-the-formata-runtime.md):** Org is the only stream runtime, so this home is the only one for working a stream instance.

**Amended by [ADR-0020](0020-org-open-domain.md):** where a Commit that ends the instance early leads.

**Considered options:** (1) Four home bands + overview handoff — rejected: home is act-now only. (2) Keep Archive / overview for Org streams — rejected: the `/app` timeline and Past instances cover finished work. (3) Always stay on overview for role handoff — rejected: handoff is the next viewer’s act-now list. (4) Role-blind client filtering from Org Config — rejected (ADR-0005). (5) SPA re-derives post-Commit destination from Worklist — rejected. (6) Domain calendar Archive hierarchy — rejected. (7) `/app` as the operator landing — rejected (ADR-0014).

**Rejected:** In progress/Completed on instance home; overview as the timeline; inventing stay from HTTP links; SPA inventing navigate-from-stay to adopt a minted Job instance; treating `/app` (unscoped) as the affiliated landing.
