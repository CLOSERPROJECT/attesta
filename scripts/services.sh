#!/usr/bin/env bash
# Compose services for this checkout: one isolated stack per checkout.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
COMPOSE_FILE="${ROOT_DIR}/deployment/docker-compose.local.yaml"
# shellcheck source=scripts/lib/common.sh
source "${ROOT_DIR}/scripts/lib/common.sh"
# shellcheck source=scripts/lib/compose.sh
source "${ROOT_DIR}/scripts/lib/compose.sh"
# shellcheck source=scripts/lib/prune.sh
source "${ROOT_DIR}/scripts/lib/prune.sh"

usage() {
  cat <<'USAGE'
Usage: scripts/services.sh <command>

Commands:
  up [--build] [--with-attesta]
                Start this checkout's dependency services (Mongo, Appwrite,
                Cerbos, Mailpit, org-http) and run attesta prepare.
                --with-attesta also starts Attesta itself in a container.
  stop          Stop this checkout's containers
  down          Remove this checkout's containers and networks; keep volumes
  wipe [--yes]  Remove this checkout's containers, networks, and volumes
                (asks for confirmation unless --yes)
  status        Show this checkout's Compose status
  logs          Follow this checkout's Compose logs
  config        Render the resolved Compose configuration
  rebuild [service]
                Rebuild and recreate one service (default: org-http)
  prune [--apply]
                Remove resources left by deleted checkouts (dry run by default)
USAGE
}

load_env() {
  local checkout_exports
  local -a public_base_url=()
  cd "${ROOT_DIR}"
  # As in host-env.sh, so that prepare seeds with the origin and the key of the
  # server: the shell wins over .env.
  load_env_file "${ROOT_DIR}/.env"
  [[ -z "${PUBLIC_BASE_URL+x}" ]] || public_base_url=("${PUBLIC_BASE_URL}")
  if ! checkout_exports="$(bash "${ROOT_DIR}/scripts/checkout.sh" export)"; then
    echo "error: could not resolve this checkout's environment" >&2
    return 1
  fi
  eval "${checkout_exports}"
  restore_public_base_url "${ROOT_DIR}" ${public_base_url[@]+"${public_base_url[@]}"}
  ATTESTA_ROOT_DIR="${ROOT_DIR}"
  # Compose contract: these names feed ownership labels on existing volumes.
  ATTESTA_WORKTREE_ROOT="$(cd "${ROOT_DIR}" && pwd -P)"
  ATTESTA_REPOSITORY_ID="$(bash "${ROOT_DIR}/scripts/checkout.sh" repository-id)"
  export COMPOSE_PROJECT_NAME ATTESTA_SEED ATTESTA_ROOT_DIR ATTESTA_WORKTREE_ROOT ATTESTA_REPOSITORY_ID
}

compose() {
  docker compose \
    --project-name "${COMPOSE_PROJECT_NAME}" \
    -f "${COMPOSE_FILE}" \
    "$@"
}

dependency_services() {
  compose config --services | while IFS= read -r service; do
    [[ "${service}" == "attesta" ]] || echo "${service}"
  done
}

verify_volume_ownership() {
  local format volumes name managed project owner repository unsafe=0
  format="{{.Name}}|{{.Label \"eu.forkbomb.attesta.managed\"}}|{{.Label \"eu.forkbomb.attesta.project\"}}|{{.Label \"eu.forkbomb.attesta.worktree\"}}|{{.Label \"eu.forkbomb.attesta.repository\"}}"
  if ! volumes="$(docker volume ls \
    --filter "label=com.docker.compose.project=${COMPOSE_PROJECT_NAME}" \
    --format "${format}")"; then
    echo "error: refusing to remove volumes because their ownership could not be verified" >&2
    return 1
  fi
  while IFS='|' read -r name managed project owner repository; do
    [[ -n "${name}" ]] || continue
    if [[ "${managed}" != "true" || "${project}" != "${COMPOSE_PROJECT_NAME}" || \
      "${owner}" != "${ATTESTA_WORKTREE_ROOT}" || "${repository}" != "${ATTESTA_REPOSITORY_ID}" ]]; then
      echo "error: refusing to remove volumes: ${name} has missing or mismatched Attesta ownership labels" >&2
      unsafe=1
    fi
  done <<<"${volumes}"
  [[ "${unsafe}" -eq 0 ]]
}

