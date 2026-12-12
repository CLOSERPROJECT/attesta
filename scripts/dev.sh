#!/usr/bin/env bash
# Host hot reload for this checkout: Go server (air), web Vite, /app SvelteKit.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=scripts/lib/common.sh
source "${ROOT_DIR}/scripts/lib/common.sh"

usage() {
  cat <<'USAGE'
Usage: scripts/dev.sh <command>

Commands:
  all           Run server, web, and app in parallel (services must be up)
  server        Go server with air hot reload on PORT
  web           Vite dev server (HMR) on VITE_PORT
  app           SvelteKit /app (HMR) on APP_PORT; Go proxies /app to it
  urls          Print the URLs this checkout serves
  stop [--server|--web|--app|--ports] [repo_root]
                Stop host-dev processes owned by this checkout only.
                --ports only verifies PORT/VITE_PORT/APP_PORT are not held
                by a foreign process.
USAGE
}

kill_matching() {
  local pattern="$1"
  local want_cwd="$2"
  local pid cwd
  for pid in $(pgrep -f "$pattern" 2>/dev/null || true); do
    cwd="$(process_cwd "$pid")"
    if [[ "$cwd" == "$want_cwd" ]]; then
      kill "$pid" >/dev/null 2>&1 || true
    fi
  done
}

port_holder_ok() {
  local port="$1"
  local want_cwd="$2"
  local repo_root="$3"
  tcp_port_listening "$port" || return 0
  local pid cwd
  pid="$(lsof -nP -iTCP:"$port" -sTCP:LISTEN -t 2>/dev/null | head -n1 || true)"
  [[ -n "$pid" ]] || return 0
  cwd="$(process_cwd "$pid")"
  if [[ "$cwd" == "$want_cwd" || "$cwd" == "$repo_root/server" || "$cwd" == "$repo_root/web" || "$cwd" == "$repo_root/app" ]]; then
    return 0
  fi
  local cmd
  cmd="$(ps -p "$pid" -o command= 2>/dev/null || true)"
  if [[ "$cmd" == *"$repo_root"* ]]; then
    return 0
  fi
  echo "error: port ${port} is in use by pid ${pid} (cwd=${cwd:-unknown}), not this checkout" >&2
  echo "  set PORT/VITE_PORT/APP_PORT differently or stop that process" >&2
  return 1
}

# Scoped stops matter: `all` starts server+web+app in parallel, and a server
# start that killed every vite would race the web/app starts.
cmd_stop() {
  local scope="all"
  case "${1:-}" in
    --server) scope="server"; shift ;;
    --web) scope="web"; shift ;;
    --app) scope="app"; shift ;;
    --ports) scope="ports"; shift ;;
  esac

  local repo_root="${1:-$(git rev-parse --show-toplevel)}"
  repo_root="$(cd "$repo_root" && pwd)"
  local server_dir="${repo_root}/server"
  local web_dir="${repo_root}/web"
  local app_dir="${repo_root}/app"
  local bin_path="${server_dir}/tmp/attesta-server"

  if [[ "$scope" != "ports" ]]; then
    if [[ "$scope" == "all" || "$scope" == "server" ]]; then
      kill_matching 'air -c \.air\.toml' "$server_dir"
      if [[ -e "$bin_path" ]]; then
        local pid
        for pid in $(pgrep -f "$bin_path" 2>/dev/null || true); do
          kill "$pid" >/dev/null 2>&1 || true
        done
      fi
    fi
    if [[ "$scope" == "all" || "$scope" == "web" ]]; then
      kill_matching 'vite' "$web_dir"
    fi
    if [[ "$scope" == "all" || "$scope" == "app" ]]; then
      kill_matching 'vite' "$app_dir"
    fi
    sleep 1
  fi

  if [[ -n "${PORT:-}" ]]; then
    port_holder_ok "$PORT" "$server_dir" "$repo_root"
  fi
  if [[ -n "${VITE_PORT:-}" ]]; then
    port_holder_ok "$VITE_PORT" "$web_dir" "$repo_root"
  fi
  if [[ -n "${APP_PORT:-}" ]]; then
    port_holder_ok "$APP_PORT" "$app_dir" "$repo_root"
  fi
}

cmd_server() {
  cd "${ROOT_DIR}"
  bash scripts/checkout.sh submodules
  (cd server && GOCACHE="${GOCACHE:-/tmp/gocache-attesta}" run_quiet go generate ./design)
  (cd server && GOCACHE="${GOCACHE:-/tmp/gocache-attesta}" run_quiet go mod tidy)
  cmd_stop --server
  (cd server && run_quiet go install github.com/air-verse/air@latest)
  # shellcheck source=scripts/lib/host-env.sh
  source scripts/lib/host-env.sh
  cmd_stop --ports
  cd server
  local bin
  bin="$(go env GOBIN)"
  [[ -n "$bin" ]] || bin="$(go env GOPATH)/bin"
  exec "$bin/air" -c .air.toml
}

cmd_web() {
  cd "${ROOT_DIR}"
  cmd_stop --web
  (cd web && run_quiet bun install)
  # shellcheck source=scripts/lib/host-env.sh
  source scripts/lib/host-env.sh
  cd web
  exec bun run dev -- --port "$VITE_PORT" --strictPort
}

cmd_app() {
  cd "${ROOT_DIR}"
  cmd_stop --app
  (cd app && run_quiet bun install)
  # shellcheck source=scripts/lib/host-env.sh
  source scripts/lib/host-env.sh
  cd app
  exec bun run dev -- --port "$APP_PORT" --strictPort
}

# Subshell: host-env.sh exports the whole dev environment and `return 1`s when
# the checkout is not initialised.
show_urls() {
  (
    cd "${ROOT_DIR}"
    # shellcheck source=scripts/lib/host-env.sh
    source scripts/lib/host-env.sh
    print_urls
  )
}

# Ports bind only after install/generate/build, so listening on all three is
# the cheapest "everything started" signal that needs no process cooperation.
show_urls_when_ready() {
  local timeout="${ATTESTA_DEV_READY_TIMEOUT_SECONDS:-300}"
  (
    cd "${ROOT_DIR}"
    # shellcheck source=scripts/lib/host-env.sh
    source scripts/lib/host-env.sh
    local deadline=$((SECONDS + timeout))
    until tcp_port_listening "$PORT" && tcp_port_listening "$VITE_PORT" && tcp_port_listening "$APP_PORT"; do
      if ((SECONDS >= deadline)); then
        echo "warning: dev servers not all listening after ${timeout}s" >&2
        exit 0
      fi
      sleep 1
    done
    print_urls
  )
}

cmd_all() {
  local self="${ROOT_DIR}/scripts/dev.sh"
  bash "$self" server &
  local server_pid=$!
  bash "$self" web &
  local web_pid=$!
  bash "$self" app &
  local app_pid=$!
  show_urls_when_ready &
  local ready_pid=$!
  # shellcheck disable=SC2064
  trap "kill ${ready_pid} 2>/dev/null || true" EXIT
  wait "$server_pid" "$web_pid" "$app_pid"
}

main() {
  local command="${1:-}"
  shift || true
  case "${command}" in
    all) cmd_all "$@" ;;
    urls) show_urls ;;
    server) cmd_server "$@" ;;
    web) cmd_web "$@" ;;
    app) cmd_app "$@" ;;
    stop) cmd_stop "$@" ;;
    ""|-h|--help) usage ;;
    *)
      echo "unknown command: ${command}" >&2
      usage >&2
      exit 1
      ;;
  esac
}

main "$@"
