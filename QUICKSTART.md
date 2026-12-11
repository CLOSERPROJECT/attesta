# Quick Start

Ordered local-dev recipe for this checkout. Product overview → [README.md](README.md). Compose services, Coolify, lifecycle detail → [DOCKER.md](DOCKER.md).

## Prerequisites

- Docker + Docker Compose 2.24.4+
- Go 1.25+
- Bun (pinned via mise; also installs Node for tooling that shells out to `node`)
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
cp .env.example .env
```

Ports and Compose identity live in gitignored `.env.worktree` (written once by `mise run start`; later edits are preserved). Appwrite runtime credentials after prepare live in `.env.appwrite`.

## Local checkout settings

Copy `.env.example` to `.env` in each checkout. Startup writes `.env.worktree` only when missing, preserving any existing ports and Compose project. View the assigned URLs with `bash scripts/worktree-env.sh print`.

## Start infrastructure

```bash
mise run start
```

Brings up this checkout’s Compose project (MongoDB, Cerbos, Appwrite, Mailpit, …) and runs `attesta prepare` when `ATTESTA_SEED` is set (worktree-env default: `true`).

Use `mise run start:docker` to build and run the full stack on `DOCKER_APP_PORT`
without hot reload. Docker reuses unchanged build layers.

`mise tasks ls` shows everyday commands; `mise tasks ls --hidden` includes maintenance tasks.

`mise run start` is infrastructure-only; host app processes come from `mise run dev` below.

Stop / reset / purge / orphan GC for this checkout: see [DOCKER.md](DOCKER.md). After `mise run reset` or `mise run purge`, the next start can re-apply the Go demo seed when credentials exist.

## Bootstrap Appwrite

Preferred: with `ATTESTA_SEED=true`, `mise run start` / `mise run start:docker` run `attesta prepare --policy=worktree` (wait → bootstrap → empty-only seed by value). Prepare writes checkout-scoped `.env.appwrite` (`APPWRITE_PROJECT_ID` / `APPWRITE_API_KEY`) for the server. Soft-skips when bootstrap cannot finish yet; re-run `mise run start` after credentials exist, or run `mise run seed`.

Console defaults when unset: `admin@appwrite.example.com` / `admin@appwrite.local`.

Manual console fallback (stack already up):

1. Open the Appwrite console (`APPWRITE_CONSOLE_URL` from `bash scripts/worktree-env.sh print`).
2. Create the first console account.
3. Create the Attesta project.
4. Create an API key for Attesta.
5. Create the `org-assets` storage bucket.
6. Put `APPWRITE_PROJECT_ID` / `APPWRITE_API_KEY` in `.env`, or let prepare write `.env.appwrite`.
7. Re-run `mise run start` (or `mise run seed`) so the empty-only Go seed can apply.

Invite / reset / verify links use `PUBLIC_BASE_URL` (from worktree-env / compose) plus fixed paths; if unset, they use the request host. Inspect mail on `MAILPIT_UI_URL` from the same print command.

## Run the app

```bash
mise run dev
```

Starts infrastructure (via `mise run start`), then hot-reloads the Go server, Vite (`web`), and SvelteKit `/app` on this checkout’s ports.

## Open the demo

Print this checkout’s URLs and ports:

```bash
bash scripts/worktree-env.sh print
```

Use the printed values (do not assume `:3000` / `:80` / `:8025` on every worktree):

| Surface              | Env key                                       |
| -------------------- | --------------------------------------------- |
| Attesta (host-dev)   | `PORT` → `http://localhost:${PORT}/`          |
| Vite HMR             | `VITE_PORT`                                   |
| SvelteKit `/app` HMR | `APP_PORT`                                    |
| Appwrite console     | `APPWRITE_CONSOLE_URL`                        |
| Mailpit              | `MAILPIT_UI_URL`                              |
| Containerized app    | `DOCKER_APP_PORT` (after `mise run start:docker`) |

After login, the stream picker is `/my`. Stream routes live under `/my/streams/{workflowKey}/...` (legacy `/w/` and `/org-admin/` return 404). Platform admin (when enabled): `/admin`. API docs: `/docs`.

## Seed

Demo data comes only from the Go seed (`attesta seed` / `ATTESTA_SEED`). Product boot does not auto-load Feragame or wipe Domain.

- Empty-only (default): `mise run seed` / prepare seed skips identity/taxonomy/catalog rewrite while the marker org exists, but still applies org SeedDemo (prunes retired Feragame stream keys; refreshes Active Config; stages Domain only when missing/empty).
- Rewrite: `mise run seed --replace` (wipes and rebuilds org Domain + passports). After Org Config-as-Stream, re-seed — there is no migration of old `org_*` rows.
- Identity: org `feragame`, all-roles `admin@feragame.com`, plus `administration@feragame.com`, `logistic@feragame.com`, `line@feragame.com` (password = email). Existing stacks need `--replace` once to pick up new users. Everyone lands on `/my` (stream dashboard), then opens a truck into `/app`.
- Domain + Active Config: same seed sets feragame-config as Active on stream key `pv-recovery` (from the fixture), drops any other Active Config/Domain under org `feragame`, and, when Domain is missing/empty or `--replace` is used, rebuilds a staged Domain for that stream. No harness `/api/runs` snapshot PUT.
- Staged Domain (parallel-truck demo): two active trucks — truck A with one finished lot (DPP issued) and one open lot mid-weigh; truck B still in intake. Truck B's "Apri lotto" shows line busy while A's lot is open.
- Feragame scopes (skip Formata; always run; prune retired streams under org `feragame`, then write the fixture stream):
  - `mise run seed:feragame-config` — Active Config + wipe Domain empty (no Appwrite)
  - `mise run seed:feragame-domain` — Config + staged Domain
  - `mise run seed:feragame-identity` — Feragame Appwrite + Config + empty Domain
  - `mise run seed:feragame-full` — Appwrite + Config + staged Domain
  - `--keep-domain` on config/identity only: refresh Active Config for the fixture stream without touching that stream's Domain (retired streams still pruned)
- If the marker org exists but Feragame Domain is still empty (pre-staging seed), run `mise run seed --replace` or `mise run seed:feragame-full` once.
- Memory-backed Domain clears on server restart; re-run `mise run seed` (or `mise run seed:feragame-full` / `--replace`) after a Memory-backed restart if you need the fixture again. Normal host-dev with Mongo uses durable Domain stores.

See `attesta seed --help` (via `mise run seed -- --help`).

## Migration notes

- Existing Mongo-backed sessions are not migrated. After Appwrite credentials are configured, users must log in again through Appwrite.
- Existing Mongo invite and password-reset tokens are not migrated. Re-issue any still-needed invite or reset from the Appwrite-backed Attesta flows.
- Cutting over an existing demo dataset: migrate organizations, roles, and active users into Appwrite before relying on `/my/organization/*`.

## Tests

```bash
mise run test    # unit suite (Go + worktree scripts + CSS lint + /app unit)
mise run cover   # same suite with >= 90% Go coverage gate (override with COVER_MIN)
```

Integration (needs Compose Mongo/Cerbos):

```bash
mise run test:integration
```

## Optional DPP

Digital Link / UNTP behavior: [README.md](README.md) (Digital Product Passport) and [docs/untp.md](docs/untp.md).
