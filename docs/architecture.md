# Architecture

How Attesta’s seams connect. Vocabulary layers: [`GLOSSARY-MAP.md`](../GLOSSARY-MAP.md). Decisions: [`adr/`](adr/). Ops: README / QUICKSTART / DOCKER. This is not a file inventory or runbook.

## Two product surfaces

| Surface | UI | Runtime law | HTTP |
| --- | --- | --- | --- |
| **`/my`** | Go templates + HTMX + `web/` | Formata Streams in Mongo (catalog), **and** Org-backed streams via `server/internal/org` (Active Config + Domain) | `server/cmd/server` |
| **`/app`** | SvelteKit `app/` | Active Org Config + Domain, scoped to one **Org stream instance** | `app/` → `/api/org/*` → `server/internal/org` |

`/my` is the affiliated landing: Stream discovery, Org-backed stream dashboards, and Formata stream chrome. `/app` is the instance-scoped operator Worklist for an Org stream instance ([ADR-0014](adr/0014-org-config-as-stream.md)). Shared membership (Organization, Affiliation, roles) gates both; see root [`GLOSSARY.md`](../GLOSSARY.md).

Platform admin (`/admin`) and public home (`/`) stay on the `/my` shell. They are not the Org Worklist. The Platform stream catalog at `/admin/stages` opens Formata at `/admin/streams/<stream>/…` and Org-backed streams at `/admin/streams/org/<org>/<stream>/…` (Cerbos `platform_admin`)—see [ADR-0017](adr/0017-platform-admin-org-stream-seam.md). `/admin/streams` is where the Platform Admin names and publishes the calculated Streams of [ADR-0026](adr/0026-calculated-streams.md); `server/internal/streams` decides, `server/cmd/server` only renders and posts.

## Shell → Org executor → SPA

```text
browser
  ├─ /my/…          → cmd/server (Formata Streams + Org-backed stream catalog/dashboard/timeline
  │                      via org package: ListStreams, instances, ProjectStreamTimeline)
  ├─ /app/{stream}/… → cmd/server handleAppSPA → app/ build (or APP_DEV_SERVER)
  │                      └─ fetch /api/org/… → org.API (Gate = verified session
  │                           → OperatorIdentity from Affiliation; stream + instance scope)
  │                           └─ Load / Commit / QR / artifacts
  ├─ /admin/…       → cmd/server (platform admin; Cerbos platform_admin;
  │                      Formata /admin/streams/<stream>/…;
  │                      Org /admin/streams/org/<org>/<stream>/…)
  └─ /01/…/10/…/21/… → cmd/server Digital Link (Org DPP first, else Stream)
```

- **`cmd/server`** is the process shell: mux, Appwrite session, `/my` handlers (Formata and Org-backed), mounts `org.API`, serves `/app`.
- **`server/internal/org`** is the Org **dumb executor**: evaluates Active Config against Domain (Worklist projection, Commit, passport mint, HttpPort, stream instance/timeline projection). Plant open/close law lives in Config, not in Go or `app/` branches.
- **`app/`** is a dumb client: Draft is browser-local (ADR-0009); Domain writes only happen through Commit on `/api/org`. Routes are scoped to one Org stream instance.
- After Commit, the executor publishes the new **Domain revision** on an in-process, stream-scoped change feed; `/app` timelines subscribe per stream and refresh through the same Load path as after their own submit ([ADR-0015](adr/0015-org-domain-change-feed.md)).

## Calculated Streams

What the public sees as a Stream is calculated, never stored ([ADR-0026](adr/0026-calculated-streams.md)).

```text
org_active_config ─► org.PassportLinks ─► streams.Catalog ─┬─► /admin/streams  name, categorize, publish
stream_records ─────────────────────────►                  └─► /, /streams/{slug}  published only
                                                                 └─ finished products ◄─ org_dpps
```

- **`org.PassportLinks`** reads from the Active Configs which stage takes the Passports of which other stage.
- **`streams.Catalog`** joins linked stages into Streams, matches them to `stream_records` (name, description, sub-category, status and the map the Platform Admin confirmed) and decides what is public. A stage of an Organization that was not confirmed stays out of every public answer, counts included.
- **Admin surface** `/admin/streams` writes only through the Catalog. So does the demo seed (`server/config/streams.yaml`).
- **Public surface** `/` lists published Streams by sub-category and `/streams/{slug}` shows one with its finished products, which are the Passports of its last stages. A draft, a vanished Stream and an unknown address give the same 404.

## Shared infrastructure seams

```text
Appwrite ──session / teams / membership──► both /my and /app+/api/org
Cerbos   ──one PDP, split policies──────► Stream (substep, formata, org_admin, …)
                                         Org   (resource task / action commit)
Mongo    ──one DB, split collections────► Formata: processes, formata_*, GridFS
                                         Org:    org_domain_heads, org_domain_entities,
                                                 org_domain_submissions,
                                                 org_domain_job_instances,
                                                 org_configs, org_active_config,
                                                 org_dpps, org_submission_links,
                                                 org_uploads, GridFS org_files
                                                 (keys include stream; Active
                                                  Config and Domain are per
                                                  (org, stream))
                                         Streams: stream_records
```

