# Quick Start

Ordered local-dev recipe for this checkout. Product overview → [README.md](README.md). Compose services, Coolify, lifecycle detail → [DOCKER.md](DOCKER.md).

## Prerequisites

- Docker + Docker Compose 2.24.4+
- Go 1.25+
- Bun (pinned via mise)
- [mise](https://mise.jdx.dev/installing-mise.html)

Install the pinned tools with mise:

```bash
mise trust
mise install
```

## Clone and env

```bash
git clone https://github.com/CLOSERPROJECT/attesta
cd attesta
mise trust
mise install
mise run checkout:init
```

`checkout:init` ensures `.env` (from the primary checkout when present, otherwise `.env.example`), writes `.env.checkout` ports/Compose identity if missing, and prints URLs. It is idempotent and never overwrites. An older `.env.worktree` is renamed to `.env.checkout` on first use. Appwrite runtime credentials after prepare live in `.env.appwrite`.

Linked Cursor/git worktrees run the same init via `.cursor/worktrees.json`. `services:up`, `dev`, and `docker` all run `checkout:init` first, so any of them works on a fresh checkout.

## Everyday commands

| Task | What it does |
| --- | --- |
| `mise run checkout:init` | Prepare this checkout (no Docker) |
| `mise run checkout:info` | This checkout's ports, URLs, Compose project |
| `mise run services:up` | Dependency services in Docker (Mongo, Appwrite, Cerbos, Mailpit, org-http) |
| `mise run services:down` | Remove service containers/networks; keep data |
| `mise run services:status` / `services:logs` | Service status / logs |
| `mise run dev` | Host hot reload (runs `services:up` first) |
| `mise run docker` | Attesta itself in Docker too (no host hot reload) |
| `mise run check` | Script tests, web lint, `/app` unit tests, Go tests |
| `mise run seed` | Demo fixture seed: categories, Organization 1 to 3, Feragame, plus every Org Config under `server/internal/org/fixtures/chains/` (one demo admin `<org>@demo.attesta.test` per org) |

Task names are `<noun>:<verb>`. `mise tasks ls` shows the daily set; `mise tasks ls --hidden` adds the pieces: `services:wipe`, `services:rebuild`, `services:prune`, and per-surface `server:*`, `web:*`, `app:*`, `templates:*`, `scripts:test`.

## Services

```bash
mise run services:up
```

Brings up this checkout’s Compose project after `checkout:init`, and runs `attesta prepare` when `ATTESTA_SEED` is set (checkout default: `true`).

```bash
mise run docker
```

Builds and runs Attesta with its services on `DOCKER_APP_PORT` without hot reload. Docker reuses unchanged build layers.

Mongo runs as a one-node replica set initiated by its healthcheck. If Mongo won't start or the app cannot reach it, run `mise run services:wipe`.

Stop / wipe / prune: see [DOCKER.md](DOCKER.md). After `mise run services:wipe`, the next `services:up` can re-apply the Go demo seed when credentials exist.

## Bootstrap Appwrite

Preferred: with `ATTESTA_SEED=true`, `mise run services:up` / `mise run docker` run `attesta prepare --policy=worktree` (wait → bootstrap → empty-only seed by value). Prepare writes checkout-scoped `.env.appwrite` (`APPWRITE_PROJECT_ID` / `APPWRITE_API_KEY`) for the server. Soft-skips when bootstrap cannot finish yet; re-run `mise run services:up` after credentials exist, or run `mise run seed`.

Console defaults when unset: `admin@appwrite.example.com` / `admin@appwrite.local`.

Manual console fallback (stack already up):

1. Open the Appwrite console (`APPWRITE_CONSOLE_URL` from `mise run checkout:info`).
2. Create the first console account.
3. Create the Attesta project.
4. Create an API key for Attesta.
5. Create the `org-assets` storage bucket.
6. Put `APPWRITE_PROJECT_ID` / `APPWRITE_API_KEY` in `.env`, or let prepare write `.env.appwrite`.
7. Re-run `mise run services:up` (or `mise run seed`) so the empty-only Go seed can apply.

Invite / reset / verify links use `PUBLIC_BASE_URL` (from `checkout:info` / compose) plus fixed paths; if unset, they use the request host. Inspect mail on `MAILPIT_UI_URL` from the same command.

## Test key for Passports

Prepare also makes `.env.signing` with a test key, so that the Passports of a checkout are signed ([ADR-0030](docs/adr/0030-signed-passports.md)). It never writes over the file, and makes none when `PASSPORT_SIGNING_KEY` is set. This key is always a test key. With `PASSPORT_SIGNING_KEY_USE=live` and no `PASSPORT_SIGNING_KEY`, the server and the seed stop. Git and Docker images leave the file out.

- The server and the seed print the name of the key at start. It begins with the address, for example `did:web:localhost%3A3000#test-…`. If the two names differ, the server cannot check the seeded Passports: run `mise run seed -- --replace`.
- `mise run docker` listens on another port than `mise run dev`, so it is another address. Seed again after switching. `mise run seed` always signs for the address of `mise run dev`; for `mise run docker`, wipe the services and start it again.
- The key works for `http://localhost:<port>` and for `https://` with a host name. With another `PUBLIC_BASE_URL`, such as an IP address, it is not used and Passports are issued unsigned. The log says so.
- To work without signatures, empty `.env.signing` but keep the file. To get a new key, delete it, run `mise run services:up` and seed again.

## Run the app

```bash
mise run dev
```

Starts services (via `mise run services:up`), then hot-reloads the Go server, Vite (`web`), and SvelteKit `/app` on this checkout’s ports.

## Open the demo

Print this checkout’s URLs and ports:

```bash
mise run checkout:info
```

Use the printed values (do not assume `:3000` / `:80` / `:8025` on every checkout):

| Surface              | Env key                                       |
| -------------------- | --------------------------------------------- |
| Attesta (host-dev)   | `PORT` → `http://localhost:${PORT}/`          |
| Vite HMR             | `VITE_PORT`                                   |
| SvelteKit `/app` HMR | `APP_PORT`                                    |
| Appwrite console     | `APPWRITE_CONSOLE_URL`                        |
| Mailpit              | `MAILPIT_UI_URL`                              |
| Containerized app    | `DOCKER_APP_PORT` (after `mise run docker`)   |

After login, `/my` lists the stages of your organization. Each one is at `/my/streams/{stream}/`, and its instances open in `/app`. Platform admin (when enabled): `/admin`. API docs: `/docs`.

## Seed

Demo data comes only from the Go seed (`attesta seed` / `ATTESTA_SEED`). Product boot does not auto-load Feragame or wipe Domain.

- Empty-only (default): `mise run seed` / prepare seed skips the identity and taxonomy rewrite while the marker org exists, but still applies org SeedDemo (prunes retired stream keys of the seeded orgs; refreshes every Org Config set Active Config; stages a short Feragame plan (3 plant days ending today, Europe/Rome) only when Domain is missing/empty; a populated Domain stays untouched).
- Signatures: Passports from before the test key stay unsigned until you seed with `--replace`. A live key never signs demo Passports.
- Rewrite: `mise run seed -- --replace` (wipes and rebuilds org Domain + passports, and starts the stream names over). After Org Config-as-Stream, re-seed — there is no migration of old `org_*` rows.
- Domain storage: the Domain lives in `org_domain_*` record collections (ADR-0019) and needs the replica-set Mongo. Stacks seeded before that change hold their Domain in `org_domains`, which is no longer read and can be dropped: re-seed with `mise run seed -- --replace` (or `mise run services:wipe`).
- Entity numbering (ADR-0021): numbered kinds keep their counters beside the Domain in `org_domain_counters`. A Domain staged before numbering has numbered entities but no counters, so new mints would restart at 1 and can collide with old ids. Reseed the Config and the Domain together (`mise run seed -- --feragame-domain`, or `--replace`).
- Open Domain closing stamps (ADR-0020): Domain records gain `instance` / `closedAt`. A Domain staged before closing has no stamps, so every truck stays “open” forever and `$domain` never drops history. Reseed Config + Domain together after that change (`mise run seed -- --feragame-domain`, or `--replace`); Config-only refresh is not enough when containers gained `openWhile`.
- Org Config requires `timezone` (plant time zone). Stored Configs from before that field leave `$today` unbound: re-seed with `mise run seed -- --feragame-config` (or `--replace`).
- Identity: org `feragame`, all-roles `admin@feragame.com`, plus `administration@feragame.com`, `logistic@feragame.com`, `line@feragame.com` (password = email). Existing stacks need `--replace` once to pick up new users. Everyone lands on `/my`, opens the stage, then opens a truck into `/app`.
- Domain + Active Config: same seed sets feragame-config as Active on stream key `pv-recovery` (from the fixture), drops the streams of org `feragame` that are no longer in the Org Config set, and, when Domain is missing/empty or `--replace` is used, rebuilds a staged Domain for that stream. No harness `/api/runs` snapshot PUT.
- Plan flags (valid with `--feragame-domain`, `--feragame-full` or `--replace`): `--days N` (default 3; ends on `--to`; use `--days 30` for a full month), `--to YYYY-MM-DD` (last plant day, default today), `--rng N` (default fixed, so equal flags stage equal activity). With these flags, `--days 0` stages the small two-truck matrix below instead of the planned window (`--to`/`--rng` are then ignored), e.g. `mise run seed -- --feragame-domain --days 7` or `--days 0`. Plain `mise run seed`, prepare and `services:up` always stage the short default; they take no plan flags.
- Staged Domain, `--days 0` (parallel-truck demo): two active trucks — truck A with one finished lot (DPP issued) and one open lot mid-weigh; truck B still in intake. Truck B's first pesa ("Pesa bancali") stays available while A's lot is open (per-truck exclusivity).
- Public streams: the seed names and publishes the demo streams listed in [`server/config/streams.yaml`](server/config/streams.yaml), so the home (`/`) is not empty. It does so only while no stream has a name; `--replace` first removes every name given at `/admin/streams`. Feragame targets leave them alone. An entry that matches no calculated stream or sub-category stops the seed.
- Feragame targets (leave the categories and Organization 1 to 3 alone; always run; prune retired streams under org `feragame`, then write the fixture stream):
  - `mise run seed -- --feragame-config` — Active Config + wipe Domain empty (no Appwrite)
  - `mise run seed -- --feragame-domain` — Config + staged Domain (3 plant days by default; `--days` / `--to` / `--rng`)
  - `mise run seed -- --feragame-identity` — Feragame Appwrite + Config + empty Domain
  - `mise run seed -- --feragame-full` — Appwrite + Config + staged Domain (same plan flags)
  - `--keep-domain` on config/identity only: refresh Active Config for the fixture stream without touching that stream's Domain (retired streams still pruned)
- If the marker org exists but Feragame Domain is still empty (pre-staging seed), run `mise run seed -- --replace` or `mise run seed -- --feragame-full` once.
- Memory-backed Domain clears on server restart; re-run `mise run seed` (or `mise run seed -- --feragame-full` / `--replace`) after a Memory-backed restart if you need the fixture again. Normal host-dev with Mongo uses durable Domain stores.

See `attesta seed --help` (via `mise run seed -- --help`).

## Migration notes

- Existing Mongo-backed sessions are not migrated. After Appwrite credentials are configured, users must log in again through Appwrite.
- Existing Mongo invite and password-reset tokens are not migrated. Re-issue any still-needed invite or reset from the Appwrite-backed Attesta flows.
- Cutting over an existing demo dataset: migrate organizations, roles, and active users into Appwrite before relying on `/my/organization/*`.

## Tests

```bash
mise run check             # script tests + web lint + /app unit + Go tests
mise run server:coverage   # Go tests with the >= 90% gate CI enforces (override with COVER_MIN)
```

Integration (needs `services:up`):

```bash
mise run server:test:integration
```

## Optional DPP

Digital Link / UNTP behavior: [README.md](README.md) (Digital Product Passport) and [docs/untp.md](docs/untp.md).
