# Architecture

How Attesta’s seams connect. Vocabulary layers: [`GLOSSARY-MAP.md`](../GLOSSARY-MAP.md). Decisions: [`adr/`](adr/). Ops: README / QUICKSTART / DOCKER. This is not a file inventory or runbook.

## Surfaces

There is one stream runtime, `server/internal/org`: it evaluates an Organization's Active Org Config against its Domain. The surfaces differ in what they show and in how they reach it.

| Surface | Who | UI | HTTP |
| --- | --- | --- | --- |
| **`/my`** | Affiliated users | Go templates + HTMX + `web/` | `server/internal/stages` calls the `org` package |
| **`/app`** | Affiliated users, one **Org stream instance** at a time | SvelteKit `app/` | `app/` → `/api/org/*` → `server/internal/org` |
| **`/admin`** | Platform Admin | Go templates | `server/internal/admin` |
| **`/`**, **`/streams/{slug}`**, **`/01/…`** | Everyone | Go templates | `server/internal/public` |

`/my` is the landing: it lists the Organization's Stages, and `/my/streams/{stream}/` shows the instances of one. Opening an instance leads to its Worklist in `/app` ([ADR-0014](adr/0014-org-config-as-stream.md)). Shared membership (Organization, Affiliation, roles) gates both; see root [`GLOSSARY.md`](../GLOSSARY.md).

The Platform stage catalog at `/admin/stages` opens each Stage at `/admin/streams/org/<org>/<stream>/…`, read-only (Cerbos `platform_admin`). `server/internal/stages` draws these; the console around the catalog is `server/internal/admin`. See [ADR-0017](adr/0017-platform-admin-org-stream-seam.md). `/admin/streams` is where the Platform Admin names and publishes the calculated Streams of [ADR-0026](adr/0026-calculated-streams.md); `server/internal/streams` decides, `server/internal/admin` only renders and posts.

## Shell → Org executor → SPA

```text
browser
  ├─ /my/…          → internal/stages (Stages and their Org stream pages, via the org package;
  │                      an instance address redirects to /app)
  ├─ /app/{stream}/… → cmd/server appSPA → app/ build (or APP_DEV_SERVER)
  │                      └─ fetch /api/org/… → org.API (Gate = verified session
  │                           → OperatorIdentity from Affiliation; stream + instance scope)
  │                           └─ Load / Commit / QR / artifacts
  ├─ /admin/…       → internal/admin (platform admin; Cerbos platform_admin;
  │                      one Stage at /admin/streams/org/<org>/<stream>/… is
  │                      drawn by internal/stages)
  └─ /, /streams/…, /01/… → internal/public (published Streams; issued
                         Passports at their Digital Link)
```

- **`cmd/server`** only starts and connects. `main.go` lists what the server is made of and puts it together; the tests build their server with the same function, `assemble`. `routes.go` is the route table: every address, and who gets in. The rest is `settings.go` (what main reads from the environment), `wiring.go` (database, Org records, `org.API` with its gate), `app_spa.go` (serves `/app`) and `docs.go` (the API docs).
- **`server/internal/page`** draws every server page in the visitor's language: messages and templates, the frame around each page, breadcrumbs, page numbers, flash messages, error answers, and the role options and request rows that several areas show. Each area hands over the template functions only it needs. `page/pagetest` draws the real pages in tests.
- **`server/internal/identity`** is everything that talks to Appwrite: people, sessions, Organizations, memberships, roles, logos and the project's runtime keys. `identity/identitytest` is its fake.
- **`server/internal/access`** knows who a visitor is and who may come in: the session cookies of members and of the Platform Admin, the questions to Cerbos about the two consoles, the guards that make the rows of the route table, and where somebody lands after signing in. `access/accesstest` lets the tests of an area sign in through the real guards.
- **`server/internal/account`** is how somebody gets in: the pages for signing in and up, confirming the email, accepting an invitation and resetting a password, and the Turnstile check on the forms. It also gives every page the account menu and the marks for requests that wait. Its rows stay in `routes.go`.
- **`server/internal/stages`** is the stage pages: `/my` with its home bands, one Stage with its Act now, History and Past instances, and the same Stage read-only for the Platform Admin, whose catalog it also builds. It tells the site whether work waits for the visitor. Its rows stay in `routes.go`.
- **`server/internal/public`** is what anybody may read: the home with the published Streams, the page of one Stream with its finished products, and the Passports at their Digital Links. It also draws the map of a Stream, which `/admin/streams` shows too. Its rows stay in `routes.go`.
- **`server/internal/organization`** is the Org admin console at `/my/organization`: the profile, roles and members of one Organization, and the join requests it decides. It also serves the logo of any Organization and reads the logo of the forms that bring one, for `/admin` too. Its rows stay in `routes.go`.
- **`server/internal/admin`** is the Platform Admin console at `/admin`: the Organizations and the requests to create one, the naming and publishing of calculated Streams, the categories, and the catalog of Stages. Its rows stay in `routes.go`.
- **`server/internal/onboarding`** is `/my/onboarding`, for who belongs to no Organization yet: the invitations to answer, asking to join one or for a new one, and taking that back. It also serves leaving an Organization. Its rows stay in `routes.go`.
- **`server/internal/demo`** is behind the `prepare` and `seed` commands: it readies Appwrite and writes the demo organizations, people, taxonomy, Org Configs, demo work and public stream names. Its interface is `demo.Prepare` and `demo.Seed`; the server never calls it.
- **`server/internal/affiliation`** decides who belongs to which Organization: join and creation requests with their store, invitations, leaving, and which of these wait for somebody.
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
Cerbos   ──one PDP──────────────────────► Org:    task (commit, upload)
                                         Shell:  org_admin_console, platform_admin_console
