# Docker Compose and Coolify

Compose and Coolify/deploy reference for Attesta. For day-1 local setup (clone, `mise run checkout:init` / `services:up` / `dev`, Appwrite prepare/seed), use [QUICKSTART.md](QUICKSTART.md). Product overview and host env vars live in [README.md](README.md) and `.env.example`.

All Docker-related files live under `deployment/`. Scripts under `scripts/` remain the source of truth; this doc caches layout and gotchas.

## Services

Local stack: `deployment/docker-compose.local.yaml` (includes the Coolify base and a local override). Host ports come from `.env.checkout` (defaults shown below).

### MongoDB

- **Image**: `mongo:7.0`, run as a one-node replica set `rs0`; the healthcheck initiates it and reports healthy once a primary is elected
- **Host port**: `${MONGODB_PORT:-27017}` → 27017; host processes connect with `mongodb://localhost:${MONGODB_PORT:-27017}/?directConnection=true` because the member name `mongodb` only resolves inside Docker
- **Auth**: disabled for local demo

### Cerbos

- **Image**: `ghcr.io/cerbos/cerbos:0.50.0`
- **Host port**: `${CERBOS_PORT:-3592}` → 3592
- **Config**: `cerbos/config/config.yaml`
- **Policies**: `cerbos/policies/*.yaml`

### Appwrite

- **Baseline**: `deployment/docker-compose.coolify.yaml`
- **Local override**: `deployment/docker-compose.local-override.yaml`
- **Env template**: `deployment/appwrite/.env.appwrite.example`
- **Purpose**: identity, teams, memberships, labels, and org asset storage

### Attesta app

- **Local image**: build from `deployment/Dockerfile.local`
- **Container port**: 3000 (`${DOCKER_APP_PORT:-3030}` on the host when run via `mise run docker`)
- **Mongo**: `mongodb://mongodb:27017/?replicaSet=rs0`
- **Cerbos**: `http://cerbos:3592`

Also in the local compose file (not the Coolify focus of this doc): Mailpit (`axllent/mailpit:v1.29.3`) and the plant `org-http` peer (`deployment/Dockerfile.org-http`).

## Layout under `deployment/`

| Path | Role |
| --- | --- |
| `docker-compose.local.yaml` | Local Compose entry (services + optional Attesta) |
| `docker-compose.local-override.yaml` | Local-only override: checkout ports, resource labels, scoped names |
| `appwrite/.env.appwrite.example` | Appwrite env template for local include |
| `Dockerfile.local` | Local Attesta image |
| `Dockerfile.org-http` | Plant HttpPort peer |
| `Dockerfile.cerbos` | Cerbos image used by Coolify |
| `docker-compose.coolify.yaml` | Self-contained Coolify stack and shared local base; no published host ports |
| `Dockerfile.coolify` | Coolify Attesta image |
| `coolify-entrypoint.sh` | Coolify entrypoint (`prepare` then server when seeding) |

## Per-checkout Compose

`scripts/services.sh` is the Compose entrypoint for one isolated stack per checkout. The `services:*` mise tasks and `docker` call it.

Mechanics:

- Requires Docker Compose **2.24.4+** locally for the local override.
- Loads ports from `.env.checkout` (generated once; later manual edits are preserved) via `scripts/checkout.sh`.
- Sets `COMPOSE_PROJECT_NAME` to `attesta-<slug>-<checksum>` from the checkout’s canonical path so containers, networks, and volumes never collide across primary, linked, or independent clones—even when directory names match.
- Local Compose applies `docker-compose.local-override.yaml` to the Coolify base. The Coolify file itself has no includes, avoiding the PR preview include resolver.
- `mise run services:up` / `services.sh up` starts dependency services only; `mise run docker` / `services.sh up --with-attesta` also runs the containerized Attesta service. Host development uses `mise run dev` (see QUICKSTART).

Demo data is not a volume copy between checkouts. Empty stacks get demo fixtures from the Go prepare/seed path documented in [QUICKSTART.md](QUICKSTART.md).

## Verify setup

```bash
source <(bash scripts/checkout.sh export)
curl "http://localhost:${CERBOS_PORT}/_cerbos/health"
```

`mise run checkout:info` lists the current checkout’s ports and URLs.

## Lifecycle

```bash
# Remove only this checkout's containers and networks; keep its data
mise run services:down

# Remove this checkout's containers, networks, and volumes (asks first)
mise run services:wipe
mise run services:wipe -- --yes   # no prompt

# Rebuild and recreate one service (default org-http)
mise run services:rebuild
mise run services:rebuild -- appwrite-api

# Preview Docker resources left by deleted checkouts
mise run services:prune

# Remove only the resources reported as orphaned
mise run services:prune -- --apply
```

