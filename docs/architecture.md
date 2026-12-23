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

## The server code

Start at [`server/cmd/server/main.go`](../server/cmd/server/main.go): `parts` lists what the server is made of, `assemble` puts it together, and the tests build their server with it. Then [`routes.go`](../server/cmd/server/routes.go): every address, and who gets in. `cmd/server` only starts and connects, serves the `/app` build and the API docs, and imports the packages under `server/internal` below. No package imports `cmd/server`.

| Package | Answers | Hides | Imports |
| --- | --- | --- | --- |
| `stages` | `/my`, one Stage's page, and the same read-only for the Platform Admin, with its catalog | Act now, History and Past instances views | `access`, `affiliation`, `identity`, `org`, `page`, `palette`, `taxonomy`, `untp` |
| `public` | the home, one Stream's page, Passports at their Digital Links, the DID document | what anybody may see, the map of a Stream | `access`, `identity`, `org`, `page`, `signing`, `streams`, `taxonomy`, `untp` |
| `admin` | the Platform Admin console at `/admin` | Organizations, naming and publishing Streams, categories | `access`, `affiliation`, `identity`, `localized`, `org`, `organization`, `page`, `public`, `slug`, `stages`, `streams`, `taxonomy` |
| `organization` | the Org admin console at `/my/organization`, and Organization logos | roles, members, join requests, logo forms | `access`, `affiliation`, `identity`, `page`, `slug` |
| `onboarding` | `/my/onboarding`, and leaving an Organization | what an unaffiliated person can ask for and take back | `access`, `affiliation`, `identity`, `page`, `untp` |
| `account` | sign in and up, email confirmation, invitations, password reset; the account menu | the forms and the Turnstile check | `access`, `affiliation`, `identity`, `page` |
| `access` | who a visitor is and who may come in; the guards of the route rows | session cookies, the Cerbos console questions, where sign-in lands | `affiliation`, `identity`, `page`, `router`, `slug` |
| `page` | how every server page is drawn, in the visitor's language | templates, messages, frame, breadcrumbs, page numbers, flash, error answers | `affiliation`, `identity`, `slug` |
| `affiliation` | who belongs to which Organization, and what waits for whom | join and creation requests, invitations, leaving, their store | `identity`, `mail`, `mongoport`, `slug` |
| `org` | the Org **dumb executor**: Load, Commit, Passports, timelines, `/api/org` | Config evaluation, Domain storage, Cerbos task checks | `palette`, `publicorigin`, `sse`, `untp` |
| `streams` | the calculated Streams and which are public | how Stages are linked and matched to stored names | `localized`, `org`, `slug` |
| `taxonomy` | Categories and Sub-categories | their order and store, the refusal to delete one in use | `localized`, `mongoport`, `slug`, `streams` |
| `identity` | people, sessions, Organizations, memberships, roles, logos | Appwrite | `palette`, `slug` |
| `demo` | the `prepare` and `seed` commands (`demo.Prepare`, `demo.Seed`) | every demo fixture | `identity`, `localized`, `mongoenv`, `org`, `page`, `publicorigin`, `signing`, `slug`, `streams`, `taxonomy` |
| `router` | a table of rows: address, methods, audience, checks | how checks and wrong methods are ordered | none |
| `mail` | sending a message | the mail server | `publicorigin` |
| `mongoenv` | opening the database | where the environment says it is | none |
| `mongoport` | the few Mongo calls a store needs | the driver | none |
| `publicorigin` | the configured absolute origin | how it is read and checked | none |
| `signing` | signing a text with Attesta's key, checking one, the DID document | the keys, the DID, the JWS format | none |
| `localized` | text people edit in several languages | the fallback between them | none |
| `palette` | the hue names a role may use | the list | none |
| `slug` | a typed name as part of an address | the rules | none |
| `sse` | Server-Sent Events | the response format | none |
| `untp` | Digital Link paths, credential and linkset formats | the wire formats | none |

`access/accesstest`, `identity/identitytest`, `page/pagetest` and `signing/signingtest` are for tests: sign-in through the real guards, a fake Appwrite, real pages, and new keys.

## Server → Org executor → SPA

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
                                         Consoles: org_admin_console, platform_admin_console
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
                                         Server: categories, sub_categories, join_requests,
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
                                                HTML, signed credential, JSON or linkset
