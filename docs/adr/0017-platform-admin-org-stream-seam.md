# Platform Admin stream seam

Affiliated operators discover and work streams on `/my` and `/app` ([ADR-0014](0014-org-config-as-stream.md)). Platform Admin needs both Formata (multi-party) and Org-backed streams without borrowing affiliation (`AccountUser.OrgSlug`) or a side-channel org cookie. **Decision:** Platform Admin stream detail lives under `/admin/streams/…` with kind-shaped paths: Formata (multi-org) at `/admin/streams/<stream>/…`; Org streams at `/admin/streams/org/<org>/<stream>/…` (instances under that path). Org is path-scoped on the Org contract; auth is Cerbos `platform_admin`. The Platform stream catalog is at `/admin/stages`; `/admin/streams` lists the calculated Streams of [ADR-0026](0026-calculated-streams.md), each at `/admin/streams/calculated/<ref>`. `/my` and `/app` remain the affiliated operator surfaces under ADR-0014.

**Amends [ADR-0014](0014-org-config-as-stream.md):** Platform Admin stream access is under `/admin/streams/…` (Formata key path; Org under `/admin/streams/org/<org>/…`), not affiliation-scoped `/my`/`/app`.

**Amended by [ADR-0026](0026-calculated-streams.md):** `/admin/streams` lists the calculated Streams, and the Platform stream catalog is at `/admin/stages`, as above.

**Rejected:** `attesta_org_scope` cookie as org resolution for Platform Admin; long-term Platform Admin use of `/my/streams/org-{org}--{stream}` as the Org admin surface; stuffing Formata under a fake `<org>` segment.
