#!/usr/bin/env bash
# Shared helpers for checkout / host-dev scripts. Source only; do not execute.

# The primary checkout is the first entry of `git worktree list`; linked
# checkouts get generated ports, the primary keeps classic ones.
primary_checkout_root() {
  git -C "${1:-.}" worktree list --porcelain 2>/dev/null \
    | awk '/^worktree / { print substr($0, 10); exit }'
}

is_primary_checkout() {
  local root="$1"
  local primary
  primary="$(primary_checkout_root "$root")"
  [[ -n "$primary" ]] || return 1
  [[ "$(cd "$root" && pwd -P)" == "$(cd "$primary" && pwd -P)" ]]
}

process_cwd() {
  local pid="$1"
  if [[ -d "/proc/$pid" ]]; then
    readlink "/proc/$pid/cwd" 2>/dev/null || true
    return 0
  fi
  # macOS: lsof cwd. Never fail the caller: with `set -o pipefail`, a vanished
  # PID makes `lsof|awk` non-zero and would abort `dev.sh stop`.
  lsof -a -p "$pid" -d cwd -Fn 2>/dev/null | awk '/^n/ { print substr($0, 2); exit }' || true
  return 0
}

tcp_port_listening() {
  local port="$1"
  if command -v lsof >/dev/null 2>&1; then
    lsof -nP -iTCP:"$port" -sTCP:LISTEN >/dev/null 2>&1
    return $?
  fi
  # fallback
  nc -z 127.0.0.1 "$port" >/dev/null 2>&1
}

# Read a single KEY=value from an env file (empty if missing).
read_env_key() {
  local path="$1"
  local key="$2"
  [[ -f "$path" ]] || return 0
  awk -F= -v k="$key" '$1 == k { print $2; exit }' "$path"
}

# True when URL host is loopback (localhost / 127.0.0.1 / ::1). Empty URL → false.
public_base_url_is_loopback() {
  local url="${1:-}"
  local host="${url#*://}"
  host="${host%%/*}"
  if [[ "$host" == \[* ]]; then
    host="${host#\[}"
    host="${host%%\]*}"
  else
    host="${host%%:*}"
  fi
  case "$host" in
    localhost|127.0.0.1|::1) return 0 ;;
    *) return 1 ;;
  esac
}

# Call after checkout.sh export, which always stamps localhost. The server and
# the seed must both use this: signed Passports hold the origin, so a server at
# another one cannot check them. Primary checkouts may keep the value from .env
# or the shell (e.g. Tailscale), passed as $2; linked ones stay on their port.
restore_public_base_url() {
  local root="$1"
  if [[ $# -gt 1 ]] && is_primary_checkout "$root"; then
    export PUBLIC_BASE_URL="$2"
  else
    export PUBLIC_BASE_URL="http://localhost:${PORT}"
  fi
}

# Export KEY=VAL from file without overriding already-set environment variables.
load_env_file() {
  local path="$1"
  [[ -f "$path" ]] || return 0
  local line key val
  while IFS= read -r line || [[ -n "$line" ]]; do
    [[ -z "$line" || "$line" =~ ^[[:space:]]*# ]] && continue
    key="${line%%=*}"
    val="${line#*=}"
    key="$(echo "$key" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')"
    [[ -z "$key" ]] && continue
    if [[ -n "${!key+x}" ]]; then
      continue
    fi
    # Quotes do not belong to the value, e.g. around the JSON of PASSPORT_FORMER_KEYS.
    case "$val" in
      \'*\' | \"*\") val="${val:1:${#val}-2}" ;;
    esac
    export "$key=$val"
  done <"$path"
}

# Run a command silently; replay its output on stderr only if it fails.
run_quiet() {
  local out status=0
  out="$(mktemp "${TMPDIR:-/tmp}/attesta-quiet.XXXXXX")"
  "$@" >"$out" 2>&1 || status=$?
  [[ "$status" -eq 0 ]] || cat "$out" >&2
  rm -f -- "$out"
  return "$status"
}

# The only setup output of `mise run dev`. Needs host-env.sh sourced.
print_urls() {
  printf '%-14s %s\n\n' "Attesta" "${PUBLIC_BASE_URL}"
  printf '%-14s %s\n' "Appwrite" "${APPWRITE_CONSOLE_URL}"
  printf '%-14s %s\n\n' "Mailpit" "${MAILPIT_UI_URL}"
  printf '%-14s %s\n' \
    "App (Vite)" "http://localhost:${APP_PORT}/app" \
    "Web (Vite)" "http://localhost:${VITE_PORT}" \
    "Cerbos" "${CERBOS_URL}" \
    "Org HTTP" "${ORG_HTTP_URL}" \
    "MongoDB" "${MONGODB_URI}"
}