Cleanup only considers resources carrying this clone’s repository identity and the exact checkout owner. Foreign-clone and unlabeled resources are skipped. `mise run services:wipe` inspects every volume in the current Compose project and fail closed if any ownership label is missing or different.

## Coolify

Use the Compose build pack with repository root as the base directory and
`/deployment/docker-compose.coolify.yaml` as the Compose location, in normal
(not Raw) mode. Coolify owns TLS and assigns the existing Appwrite hostname to
the `appwrite` service on port 80. That service now runs Caddy; `appwrite-api`,
Console and Realtime stay private. Attesta still uses `https://${SERVICE_FQDN_APPWRITE}/v1`.

Keep the existing `SERVICE_USER_MARIADB`, `SERVICE_PASSWORD_MARIADB`,
`SERVICE_PASSWORD_MARIADBROOT` and `SERVICE_PASSWORD_64_APPWRITE` values across
the upgrade. Set `APPWRITE_SMTP_FROM` to your authorized sender if using SMTP.

See [Appwrite upgrade steps](deployment/appwrite/README.md) before redeploying a
resource with existing data.

- `/api/org/events` is a long-lived Server-Sent Events response for Org Domain revision invalidation ([ADR-0015](docs/adr/0015-org-domain-change-feed.md)): any proxy in front of Attesta must not buffer it (the server sends `X-Accel-Buffering: no` and a keepalive comment every 25 seconds). Live board refresh assumes a single Attesta container.

### Coolify Preview env checklist

Set these on the `attesta` service for automatic Appwrite project + demo fixture:

