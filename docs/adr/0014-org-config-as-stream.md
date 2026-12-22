# Org Config as Stream

Org Config work needs Stream-shaped discovery and timelines without a Domain per truck or plant law in the executor. **Decision:** each Org Config file is one **Org stream** with its own Active Config version and Domain; an **Org stream instance** is a filtered view over that Domain, anchored on one **anchor Job** instance (plus Job instances its `each` selects)—not a Domain of its own. Affiliated operators: `/my` catalogs and dashboards their Organization's Org streams; everyone lands on `/my`; `/app` routes are scoped to one Org stream instance. Streams of the same org are isolated and do not share entities. Isolation holds across orgs too: a stream never reads another stream's Domain, only the issued Passports its Config declares as inputs ([ADR-0025](0025-org-passport-chains.md)). Platform Admin Org surfaces are path-scoped under `/admin` ([ADR-0017](0017-platform-admin-org-stream-seam.md)), not affiliation-scoped `/my`/`/app`.

**Amends [ADR-0005](0005-org-worklist-server-projection.md):** Load is keyed by (org, stream, Org stream instance); the Worklist is always filtered to that instance.

**Amends [ADR-0006](0006-org-operator-worklist-home.md):** `/app` is no longer the operator landing; Commit navigation `home` means the instance home. Archive and Job instance overview are removed for Org streams—the `/app` instance timeline and Past instances on the stage page replace them.

**Amends [ADR-0011](0011-org-qr-resolve.md):** QR resolve is stream-scoped and may jump the operator to another Org stream instance of the same stream.

**Amended by [ADR-0017](0017-platform-admin-org-stream-seam.md):** Platform Admin stream access is under `/admin/streams/org/<org>/<stream>/…`, with the catalog at `/admin/stages` and `platform_admin` auth—not `AccountUser.OrgSlug`, cookies, or `/my`.

**Amended by [ADR-0028](0028-remove-the-formata-runtime.md):** Org streams are the only kind of stream an operator works on, each at `/my/streams/<stream>/`.

**Considered options:** (1) Domain per stream instance — rejected: plant-wide rules (carry-over containers, plant-scoped ids) need one Domain per stream. (2) Run Org plants on the Formata runtime — rejected: the Org executor stays a dumb Config evaluator. That runtime is gone since ADR-0028. (3) Plant-wide `/app` timeline — rejected: every operator route is instance-scoped; cold QR jumps into the right instance.

**Rejected:** Sharing entities across streams of the same org; carrying over the features dropped in ADR-0028.
