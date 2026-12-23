<div align="center">

<img
    src="https://raw.githubusercontent.com/CLOSERPROJECT/attesta/refs/heads/master/web/public/favicon.png"
    alt="Attesta logo"
    height="90"/>

# Attesta <!-- omit in toc -->

## Authenticated, role-gated stream traceability with evidence capture, policy checks, and Digital Product Passport publishing. <!-- omit in toc -->

</div>

<br>

Attesta turns regulated, multi-party streams into digital records.
Each organization describes its own stage of a stream in a configuration file.
Its people see the tasks they are allowed to complete, submit structured data or
files, and follow a live timeline until a Digital Product Passport is issued.
The next organization takes that passport as an input, and Attesta works out the
whole stream from these connections.

It is built for traceability demos where accountability matters: policy checks
enforce roles and task order, MongoDB stores the records and files, Appwrite
manages organizations and users, and every issued passport has a public GS1
Digital Link page.

- 🔐 Appwrite-backed sessions, organizations, roles, invites, and user labels.
- 🧾 Stages written in YAML, one Org Config each.
- 🛡️ Cerbos authorization for role and sequence-gated tasks.
- 📎 MongoDB and GridFS storage for records and files.
- ⚡ HTMX pages and a SvelteKit operator app, both with SSE live updates.
- 🪪 Passport pages and JSON under `/01/...`.
- 📡 OpenAPI documentation served at `/docs`.

<br>

---

<div id="toc">

## 🚩 Table of Contents <!-- omit in toc -->

