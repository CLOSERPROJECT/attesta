#!/usr/bin/env bash
# Per-checkout local environment: .env, ports, Compose project name, submodules.
set -euo pipefail

ROOT_DIR="${ATTESTA_ROOT_DIR:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
DEFAULTS_FILE="${ROOT_DIR}/scripts/classic-ports.env"
CHECKOUT_ENV_NAME=".env.checkout"
LEGACY_CHECKOUT_ENV_NAME=".env.worktree"
CHECKOUT_ENV_FILE="${ROOT_DIR}/${CHECKOUT_ENV_NAME}"
PORT_KEYS=(
  PORT VITE_PORT APP_PORT MONGODB_PORT CERBOS_PORT
  MAILPIT_SMTP_PORT MAILPIT_UI_PORT APPWRITE_HTTP_PORT
  DOCKER_APP_PORT ORG_HTTP_PORT
)
RESOLVED_KEYS=(
  "${PORT_KEYS[@]}"
  MONGODB_URI CERBOS_URL APPWRITE_ENDPOINT APPWRITE_CONSOLE_URL
  MAILPIT_UI_URL PUBLIC_BASE_URL
  VITE_DEV_SERVER APP_DEV_SERVER SMTP_HOST
  SMTP_PORT ORG_HTTP_URL ORG_HTTP_TOKEN COMPOSE_PROJECT_NAME ATTESTA_SEED ATTESTA_ROOT_DIR
)

sanitize_compose_project_name() {
  basename "$1" | tr '[:upper:]' '[:lower:]' \
    | sed -E 's/[^a-z0-9]+/-/g; s/^-+//; s/-+$//'
}

canonical_path() {
  (cd "$1" && pwd -P)
}