Mongo    ──one DB, split collections────► Org:    org_domain_heads, org_domain_entities,
                                                 org_domain_submissions,
                                                 org_domain_job_instances,
                                                 org_domain_counters,
                                                 org_configs, org_active_config,
                                                 org_dpps, org_submission_links,
                                                 org_uploads, org_uploaders,
                                                 GridFS org_files
                                                 (keys include stream; Active
                                                  Config and Domain are per
                                                  (org, stream))
                                         Streams: stream_records
                                         Shell:  categories, sub_categories, join_requests,
                                                 organization_creation_requests
```

Progress / entity keys with `.` are stored as `_` and normalized on read (see [`AGENTS.md`](../AGENTS.md)).

Organization role slugs (Appwrite) should align with Config role slugs where Cerbos checks membership.

## Where runtime law lives

```text
Seed / prepare
  ├─ Organizations, users, categories  → Appwrite, taxonomy
  ├─ Org Active Config + Domain per stream → Org runtime
  └─ names of the demo Streams, after the Org Configs → streams.Catalog
         ▲
         │ authored plant payload (e.g. Feragame YAML with stream section)
         │ platform gates / onCommit / transforms → docs/agents/org-config-authoring.md
```

- Org Active Config pins the Config version Domain is evaluated against, per **Org stream**.
- Feragame is one Organization’s Config/Domain **payload**, not platform ADR law.

## Passport and Digital Link

```text
Commit of the Passport lock Task → org_dpps → GET /01/{gtin}/10/{lot}/21/{serial}
                                                HTML, credential or linkset
```

The shell looks the Passport up by GTIN, lot and serial; `server/internal/untp` builds the public formats. Detail: [`untp.md`](untp.md), [ADR-0007](adr/0007-org-dpp-production.md).

### Passport trace

An Org Passport freezes its upstream inputs at issue ([ADR-0025](adr/0025-org-passport-chains.md)). `org.TracePassports` walks them into a DAG (breadth-first, deduped by Digital Link, so a shared ancestor is expanded once and referenced after; depth and node caps; missing upstream → placeholder). Surfaces:

- Public Org Passport page: an **Inputs** section (the upstream DAG, public) and a **Used in** section (direct consumers, shown only to signed-in members of the Passport's Org and to Platform Admin; the check lives in `server/internal/public`, not in the trace).
- `GET /01/{gtin}/10/{lot}/21/{serial}/chain?direction=up|down&depth=n`: the same trace as JSON. `up` is public; `down` is `403` for everyone else.
- `/api/org/passports` items carry `inputs` and `usedIn` for the `/app` Passports aside; that route is scoped to the caller's own Org.

Indexes in `org_dpps`: unique partial `(gtin, lot, serial)` for the Digital Link, and `(inputs.org, inputs.stream, inputs.subjectId)` for the downstream direction (`DPPStore.ListConsumers`, capped at 200). Upstream steps are `Get` by `(org, stream, subjectId)`.

## Public origin vs request origin

Absolute URLs the platform *emits* (invite/reset/verify, mail AbsoluteURL, Org `$qrEndpoint` for printed QR) use the configured **public origin** (`PUBLIC_BASE_URL`, hostname-only HTTPS in Coolify). Coolify’s port-suffixed `SERVICE_FQDN_ATTESTA_3000` is only for proxy routing to container `:3000` — its value may include `:3000` and must not be the public origin ([DOCKER.md](../DOCKER.md)).

**Request origin** (`requestBaseURL`: Host + forwarded proto) is for inbound-faithful links such as Digital Link / UNTP builders. Do not substitute it for `$qrEndpoint` or auth mail links when `PUBLIC_BASE_URL` is set.

## Adjacent seams (not the executor)

- **HttpPort** — Config-declared side effects after Commit; env sidecar (`ORG_HTTP_*`); artifact bytes via `/api/org/artifacts/` (ADR-0010). Not the passport issue path.
- **Org admin console** at `/my/organization/…` — `server/internal/organization`, behind Cerbos `org_admin_console`; not `/app`.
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