```

`server/internal/public` looks the Passport up by GTIN, lot and serial; `server/internal/untp` builds the public formats. Detail: [`untp.md`](untp.md), [ADR-0007](adr/0007-org-dpp-production.md).

### Signed Passports

[ADR-0030](adr/0030-signed-passports.md) decides how a Passport is signed: with Attesta's key, in the Commit that issues it, over a text that is then stored and served unchanged. It also says what to do when the key or the web address changes. `server/internal/signing` holds the keys, which come from the settings of the deployment, or in a checkout from the test key that prepare makes, and `/.well-known/did.json` publishes the public ones. `org.TaskCommitter` signs through its `Signer`, which is nil without a key, and checks the signed inputs of a new Passport through its `Signatures`. The text is in `DPPRecord.Signed`, which no JSON of the record holds; `server/internal/public` serves it at `?format=jwt`.

### Passport trace

An Org Passport freezes its upstream inputs at issue ([ADR-0025](adr/0025-org-passport-chains.md)). `org.TracePassports` walks them into a DAG (breadth-first, deduped by Digital Link, so a shared ancestor is expanded once and referenced after; depth and node caps; missing upstream → placeholder). Surfaces:

- Public Org Passport page: an **Inputs** section (the upstream DAG, public; on a signed Passport it holds only the direct inputs that the signed text names, and the DAG follows as "Where the inputs come from", marked as not covered by the signature) and a **Used in** section (direct consumers, shown only to signed-in members of the Passport's Org and to Platform Admin; the check lives in `server/internal/public`, not in the trace).
- `GET /01/{gtin}/10/{lot}/21/{serial}/chain?direction=up|down&depth=n`: the same trace as JSON. `up` is public; `down` is `403` for everyone else.
- `/api/org/passports` items carry `inputs` and `usedIn` for the `/app` Passports aside; that route is scoped to the caller's own Org.

Indexes in `org_dpps`: unique partial `(gtin, lot, serial)` for the Digital Link, and `(inputs.org, inputs.stream, inputs.subjectId)` for the downstream direction (`DPPStore.ListConsumers`, capped at 200). Upstream steps are `Get` by `(org, stream, subjectId)`.

## Public origin vs request origin

Absolute URLs the platform *emits* (invite/reset/verify, mail AbsoluteURL, Org `$qrEndpoint` for printed QR, the addresses in Passport credentials and linksets) use the configured **public origin** (`PUBLIC_BASE_URL`, hostname-only HTTPS in Coolify). Coolify’s port-suffixed `SERVICE_FQDN_ATTESTA_3000` is only for proxy routing to container `:3000` — its value may include `:3000` and must not be the public origin ([DOCKER.md](../DOCKER.md)).

**Request origin** (`page.RequestOrigin`: Host + forwarded proto) counts only when no public origin is set, because whoever asks can choose the Host. `Site.Origin` makes that choice. Nothing signed may take an address from a request ([ADR-0030](adr/0030-signed-passports.md)).

## Adjacent seams (not the executor)

- **HttpPort** — Config-declared side effects after Commit; env sidecar (`ORG_HTTP_*`); artifact bytes via `/api/org/artifacts/` (ADR-0010). Not the passport issue path.
- **Org admin console** at `/my/organization/…` — `server/internal/organization`, behind Cerbos `org_admin_console`; not `/app`.
- **Public origin** — configured absolute origin for QR, auth/mail and Passport addresses; see above.

## Where to go next

| Need | Doc |
| --- | --- |
| Which glossary | [`GLOSSARY-MAP.md`](../GLOSSARY-MAP.md) |
| Platform decisions | [`adr/`](adr/) (format: [`adr/README.md`](adr/README.md)) |
| Org Config authoring | [`agents/org-config-authoring.md`](agents/org-config-authoring.md) |
| Feragame fixture | [`agents/feragame-fixture-authoring.md`](agents/feragame-fixture-authoring.md) |
| Digital Link / UNTP | [`untp.md`](untp.md) |
| Day-1 / Compose | [`QUICKSTART.md`](../QUICKSTART.md), [`DOCKER.md`](../DOCKER.md) |
