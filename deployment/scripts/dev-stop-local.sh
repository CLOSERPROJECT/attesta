#!/usr/bin/env bash
# Stop host-dev processes that belong to this checkout only.
# Usage: dev-stop-local.sh [--ports-only|--server-only|--web-only|--app-only] [repo_root]
# Optional env: PORT, VITE_PORT, APP_PORT — if set, fail when a foreign process holds them.
# --ports-only: skip path-scoped kills; only run port_holder_ok checks.
# --server-only: kill air/server only (do not touch vite — needed when `mise run dev`
#   starts server+web+app in parallel; otherwise server startup races and kills vite).
# --web-only: kill web/ vite only.
# --app-only: kill app/ vite only.
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=deployment/scripts/dev-lib.sh
source "$SCRIPT_DIR/dev-lib.sh"

ports_only=false
server_only=false
web_only=false
app_only=false
case "${1:-}" in
  --ports-only) ports_only=true; shift ;;
  --server-only) server_only=true; shift ;;
  --web-only) web_only=true; shift ;;
  --app-only) app_only=true; shift ;;
esac

repo_root="${1:-$(git rev-parse --show-toplevel)}"
repo_root="$(cd "$repo_root" && pwd)"
server_dir="${repo_root}/server"
web_dir="${repo_root}/web"
app_dir="${repo_root}/app"
bin_path="${server_dir}/tmp/attesta-server"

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

if [[ "$ports_only" != true ]]; then
  if [[ "$web_only" != true && "$app_only" != true ]]; then
    # air in this server dir
    kill_matching 'air -c \.air\.toml' "$server_dir"
    # built binary for this tree
    if [[ -e "$bin_path" ]]; then
      for pid in $(pgrep -f "$bin_path" 2>/dev/null || true); do
        kill "$pid" >/dev/null 2>&1 || true
      done
    fi
  fi
  if [[ "$server_only" != true && "$app_only" != true ]]; then
    # vite for this web dir (node running vite with cwd=web)
    kill_matching 'vite' "$web_dir"
  fi
  if [[ "$server_only" != true && "$web_only" != true ]]; then
    kill_matching 'vite' "$app_dir"
  fi

  sleep 1
fi

port_holder_ok() {
  local port="$1"
  local want_cwd="$2"
  tcp_port_listening "$port" || return 0
  local pid cwd
  pid="$(lsof -nP -iTCP:"$port" -sTCP:LISTEN -t 2>/dev/null | head -n1 || true)"
  [[ -n "$pid" ]] || return 0
  cwd="$(process_cwd "$pid")"
  if [[ "$cwd" == "$want_cwd" || "$cwd" == "$server_dir" || "$cwd" == "$web_dir" || "$cwd" == "$app_dir" ]]; then
    return 0
  fi
  # also accept if command line references this repo_root
  local cmd
  cmd="$(ps -p "$pid" -o command= 2>/dev/null || true)"
  if [[ "$cmd" == *"$repo_root"* ]]; then
    return 0
  fi
  echo "error: port ${port} is in use by pid ${pid} (cwd=${cwd:-unknown}), not this worktree" >&2
  echo "  set PORT/VITE_PORT/APP_PORT differently or stop that process" >&2
  return 1
}

if [[ -n "${PORT:-}" ]]; then
  port_holder_ok "$PORT" "$server_dir"
fi
if [[ -n "${VITE_PORT:-}" ]]; then
  port_holder_ok "$VITE_PORT" "$web_dir"
fi
if [[ -n "${APP_PORT:-}" ]]; then
  port_holder_ok "$APP_PORT" "$app_dir"
fi