# Worktree-policy prepare (ADR-0004): Go owns gate/wait/bootstrap/env/seed.
run_attesta_prepare() {
  (cd "${ROOT_DIR}/server" && go run ./cmd/server prepare --policy=worktree)
}

start_dependency_services() {
  local build="$1"
  local services=()
  while IFS= read -r service; do
    [[ -n "${service}" ]] && services+=("${service}")
  done < <(dependency_services)
  [[ ${#services[@]} -gt 0 ]] || {
    echo "error: Compose configuration contains no dependency services" >&2
    exit 1
  }
  if [[ "${build}" -eq 1 ]]; then
    run_quiet compose up -d --build --remove-orphans "${services[@]}"
  else
    run_quiet compose up -d --remove-orphans "${services[@]}"
  fi
}

start_attesta_container() {
  local build="$1"
  local override=""
  local status=0
  local -a attesta_compose=(
    docker compose
    --project-name "${COMPOSE_PROJECT_NAME}"
    -f "${COMPOSE_FILE}"
  )
  # What prepare wrote on the host: mount only the files that exist (no stubs).
  local file
  local -a mounts=()
  for file in .env.appwrite .env.signing; do
    [[ ! -f "${ROOT_DIR}/${file}" ]] || mounts+=("      - ${ROOT_DIR}/${file}:/app/${file}:ro")
  done
  if [[ ${#mounts[@]} -gt 0 ]]; then
    override="$(mktemp "${TMPDIR:-/tmp}/attesta-env.XXXXXX")"
    {
      printf 'services:\n  attesta:\n    volumes:\n'
      printf '%s\n' "${mounts[@]}"
    } >"${override}"
    attesta_compose+=(-f "${override}")
  fi
  if [[ "${build}" -eq 1 ]]; then
    "${attesta_compose[@]}" up -d --build attesta || status=$?
  else
    "${attesta_compose[@]}" up -d attesta || status=$?
  fi
  [[ -z "${override}" ]] || rm -f -- "${override}"
  return "${status}"
}

up() {
  local build=0 with_attesta=0
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --build) build=1 ;;
      --with-attesta) with_attesta=1 ;;
      *)
        echo "error: up accepts only --build and --with-attesta" >&2
        exit 1
        ;;
    esac
    shift
  done

  if [[ "${with_attesta}" -eq 1 ]]; then
    # Override host-dev PUBLIC_BASE_URL (from PORT) with the containerized publish port.
    PUBLIC_BASE_URL="http://localhost:${DOCKER_APP_PORT}"
    export PUBLIC_BASE_URL
  fi

  start_dependency_services "${build}"
  run_attesta_prepare
  if [[ "${with_attesta}" -eq 1 ]]; then
    start_attesta_container "${build}"
  fi
  # `mise run dev` prints its own URL list; only the container path needs the table.
  if [[ "${with_attesta}" -eq 1 ]]; then
    compose ps
  fi
}

wipe() {
  local confirmed=0
  case "${1:-}" in
    "") ;;
    --yes) confirmed=1 ;;
    *)
      echo "error: wipe accepts only --yes" >&2
      exit 1
      ;;
  esac
  [[ $# -le 1 ]] || {
    echo "error: wipe accepts only --yes" >&2
    exit 1
  }
  if [[ "${confirmed}" -eq 0 ]]; then
    local answer
    read -r -p "This deletes this checkout's MongoDB and Appwrite data. Type WIPE to continue: " answer
    if [[ "${answer}" != "WIPE" ]]; then
      echo "Wipe cancelled."
      return 0
    fi
  fi
  verify_volume_ownership
  compose down -v --remove-orphans
}

rebuild() {
  local service="${1:-org-http}"
  [[ $# -le 1 ]] || {
    echo "error: rebuild accepts one service name" >&2
    exit 1
  }
  compose up -d --build --force-recreate --remove-orphans --no-deps "${service}"
}

main() {
  local command="${1:-}"
  shift || true
  case "${command}" in
    ""|-h|--help)
      usage
      return 0
      ;;
    prune)
      prune_main "$@"
      return
      ;;
  esac
  load_env
  require_compose_version
  case "${command}" in
    up) up "$@" ;;
    stop) compose stop ;;
    down) compose down --remove-orphans ;;
    wipe) wipe "$@" ;;
    status) compose ps ;;
    logs) compose logs -f ;;
    config) compose config ;;
    rebuild) rebuild "$@" ;;
    *)
      echo "unknown command: ${command}" >&2
      usage >&2
      exit 1
      ;;
  esac
}

main "$@"
