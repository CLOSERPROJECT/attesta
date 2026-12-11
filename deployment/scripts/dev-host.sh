#!/usr/bin/env bash
# Host hot-reload: Go server + Vite (web) + SvelteKit (/app) in parallel.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "${ROOT_DIR}"

mise run dev:server &
server_pid=$!
mise run dev:web &
web_pid=$!
mise run dev:app &
app_pid=$!
wait "${server_pid}" "${web_pid}" "${app_pid}"
