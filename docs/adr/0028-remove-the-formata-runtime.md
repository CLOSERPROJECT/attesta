# Remove the Formata runtime

**Status:** accepted

Attesta ran two stream runtimes. **Formata**, the older one, ran one shared blueprint across several Organizations. **Org** runs one Org Config per Organization. They shared routes, types and templates, so every change to one had to be read against the other. Org now covers work that crosses Organizations through Passport inputs ([ADR-0025](0025-org-passport-chains.md)), and the 20 Formata stream definitions have been converted to Org Configs.

**Decision:** The Formata runtime is removed, and Org is the only stream runtime. The deployed data is fake, so nothing is exported or migrated, and old links, printed Digital Links included, stop working. With one runtime left, a Stage is at `/my/streams/{key}`, without a prefix that says which runtime it uses.

**Dropped for good:**

- changing the form of one substep for a single instance (substep override)
- ending a stream instance early
- the downloads `files.zip`, `notarized.json` and `merkle.json`
- `/events` on Digital Links
- the Builder, and creating, cloning, editing or deleting a Stream in the app
- `/api/catalog`, whose only known user was the Builder

**What Org does instead:**

- File fields in Task forms are in place ([ADR-0027](0027-org-task-form-files.md)).
- Closing work early with a reason ([ADR-0020](0020-org-open-domain.md)), recording the role someone acted in ([ADR-0029](0029-what-a-submission-records.md)), saying why a Commit was refused, and signed Passports ([ADR-0030](0030-signed-passports.md)) are Org features of their own. They are not ports of the Formata code.

**Consequences:**

- Org Configs change only from outside the app; today only `attesta seed` writes them, from the set built into the binary. Editing them in the app needs a new decision.
- The removed exports were the only attempt to prove that a record was not changed. A signed Passport takes their place, for what the Passport says and not for the rest of the record.
- A flow across Organizations has no single owner or blueprint. Each Organization describes its own Stage, and the whole is calculated ([ADR-0026](0026-calculated-streams.md)).

**Considered options:** (1) Keep Formata, isolated in its own package — rejected: the shared pages and routes would still need both cases, and someone would have to maintain a runtime nobody should start new work on. (2) Migrate Formata instances into Org Domains — rejected: the data is fake, and the two models do not match, since a Formata instance is one record that several Organizations share. (3) Redirect old links — rejected: there would be no page to send them to, and no real product carries one.

**Supersedes** [ADR-0001](0001-stream-presentation-edit-without-purge.md).

**Amends** [ADR-0002](0002-affiliation-gate.md), [ADR-0006](0006-org-operator-worklist-home.md), [ADR-0014](0014-org-config-as-stream.md), [ADR-0017](0017-platform-admin-org-stream-seam.md) and [ADR-0018](0018-org-task-status-vocabulary.md), which no longer describe a second runtime.

**Amended by** [ADR-0030](0030-signed-passports.md): what stands in for the removed exports.