# Every checkout (primary, linked, or independent clone) gets a stable name from
# its canonical path so Compose volumes never collide across checkouts.
# Always attesta-<slug>-<checksum> so orphan GC and docker ps stay recognizable.
generated_compose_project_name() {
  local root slug checksum suffix max_slug_length
  local prefix="attesta"
  root="$(canonical_path "${ROOT_DIR}")"
  slug="$(sanitize_compose_project_name "${root}")"
  while [[ "${slug}" == "${prefix}" || "${slug}" == "${prefix}-"* ]]; do
    slug="${slug#"${prefix}"}"
    slug="${slug#-}"
  done
  [[ -n "${slug}" ]] || slug="checkout"

  checksum="$(printf '%s' "${root}" | cksum | awk '{print $1}')"
  printf -v suffix '%08x' "${checksum}"
  # attesta- + slug + - + 8-hex, Compose limit 63
  max_slug_length=$((63 - ${#prefix} - 1 - 1 - ${#suffix}))
  printf '%s-%s-%s\n' "${prefix}" "${slug:0:${max_slug_length}}" "${suffix}"
}

default_compose_project_name() {
  generated_compose_project_name
}

repository_identity() {
  local common_dir identity_file identity temporary random_hex
  common_dir="$(git -C "${ROOT_DIR}" rev-parse --path-format=absolute --git-common-dir)" \
    || fail "could not resolve the Git common directory"
  if [[ "${common_dir}" != /* ]]; then
    common_dir="${ROOT_DIR}/${common_dir}"
  fi
  common_dir="$(cd "${common_dir}" && pwd -P)" \
    || fail "Git common directory does not exist: ${common_dir}"
  identity_file="${common_dir}/attesta-repository-id"
  if [[ -r "${identity_file}" ]]; then
    IFS= read -r identity <"${identity_file}" || true
    [[ "${identity}" =~ ^repo-[0-9a-f]{32}$ ]] \
      || fail "invalid repository identity in ${identity_file}"
    printf '%s\n' "${identity}"
    return 0
  fi

  random_hex="$(od -An -N16 -tx1 /dev/urandom | tr -d '[:space:]')"
  [[ "${random_hex}" =~ ^[0-9a-f]{32}$ ]] \
    || fail "could not generate a repository identity"
  temporary="${identity_file}.tmp.$$-${RANDOM}"
  printf 'repo-%s\n' "${random_hex}" >"${temporary}"
  chmod 600 "${temporary}"
  # A hard link publishes one complete immutable value atomically. Concurrent
  # worktrees may generate candidates, but only the first link can win.
  ln "${temporary}" "${identity_file}" 2>/dev/null || true
  rm -f -- "${temporary}"

  [[ -r "${identity_file}" ]] \
    || fail "could not persist repository identity in ${common_dir}"
  IFS= read -r identity <"${identity_file}" || true
  [[ "${identity}" =~ ^repo-[0-9a-f]{32}$ ]] \
    || fail "invalid repository identity in ${identity_file}"
  printf '%s\n' "${identity}"
}

INITIAL_COMPOSE_PROJECT_NAME="${COMPOSE_PROJECT_NAME:-}"
COMPOSE_PROJECT_NAME="${INITIAL_COMPOSE_PROJECT_NAME:-$(default_compose_project_name)}"

usage() {
  cat <<'USAGE'
Usage: scripts/checkout.sh <command>

Commands:
  init          dotenv + ports + submodules, then info (idempotent)
  dotenv        Ensure .env exists (primary copy, else .env.example); never overwrite
  ports [--classic|--generated]
                Write .env.checkout if missing; never overwrite. Default: classic
                ports on the primary checkout, generated ports elsewhere
  submodules    Initialize git submodules
  info          Print resolved ports, URLs, and Compose project name
  export        Same as info, prefixed with `export `
  project-name  Print this checkout's Compose-safe project name
  repository-id Print the stable identity shared by this clone's checkouts

Generated ports are deterministic for the checkout and service label. If a
candidate is busy or already selected, allocation walks forward until free.
Edit .env.checkout afterward for any manual override.
USAGE
}

fail() {
  echo "error: $*" >&2
  exit 1
}

validate_compose_project_name() {
  [[ "${COMPOSE_PROJECT_NAME}" =~ ^[a-z0-9][a-z0-9_-]*$ ]] \
    || fail "COMPOSE_PROJECT_NAME must start with a lowercase letter or digit and contain only lowercase letters, digits, hyphens, or underscores"
  [[ ${#COMPOSE_PROJECT_NAME} -le 63 ]] \
    || fail "COMPOSE_PROJECT_NAME must be at most 63 characters"
}

validate_port() {
  local name="$1"
  local value="$2"
  if [[ ! "${value}" =~ ^[0-9]+$ ]] || ((value < 1 || value > 65535)); then
    fail "${name} must be an integer from 1 to 65535 (got ${value:-<empty>})"
  fi
}

validate_ports() {
  local key other
  for key in "${PORT_KEYS[@]}"; do
    validate_port "${key}" "${!key:-}"
  done
  for key in "${PORT_KEYS[@]}"; do
    for other in "${PORT_KEYS[@]}"; do
      [[ "${key}" == "${other}" ]] && break
      [[ "${!key}" != "${!other}" ]] \
        || fail "${key} and ${other} must use different ports (${!key})"
    done
  done
}

port_free() {
  local port="$1"
  if command -v lsof >/dev/null 2>&1; then
    if lsof -nP -iTCP:"${port}" -sTCP:LISTEN >/dev/null 2>&1; then
      return 1
    fi
  fi
  # lsof can hide listeners owned by other users, including Docker-published
  # ports on macOS. A real TCP connection is the authoritative fallback.
  if command -v nc >/dev/null 2>&1; then
    ! nc -z 127.0.0.1 "${port}" >/dev/null 2>&1
  else
    ! (: </dev/tcp/127.0.0.1/"${port}") 2>/dev/null
  fi
}

ALLOCATED_PORTS=()
PORT_ALLOCATION_LOCK_DIR=""
PORT_ALLOCATION_LOCK_HELD=0
PORT_WRITE_TEMP=""

port_lock_parent() {
  local common_dir
  # Match repository_identity: absolute common-dir so linked worktrees and the
  # primary always serialize on one lock path (relative .git differs per checkout).
  if common_dir="$(git -C "${ROOT_DIR}" rev-parse --path-format=absolute --git-common-dir 2>/dev/null)"; then
    if [[ "${common_dir}" != /* ]]; then
      common_dir="${ROOT_DIR}/${common_dir}"
    fi
    (cd "${common_dir}" && pwd -P)
    return
  fi
  canonical_path "${ROOT_DIR}"
}

acquire_port_allocation_lock() {
  local timeout="${ATTESTA_PORT_LOCK_TIMEOUT_SECONDS:-300}"
  [[ "${timeout}" =~ ^[0-9]+$ ]] \
    || fail "ATTESTA_PORT_LOCK_TIMEOUT_SECONDS must be a non-negative integer"

  PORT_ALLOCATION_LOCK_DIR="$(port_lock_parent)/attesta-worktree-port-allocation.lock"
  local deadline=$((SECONDS + timeout))
  local owner=""
  while ! mkdir "${PORT_ALLOCATION_LOCK_DIR}" 2>/dev/null; do
    owner=""
    if [[ -r "${PORT_ALLOCATION_LOCK_DIR}/pid" ]]; then
      IFS= read -r owner <"${PORT_ALLOCATION_LOCK_DIR}/pid" || true
    fi
    if [[ "${owner}" =~ ^[0-9]+$ ]] && ! kill -0 "${owner}" 2>/dev/null; then
      rm -f -- "${PORT_ALLOCATION_LOCK_DIR}/pid"
      rmdir "${PORT_ALLOCATION_LOCK_DIR}" 2>/dev/null || true
      continue
    fi
    if ((SECONDS >= deadline)); then
      fail "timed out after ${timeout}s waiting for repository port-allocation lock: ${PORT_ALLOCATION_LOCK_DIR}"
    fi
    sleep 0.1
  done
  PORT_ALLOCATION_LOCK_HELD=1
  if ! printf '%s\n' "$$" >"${PORT_ALLOCATION_LOCK_DIR}/pid"; then
    rm -f -- "${PORT_ALLOCATION_LOCK_DIR}/pid"
    rmdir "${PORT_ALLOCATION_LOCK_DIR}" 2>/dev/null || true
    PORT_ALLOCATION_LOCK_HELD=0
    fail "could not record repository port-allocation lock owner: ${PORT_ALLOCATION_LOCK_DIR}"
  fi
}

release_port_allocation_lock() {
  [[ "${PORT_ALLOCATION_LOCK_HELD}" == "1" ]] || return 0
  local owner=""
  if [[ -r "${PORT_ALLOCATION_LOCK_DIR}/pid" ]]; then
    IFS= read -r owner <"${PORT_ALLOCATION_LOCK_DIR}/pid" || true
  fi
  if [[ "${owner}" == "$$" ]]; then
    rm -f -- "${PORT_ALLOCATION_LOCK_DIR}/pid"
    rmdir "${PORT_ALLOCATION_LOCK_DIR}" 2>/dev/null || true
  fi
  PORT_ALLOCATION_LOCK_HELD=0
}

cleanup_port_write() {
  if [[ -n "${PORT_WRITE_TEMP}" ]]; then
    rm -f -- "${PORT_WRITE_TEMP}"
    PORT_WRITE_TEMP=""
  fi
  release_port_allocation_lock
}

finish_port_write() {
  release_port_allocation_lock
  trap - EXIT INT TERM HUP
}

port_unallocated() {
  local candidate="$1"
  local allocated
  for allocated in "${ALLOCATED_PORTS[@]:-}"; do
    [[ "${candidate}" != "${allocated}" ]] || return 1
  done
}

seed_port() {
  local label="$1"
  local identity checksum
  identity="$(cd "${ROOT_DIR}" && pwd -P)"
  checksum="$(printf '%s' "${identity}" | cksum | awk '{print $1}')"
  checksum="$(printf '%s' "attesta-${label}-${checksum}" | cksum | awk '{print $1}')"
  echo $((10000 + checksum % 10000))
}

reserve_sibling_checkout_ports() {
  local current line checkout env_file env_line port worktree_output
  current="$(canonical_path "${ROOT_DIR}")"
  if ! git -C "${ROOT_DIR}" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    return 0
  fi
  if ! worktree_output="$(git -C "${ROOT_DIR}" worktree list --porcelain 2>/dev/null)"; then
    fail "could not enumerate sibling Git checkouts for port allocation"
  fi
  while IFS= read -r line; do
    [[ "${line}" == worktree\ * ]] || continue
    checkout="${line#worktree }"
    [[ -d "${checkout}" ]] || continue
    checkout="$(canonical_path "${checkout}")"
    [[ "${checkout}" != "${current}" ]] || continue
    env_file="${checkout}/${CHECKOUT_ENV_NAME}"
    [[ -f "${env_file}" ]] || env_file="${checkout}/${LEGACY_CHECKOUT_ENV_NAME}"
    [[ -f "${env_file}" ]] || continue
    while IFS= read -r env_line || [[ -n "${env_line}" ]]; do
      if [[ "${env_line}" =~ ^(PORT|[A-Z][A-Z0-9_]*_PORT)=([0-9]+)$ ]]; then
        port="${BASH_REMATCH[2]}"
        if ((port >= 1 && port <= 65535)); then
          printf '%s\n' "${port}"
        fi
      fi
    done <"${env_file}"
  done <<<"${worktree_output}"
}

pick_port() {
  local label="$1"
  local target="$2"
  local candidate
  candidate="$(seed_port "${label}")"
  validate_port "port seed for ${label}" "${candidate}"

  local attempts=0
  while [[ "${attempts}" -lt 200 ]]; do
    if port_unallocated "${candidate}" && port_free "${candidate}"; then
      ALLOCATED_PORTS+=("${candidate}")
      printf -v "${target}" '%s' "${candidate}"
      return 0
    fi
    candidate=$((1024 + (candidate - 1024 + 1) % 64512))
    attempts=$((attempts + 1))
  done
  fail "could not find a free port for ${label}"
}

branch_name() {
  git -C "${ROOT_DIR}" symbolic-ref --short -q HEAD 2>/dev/null || echo detached
}

allocate_ports() {
  local reserved reserved_output
  if ! reserved_output="$(reserve_sibling_checkout_ports)"; then
    fail "could not reserve sibling checkout ports"
  fi
  while IFS= read -r reserved; do
    [[ -n "${reserved}" ]] && ALLOCATED_PORTS+=("${reserved}")
  done <<<"${reserved_output}"
  pick_port app PORT
  pick_port vite VITE_PORT
  pick_port sveltekit APP_PORT
  pick_port mongodb MONGODB_PORT
  pick_port cerbos CERBOS_PORT
  pick_port mailpit-smtp MAILPIT_SMTP_PORT
  pick_port mailpit-ui MAILPIT_UI_PORT
  pick_port appwrite-http APPWRITE_HTTP_PORT
  pick_port docker-app DOCKER_APP_PORT
  pick_port org-http ORG_HTTP_PORT
}

load_resolved() {
  [[ -f "${DEFAULTS_FILE}" ]] || fail "missing ${DEFAULTS_FILE}"
  local key
  for key in "${PORT_KEYS[@]}"; do
    unset "${key}" 2>/dev/null || true
  done
  set -a
  # shellcheck disable=SC1090
  source "${DEFAULTS_FILE}"
  if [[ -f "${CHECKOUT_ENV_FILE}" ]]; then
    # Once persisted, this file is authoritative. Inherited shell variables or
    # values copied through .env must never collapse separate Compose projects.
    unset COMPOSE_PROJECT_NAME
    # shellcheck disable=SC1090
    source "${CHECKOUT_ENV_FILE}"
    COMPOSE_PROJECT_NAME="${COMPOSE_PROJECT_NAME:-$(default_compose_project_name)}"
  else
    COMPOSE_PROJECT_NAME="${INITIAL_COMPOSE_PROJECT_NAME:-$(default_compose_project_name)}"
  fi
  set +a
  validate_compose_project_name
  validate_ports
  MONGODB_URI="mongodb://localhost:${MONGODB_PORT}"
  CERBOS_URL="http://localhost:${CERBOS_PORT}"
  APPWRITE_ENDPOINT="http://localhost:${APPWRITE_HTTP_PORT}/v1"
  APPWRITE_CONSOLE_URL="http://localhost:${APPWRITE_HTTP_PORT}"
  MAILPIT_UI_URL="http://localhost:${MAILPIT_UI_PORT}"
  PUBLIC_BASE_URL="http://localhost:${PORT}"
  VITE_DEV_SERVER="http://localhost:${VITE_PORT}"
  APP_DEV_SERVER="http://localhost:${APP_PORT}"
  SMTP_HOST="localhost"
  SMTP_PORT="${MAILPIT_SMTP_PORT}"
  # Host mise run dev reaches the Compose sidecar via published ORG_HTTP_PORT.
  ORG_HTTP_URL="http://localhost:${ORG_HTTP_PORT}"
  ORG_HTTP_TOKEN="${ORG_HTTP_TOKEN:-dev-org-http-token}"
  ATTESTA_SEED=true
  ATTESTA_ROOT_DIR="${ROOT_DIR}"
}

load_project_name() {
  if [[ -f "${CHECKOUT_ENV_FILE}" ]]; then
    unset COMPOSE_PROJECT_NAME
    # shellcheck disable=SC1090
    source "${CHECKOUT_ENV_FILE}"
    COMPOSE_PROJECT_NAME="${COMPOSE_PROJECT_NAME:-$(default_compose_project_name)}"
  else
    COMPOSE_PROJECT_NAME="${INITIAL_COMPOSE_PROJECT_NAME:-$(default_compose_project_name)}"
  fi
  validate_compose_project_name
}

write_ports_file() {
  local header="$1"
  validate_compose_project_name
  validate_ports
  PORT_WRITE_TEMP="${CHECKOUT_ENV_FILE}.tmp.$$-${RANDOM}"
  {
    echo "${header}"
    local key
    for key in "${PORT_KEYS[@]}"; do
      printf '%s=%s\n' "${key}" "${!key}"
    done
    printf 'COMPOSE_PROJECT_NAME=%s\n' "${COMPOSE_PROJECT_NAME}"
  } >"${PORT_WRITE_TEMP}"
  if [[ -e "${CHECKOUT_ENV_FILE}" ]]; then
    rm -f -- "${PORT_WRITE_TEMP}"
    PORT_WRITE_TEMP=""
    echo "keeping existing ${CHECKOUT_ENV_FILE}"
    return 0
  fi
  mv "${PORT_WRITE_TEMP}" "${CHECKOUT_ENV_FILE}"
  PORT_WRITE_TEMP=""
  echo "wrote ${CHECKOUT_ENV_FILE}"
}

migrate_legacy_checkout_env() {
  local legacy="${ROOT_DIR}/${LEGACY_CHECKOUT_ENV_NAME}"
  [[ ! -e "${CHECKOUT_ENV_FILE}" && -f "${legacy}" && ! -L "${legacy}" ]] || return 0
  mv "${legacy}" "${CHECKOUT_ENV_FILE}"
  echo "renamed ${LEGACY_CHECKOUT_ENV_NAME} to ${CHECKOUT_ENV_NAME}" >&2
}

is_primary_checkout() {
  local primary
  primary="$(checkout_primary_root || true)"
  [[ -n "${primary}" && "$(canonical_path "${primary}")" == "$(canonical_path "${ROOT_DIR}")" ]]
}

cmd_ports() {
  local mode="auto"
  case "${1:-}" in
    "") ;;
    --classic) mode="classic" ;;
    --generated) mode="generated" ;;
    *) fail "ports accepts --classic or --generated; edit ${CHECKOUT_ENV_NAME} after generation" ;;
  esac
  [[ $# -le 1 ]] || fail "ports accepts --classic or --generated; edit ${CHECKOUT_ENV_NAME} after generation"
  if [[ "${mode}" == "auto" ]]; then
    if is_primary_checkout; then
      mode="classic"
    else
      mode="generated"
    fi
  fi

  trap cleanup_port_write EXIT
  trap 'exit 130' INT
  trap 'exit 143' TERM
  trap 'exit 129' HUP
  acquire_port_allocation_lock

  if [[ -f "${CHECKOUT_ENV_FILE}" ]]; then
    echo "keeping existing ${CHECKOUT_ENV_FILE}"
    finish_port_write
    return 0
  fi

  if [[ "${mode}" == "classic" ]]; then
    load_resolved
    write_ports_file \
      "# Generated classic ports from scripts/classic-ports.env. Edit freely; not overwritten."
    finish_port_write
    return 0
  fi

  ALLOCATED_PORTS=()
  allocate_ports
  local branch
  branch="$(branch_name)"
  write_ports_file \
    "# Generated ports for checkout ${COMPOSE_PROJECT_NAME} (branch ${branch}).
# Seed includes checkout identity. Edit freely; not overwritten."
  finish_port_write
}

cmd_info() {
  load_resolved
  local key
  for key in "${RESOLVED_KEYS[@]}"; do
    printf '%s=%s\n' "${key}" "${!key}"
  done
}

cmd_export() {
  load_resolved
  local key
  for key in "${RESOLVED_KEYS[@]}"; do
    printf 'export %s=%q\n' "${key}" "${!key}"
  done
}

cmd_project_name() {
  load_project_name
  echo "${COMPOSE_PROJECT_NAME}"
}

cmd_repository_id() {
  repository_identity
}

checkout_primary_root() {
  git -C "${ROOT_DIR}" worktree list --porcelain 2>/dev/null \
    | awk '/^worktree / { print substr($0, 10); exit }'
}

cmd_dotenv() {
  [[ $# -eq 0 ]] || fail "dotenv accepts no arguments"
  local dotenv="${ROOT_DIR}/.env"
  local example="${ROOT_DIR}/.env.example"
  local primary primary_dotenv

  if [[ -e "${dotenv}" ]]; then
    echo "dotenv: .env already present"
    return 0
  fi

  primary="$(checkout_primary_root || true)"
  if [[ -n "${primary}" ]]; then
    primary="$(canonical_path "${primary}")"
    if [[ "${primary}" != "$(canonical_path "${ROOT_DIR}")" ]]; then
      primary_dotenv="${primary}/.env"
      if [[ -f "${primary_dotenv}" && ! -L "${primary_dotenv}" ]]; then
        cp "${primary_dotenv}" "${dotenv}"
        echo "dotenv: copied .env from primary checkout"
        return 0
      fi
    fi
  fi

  if [[ -f "${example}" && ! -L "${example}" ]]; then
    cp "${example}" "${dotenv}"
    echo "dotenv: created .env from .env.example"
    return 0
  fi

  fail ".env is missing and neither a primary .env nor .env.example was available"
}

cmd_submodules() {
  [[ $# -eq 0 ]] || fail "submodules accepts no arguments"
  git -C "${ROOT_DIR}" submodule update --init --recursive && return 0
  # Linked checkouts sometimes ship formata-arch with a broken module gitdir;
  # go generate only needs the tree on disk.
  [[ -e "${ROOT_DIR}/server/cmd/server/formata-arch/package.json" ]] \
    || fail "git submodules are missing; run: git submodule update --init --recursive"
}

cmd_init() {
  [[ $# -eq 0 ]] || fail "init accepts no arguments"
  cmd_dotenv
  cmd_ports
  cmd_submodules
  cmd_info
}

main() {
  local command="${1:-}"
  shift || true
  case "${command}" in
    ""|-h|--help)
      usage
      return 0
      ;;
  esac
  migrate_legacy_checkout_env
  case "${command}" in
    init) cmd_init "$@" ;;
    dotenv) cmd_dotenv "$@" ;;
    ports) cmd_ports "$@" ;;
    submodules) cmd_submodules "$@" ;;
    info) cmd_info "$@" ;;
    export) cmd_export "$@" ;;
    project-name) cmd_project_name "$@" ;;
    repository-id) cmd_repository_id "$@" ;;
    *)
      echo "unknown command: ${command}" >&2
      usage >&2
      exit 1
      ;;
  esac
}

main "$@"
