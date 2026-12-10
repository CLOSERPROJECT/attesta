# Platform Admin Org stream seam

Affiliated operators discover and work Org streams on `/my` and `/app` ([ADR-0014](0014-org-config-as-stream.md)). Platform Admin needs the same Org-backed streams without borrowing affiliation (`AccountUser.OrgSlug`) or a side-channel org cookie. **Decision:** Platform Admin Org surfaces live under `/admin/streams/<org>/<stream>/…` (Org stream instances under that path); org is path-scoped on that contract; auth is Cerbos `platform_admin`. `/my` and `/app` remain the affiliated operator surfaces under ADR-0014.

**Amends [ADR-0014](0014-org-config-as-stream.md):** Platform Admin Org access is path-scoped under `/admin`, not affiliation-scoped `/my`/`/app`.

**Rejected:** `attesta_org_scope` cookie as org resolution for Platform Admin; long-term Platform Admin use of `/my/streams/org-{org}--{stream}` as the Org admin surface.
