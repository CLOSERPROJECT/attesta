# Platform Admin stream seam

Affiliated operators discover and work streams on `/my` and `/app` ([ADR-0014](0014-org-config-as-stream.md)). Platform Admin needs the streams of every Organization without borrowing affiliation (`AccountUser.OrgSlug`) or a side-channel org cookie. **Decision:** Platform Admin stream pages live under `/admin`, the Organization is part of the path, and auth is Cerbos `platform_admin`.

- `/admin/stages` is the Platform stream catalog: the Org streams of every Organization.
- `/admin/streams/org/<org>/<stream>/…` is one Org stream, with its instances under that path.
- `/admin/streams` lists the calculated Streams of [ADR-0026](0026-calculated-streams.md), each at `/admin/streams/calculated/<ref>`.

`/my` and `/app` remain the affiliated operator surfaces under ADR-0014.

**Amends [ADR-0014](0014-org-config-as-stream.md):** Platform Admin stream access is under `/admin`, not affiliation-scoped `/my`/`/app`.

**Amended by [ADR-0026](0026-calculated-streams.md):** `/admin/streams` lists the calculated Streams, and the Platform stream catalog is at `/admin/stages`, as above.

**Amended by [ADR-0028](0028-remove-the-formata-runtime.md):** Org is the only stream runtime, so every stream under `/admin` belongs to one Organization or is calculated.

**Rejected:** `attesta_org_scope` cookie as org resolution for Platform Admin; Platform Admin use of `/my/streams/…` with the Organization packed into the stream key.