- [🧱 Stack](#-stack)
- [✅ Requirements](#-requirements)
- [⚡ Quick Start](#-quick-start)
- [⚙️ Configuration](#️-configuration)
- [🪪 Digital Product Passport](#-digital-product-passport)
- [🗂️ Project Layout](#️-project-layout)
- [🚢 Deployment Notes](#-deployment-notes)
- [💼 License](#-license)
- [💶 Funding](#-funding)
- [📖 More Documentation](#-more-documentation)

</div>

## 🧱 Stack

- Go 1.25+, `net/http`, `html/template`
- MongoDB 7 and GridFS
- Appwrite for accounts, sessions, teams, memberships, labels, and org assets
- Cerbos PDP for authorization
- Vite, JavaScript, CSS, HTMX, SSE
- SvelteKit for the operator app at `/app`
- Docker Compose for local infrastructure

**[🔝 back to top](#toc)**

---

## ✅ Requirements

Install [mise](https://mise.jdx.dev/installing-mise.html) and Docker with Docker Compose 2.24.4+, then install the pinned toolchain (Go, Bun):

```bash
mise trust
mise install
```

**[🔝 back to top](#toc)**

---

## ⚡ Quick Start

Clone the repo and prepare the checkout:

```bash
git clone https://github.com/CLOSERPROJECT/attesta
cd attesta
mise trust
mise install
mise run checkout:init
```

Start the dependency services and run the app with host hot reload:

```bash
mise run dev
```

`dev` starts the services first (`mise run services:up`). With `ATTESTA_SEED=true`
(checkout default), `services:up` runs prepare so Appwrite can bootstrap and the
demo seed can apply when credentials exist. Full prepare, seed, and Feragame target
details live in [QUICKSTART.md](QUICKSTART.md).

To run Attesta itself in Docker too, use `mise run docker` (see
[DOCKER.md](DOCKER.md) and [QUICKSTART.md](QUICKSTART.md)).

Resolved URLs and ports for this checkout:

```bash
mise run checkout:info
```

The primary checkout gets classic ports from `scripts/classic-ports.env` —
typically app on `PORT` (default `3000`), Appwrite on `APPWRITE_HTTP_PORT`, and
Mailpit on `MAILPIT_UI_PORT`.

### Git worktrees

Parallel checkouts keep isolated ports and a path-qualified Compose project
in gitignored `.env.checkout`. See [QUICKSTART.md](QUICKSTART.md) for local setup
and [DOCKER.md](DOCKER.md) for stopping or cleaning up a checkout.

**[🔝 back to top](#toc)**

---

## ⚙️ Configuration

Common environment variables (see `.env.example` for local defaults):

- `PORT` or `ADDR` - backend listen address, default `:3000`
- `VITE_PORT` - Vite dev-server port, default `5173`
- `MONGODB_PORT`, `CERBOS_PORT`, `APPWRITE_HTTP_PORT`,
  `MAILPIT_SMTP_PORT`, `MAILPIT_UI_PORT` - host ports for this checkout
- `MONGODB_URI`, `CERBOS_URL`, `APPWRITE_ENDPOINT`, `SMTP_HOST`, `SMTP_PORT` -
  preserved for primary host development; linked worktrees resolve to isolated
  local ports. Mongo runs as a one-node replica set, so host URIs need
  `?directConnection=true`
- `APPWRITE_PROJECT_ID`, `APPWRITE_API_KEY` - prepare writes runtime creds to
  checkout-scoped `.env.appwrite`
- `PUBLIC_BASE_URL` - public origin for invite/reset/verify links and signed Passports (no trailing slash)
- `PASSPORT_SIGNING_KEY`, `PASSPORT_SIGNING_KEY_USE`, `PASSPORT_FORMER_KEYS` -
  the keys for signed Passports; without a key a checkout uses the test key in
  its `.env.signing`, and a deployment issues them unsigned. See
  [DOCKER.md](DOCKER.md#passport-signing-keys)
- `APPWRITE_ORG_ASSETS_BUCKET` - default `org-assets`
- `ATTACHMENT_MAX_BYTES` - largest file in a Task form; default 25 MiB
- `ANYONE_CAN_CREATE_ACCOUNT` - default `true`; set `false` as an emergency kill switch
- `SESSION_TTL_DAYS`, `COOKIE_SECURE`

**[🔝 back to top](#toc)**

---

## 🪪 Digital Product Passport

When an operator completes the task that issues a passport, Attesta freezes the
facts it is about and publishes them at a public Digital Link page,
`/01/{GTIN}/10/{LOT}/21/{SERIAL}` (JSON via `Accept: application/json` or
`?format=json`).

How a configuration declares its passport:
[docs/agents/org-config-authoring.md](docs/agents/org-config-authoring.md).
Endpoints and UNTP mapping: [docs/untp.md](docs/untp.md).
How somebody outside Attesta checks a signed passport:
[docs/check-a-passport.md](docs/check-a-passport.md).

**[🔝 back to top](#toc)**

---

## 🗂️ Project Layout

```text
server/       Go server, templates, generated API docs, demo configurations
app/          SvelteKit operator app served at /app
web/          Vite frontend bundle source and build output
services/     Sidecar services (org-http)
cerbos/       Cerbos config and policies
deployment/   Dockerfiles and Docker Compose files
mise.toml     Common local development commands
```

**[🔝 back to top](#toc)**

---

## 🚢 Deployment Notes

Before deploying:

1. Set the Appwrite project, API key and org assets bucket, and `PUBLIC_BASE_URL` for invite, reset and verify links.
2. Set `COOKIE_SECURE=true` behind HTTPS.
3. Open registration is the product default (`ANYONE_CAN_CREATE_ACCOUNT` defaults to `true`); set it to `false` only as an emergency kill switch.
4. Verify MongoDB and Cerbos connectivity.
5. Bootstrap initial organizations and org-admin users in Appwrite.
6. Set a key for signed Passports, see [DOCKER.md](DOCKER.md#passport-signing-keys). Passports issued without one stay unsigned.
7. Know that there is no way yet to load your own Org Configs. Today only `attesta seed` writes them, and only the demo set built into the binary; [DOCKER.md](DOCKER.md) says to leave `ATTESTA_SEED` off in production.
8. Decide whether public DPP Digital Link routes should be exposed.

Docker and Coolify details live in [DOCKER.md](DOCKER.md).

**[🔝 back to top](#toc)**

---

## 💼 License

```
Attesta
Copyright 2025-2026 Forkbomb bv (forkbomb.eu), The Forkbomb Company.

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program.  If not, see <http://www.gnu.org/licenses/>.
```

**[🔝 back to top](#toc)**

---

## 💶 Funding

CLOSER (Circular raw materiaLs for european Open Strategic autonomy on chips and
microElectronics pRoduction, Project No. 101161109) is funded by the European
Union under the Interregional Innovation Investments (I3) Instrument of the
European Regional Development Fund, managed by the European Innovation Council
and SMEs Executive Agency (EISMEA).

Even Closer (Project No. 101228240) is funded by the European Union under the
Interregional Innovation Investments (I3) Instrument of the European Regional
Development Fund, managed by the European Innovation Council and SMEs Executive
Agency (EISMEA).

This repository is part of CLOSER and Even Closer projects and has received funding from the
European Union. Views and opinions expressed are those of the author(s) only and
do not necessarily reflect those of the European Union or EISMEA. Neither the
European Union nor the granting authority can be held responsible for them.

**[🔝 back to top](#toc)**

---

## 📖 More Documentation

- [AGENTS.md](AGENTS.md) - agent behavior, title conventions, and guidance pointers.
- [GLOSSARY-MAP.md](GLOSSARY-MAP.md) - which glossary applies (shared membership, Org, Feragame).
- [QUICKSTART.md](QUICKSTART.md) - prepare-first local setup, seed, and worktrees.
- [DOCKER.md](DOCKER.md) - Compose services, Coolify, stop/reset/purge, and containerized app.
- [docs/architecture.md](docs/architecture.md) - how the surfaces, the Org runtime and shared seams connect.
- [docs/untp.md](docs/untp.md) - Digital Product Passport and UNTP implementation.
- [mise.toml](mise.toml) - available local commands.
- GitHub issues - active and deferred work (see [docs/agents/issue-tracker.md](docs/agents/issue-tracker.md)).