| Variable | Preview | Notes |
| --- | --- | --- |
| `ATTESTA_SEED` | `true` | Leave unset/`false` in production. Org Domain + Active Config fixture come only from this Go seed (`attesta seed` / `mise run seed`), not product boot |
| `ATTESTA_ROOT_DIR` | `/app` | App root for `.env.appwrite` (Dockerfile/entrypoint set this; matches image app root, not `WORKDIR /app/server`) |
| `APPWRITE_PROJECT_ID` | `attesta` | Required; bootstrap creates this project id. Do **not** reuse production’s id on Preview |
| `APPWRITE_API_KEY` | optional / empty | Stale Coolify keys are fine — `attesta prepare` bootstraps and writes `$ATTESTA_ROOT_DIR/.env.appwrite`; `main` loads it at startup |
| `APPWRITE_CONSOLE_EMAIL` | optional | Go default `admin@appwrite.example.com` when unset |
| `APPWRITE_CONSOLE_PASSWORD` | optional | Go default `admin@appwrite.local` when unset |
| `APPWRITE_ORG_ASSETS_BUCKET` | optional | Go default `org-assets` when unset |
| `ADMIN_EMAIL` / `ADMIN_PASSWORD` | required for platform-admin login | Coolify UI alone is not enough — compose must reference bare `${ADMIN_EMAIL}` / `${ADMIN_PASSWORD}` so they reach the attesta container. Prefer Preview-specific values (do not reuse Production’s). Arms env-based platform-admin login and bootstraps/mirrors that account into Appwrite |
| `TURNSTILE_SITE_KEY` / `TURNSTILE_SECRET_KEY` | required | Set in Coolify (Preview + Production as appropriate) |
| `PUBLIC_BASE_URL` | `https://${SERVICE_FQDN_ATTESTA}` | Compose default (hostname-only FQDN; not `SERVICE_FQDN_ATTESTA_3000`, which includes the listen port). Invite/reset/verify and `$qrEndpoint` derive from this origin |
| `PASSPORT_SIGNING_KEY`, `PASSPORT_SIGNING_KEY_USE`, `PASSPORT_FORMER_KEYS` | optional | See [Passport signing keys](#passport-signing-keys). Do not reuse Production's key on Preview |

Attesta service env vars that must differ per Preview use bare `${VAR}` in compose (no `:-` / `:?`). Coolify inlines self-referential `${VAR:-default}` from Production into deployable compose, so Preview UI values never win. After compose/env changes: **Reload Compose**, confirm deployable still shows `${VAR}` (not literals), then redeploy.

When `ATTESTA_SEED` is truthy, the Coolify entrypoint runs `./attesta prepare` (default `--policy=coolify`: hard-fail wait for Appwrite `/v1/health` guest 401 or 200 → bootstrap → empty-only seed by value) then `exec`s the server. Prepare writes `$ATTESTA_ROOT_DIR/.env.appwrite`; the server loads it at startup so bootstrap credentials win over stale injected `APPWRITE_API_KEY`. When `ATTESTA_SEED` is unset/false, prepare is a no-op. Manual re-seed is `attesta seed` / `mise run seed` (optionally `mise run seed -- --replace`). Local prepare/seed sequencing for worktrees is in [QUICKSTART.md](QUICKSTART.md).

## Passport signing keys

Attesta signs each Passport when it is issued ([ADR-0030](docs/adr/0030-signed-passports.md)). The keys are settings of the deployment and are never in the database.

| Setting | Meaning |
| --- | --- |
| `PASSPORT_SIGNING_KEY` | The private key: P-256, PKCS#8 DER, in base64 on one line. Empty: Passports are issued unsigned, and stay unsigned |
| `PASSPORT_SIGNING_KEY_USE` | `test` or `live`. Empty means `test`. With `live` the server starts only if `PASSPORT_SIGNING_KEY` is set: neither former keys nor the test key of a checkout stand in for it. A Passport signed with a test key proves nothing, and that cannot be changed later |
| `PASSPORT_FORMER_KEYS` | JSON list of old public keys, copied entry by entry from `verificationMethod` in `/.well-known/did.json`. In an `.env` file, put it in single quotes |

Make a key and store it as a secret. This prints it, so do not do it on a shared screen or in a recorded session:

```bash
openssl genpkey -algorithm EC -pkeyopt ec_paramgen_curve:P-256 -pkeyopt ec_param_enc:named_curve \
  | openssl pkcs8 -topk8 -nocrypt -outform DER | openssl base64 -A
```

A local checkout gets a test key by itself, in `.env.signing` ([QUICKSTART.md](QUICKSTART.md#test-key-for-passports)). A deployment never does: a key made inside a container is lost at the next deployment, and then nobody can check its Passports any more.

With `ATTESTA_SEED`, `attesta prepare` signs the demo Passports with the key of these settings, if it is a test key. With a live key they are issued unsigned, because a signature cannot be taken back and nothing in them is true.

The server does not start when a setting cannot be used. It names the setting and never shows what it holds. With any key set, `PUBLIC_BASE_URL` must be `https://` and a host name with nothing after it, or `http://localhost` with a port.

`/.well-known/did.json` shows the public keys of the current address. Without keys it is 404.

### Save the public keys

Each time you set or change a key, save the public keys outside the server, with the date in the name:

```bash
curl -fsS -o did-2026-12-23.json https://attesta.example/.well-known/did.json
```

Without a saved copy, a lost or overwritten key takes with it the proof of every Passport that it signed. The file holds public keys only, so it is no secret. The private key needs no copy: if it is lost, set a new one. Every copy can be stolen.

### Change the key

Also when the private key was lost, or when you stop signing:

1. Save `did.json` as above, or take the copy you have if the server no longer runs.
2. In one step, set the new `PASSPORT_SIGNING_KEY` (to stop signing, empty this and `PASSPORT_SIGNING_KEY_USE`) and put the old public keys into `PASSPORT_FORMER_KEYS`. `did.json` already lists the former keys of this address, so its whole list is the new value: `jq -c .verificationMethod did-2026-12-23.json`. Keep the entries of an [earlier address](#move-to-another-address), which `did.json` does not show.
3. Redeploy. `did.json` must now show the new key and the old ones. [Check a Passport](docs/check-a-passport.md) from before the change.
4. Delete the old private key everywhere, backups included. A former key is trusted for any date, so whoever has it can still make Passports that look old and genuine.
5. Save the new `did.json`.

If an old key is missing from the list, the pages of its Passports show no content and answer 500, until you add it. Until then those Passports cannot be used as inputs either: a Task that would issue a new Passport from one is refused.

**The private key was stolen:** set a new key, and take the old one out of `PASSPORT_FORMER_KEYS` and out of the file at any earlier address. No Passport that it signed can be checked any more, genuine ones included, because nobody can tell them from forged ones. For the same reason none of them can ever be used as an input of a new Passport again.

### From test to live

Make a new key for live use, do not promote the test key. Set it together with `PASSPORT_SIGNING_KEY_USE=live`, and follow the steps above.

`test` or `live` is part of the key's name, and the name is in every signature. So Passports signed before stay test Passports for ever, and only new ones are live. Even the same key gets another name, so the test entry must be among the former keys, or the test Passports can no longer be opened.

### Move to another address

Every signed Passport names the address where it was issued, and its key is looked up there. The old address must keep answering for as long as those Passports matter. Whoever gets hold of it can speak as Attesta, so do not give it up.

1. Before the move, save `did.json` of the old address.
2. Set the new `PUBLIC_BASE_URL`, and add the list of the saved file to `PASSPORT_FORMER_KEYS`. Do this even if the key stays the same: its name begins with the address, so it has another name now. The new `did.json` does not show these entries, but the server needs them for its own pages.
3. At the old address, serve the saved file at `/.well-known/did.json`, over `https`, as `application/json` and with `Access-Control-Allow-Origin: *`. Do not redirect it: the document at the new address names another issuer, and checkers refuse it.
4. Redirect everything else from the old address to the same path and query at the new one, so that printed QR codes still work.
5. [Check a Passport](docs/check-a-passport.md#if-attesta-has-moved) from before the move, with the old address as the one you trust.