Progress / entity keys with `.` are stored as `_` and normalized on read (same rule on Stream Process and Org Domain — see [`AGENTS.md`](../AGENTS.md)).

Organization role slugs (Appwrite) should align with Config role slugs where Cerbos checks membership.

## Where runtime law lives

```text
Seed / prepare
  ├─ Formata catalog (+ demo Stream instances)  → Formata /my runtime
  ├─ names of the demo Streams, after the Org Configs → streams.Catalog
  └─ Org Active Config + Domain per stream (+ identity) → Org runtime
         ▲
         │ authored plant payload (e.g. Feragame YAML with stream section)
         │ platform gates / onCommit / transforms → docs/agents/org-config-authoring.md
```

- Empty Formata catalog fails closed on the production path (no disk-YAML fallback for live Formata Streams).
- Org Active Config pins the Config version Domain is evaluated against, per **Org stream**.
- Feragame is one Organization’s Config/Domain **payload**, not platform ADR law.

## Dual passport, one Digital Link

Issuance is isolated; the public URL is shared.

```text
Commit (Org, Config passport)  → org_dpps  ─┐
Process done (Stream dpp.*)    → process   ─┼─► GET /01/{gtin}/10/{lot}/21/{serial}
                                            │      shell: Org identity hit first
                                            │      else Stream process Digital Link
                                            └─ shared untp helpers; stores stay apart
```

Org hit: Org HTML/credential/linkset; Stream-only extras (`/events`, process attachments) are not served on that branch. Detail: [`untp.md`](untp.md), ADR-0007.

### Passport trace

An Org Passport freezes its upstream inputs at issue ([ADR-0025](adr/0025-org-passport-chains.md)). `org.TracePassports` walks them into a DAG (breadth-first, deduped by Digital Link, so a shared ancestor is expanded once and referenced after; depth and node caps; missing upstream → placeholder). Surfaces:

- Public Org Passport page: an **Inputs** section (the upstream DAG, public) and a **Used in** section (direct consumers, shown only to signed-in members of the Passport's Org and to Platform Admin; the check lives in `cmd/server/org_dpp.go`, not in the trace).
- `GET /01/{gtin}/10/{lot}/21/{serial}/chain?direction=up|down&depth=n`: the same trace as JSON on the Org branch of the Digital Link dispatch. `up` is public; `down` is `403` for everyone else.
- `/api/org/passports` items carry `inputs` and `usedIn` for the `/app` Passports aside; that route is scoped to the caller's own Org.

Indexes in `org_dpps`: unique partial `(gtin, lot, serial)` for the Digital Link, and `(inputs.org, inputs.stream, inputs.subjectId)` for the downstream direction (`DPPStore.ListConsumers`, capped at 200). Upstream steps are `Get` by `(org, stream, subjectId)`.

## Public origin vs request origin

Absolute URLs the platform *emits* (invite/reset/verify, mail AbsoluteURL, Org `$qrEndpoint` for printed QR) use the configured **public origin** (`PUBLIC_BASE_URL`, hostname-only HTTPS in Coolify). Coolify’s port-suffixed `SERVICE_FQDN_ATTESTA_3000` is only for proxy routing to container `:3000` — its value may include `:3000` and must not be the public origin ([DOCKER.md](../DOCKER.md)).

**Request origin** (`requestBaseURL`: Host + forwarded proto) is for inbound-faithful links such as Digital Link / UNTP builders. Do not substitute it for `$qrEndpoint` or auth mail links when `PUBLIC_BASE_URL` is set.

## Adjacent seams (not the executor)

- **HttpPort** — Config-declared side effects after Commit; env sidecar (`ORG_HTTP_*`); artifact bytes via `/api/org/artifacts/` (ADR-0010). Not the passport issue path.
- **Org-admin / Formata** under `/my/…` — shared membership + Cerbos `org_admin_console` / `formata_builder` on the `/my` shell; still not `/app`.
- **Public origin** — configured absolute origin for QR + auth/mail; see above.

## Where to go next

| Need | Doc |
| --- | --- |
| Which glossary | [`GLOSSARY-MAP.md`](../GLOSSARY-MAP.md) |
| Platform decisions | [`adr/`](adr/) (format: [`adr/README.md`](adr/README.md)) |
| Org Config authoring | [`agents/org-config-authoring.md`](agents/org-config-authoring.md) |
| Feragame fixture | [`agents/feragame-fixture-authoring.md`](agents/feragame-fixture-authoring.md) |
| Digital Link / UNTP | [`untp.md`](untp.md) |
| Day-1 / Compose | [`QUICKSTART.md`](../QUICKSTART.md), [`DOCKER.md`](../DOCKER.md) |
