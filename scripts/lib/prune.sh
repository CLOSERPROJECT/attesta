#!/usr/bin/env bash
# `services.sh prune`: remove Docker resources left behind after an Attesta
# checkout directory is gone. Source only; expects ROOT_DIR from the caller.
#
# Docker labels keep the historic `attesta.worktree` key: existing volumes carry
# it, and ownership checks must keep matching them.

PRUNE_MANAGED_LABEL="eu.forkbomb.attesta.managed"
PRUNE_OWNER_LABEL="eu.forkbomb.attesta.worktree"
PRUNE_PROJECT_LABEL="eu.forkbomb.attesta.project"
PRUNE_REPOSITORY_LABEL="eu.forkbomb.attesta.repository"
PRUNE_REPOSITORY_ID=""
PRUNE_REGISTERED_CHECKOUTS=""

prune_usage() {
  cat <<'USAGE'
Usage: scripts/services.sh prune [--apply]

Find Attesta Compose projects whose owning checkout directory no longer exists.
The default is a dry-run. Pass --apply to remove those projects' containers,
networks, and volumes. Active or still-present checkouts are never removed.
USAGE
}

prune_fail() {
  echo "error: $*" >&2
  exit 1
}

prune_registered_checkout() {
  local owner="$1"
  local registered
  while IFS= read -r registered; do
    [[ "${registered}" == "${owner}" ]] && return 0
  done <<<"${PRUNE_REGISTERED_CHECKOUTS}"
  return 1
}

prune_load_registered_checkouts() {
  local worktree_output line
  if ! worktree_output="$(git -C "${ROOT_DIR}" worktree list --porcelain 2>/dev/null)"; then
    echo "error: could not enumerate registered Git checkouts" >&2
    return 1
  fi

  PRUNE_REGISTERED_CHECKOUTS=""
  while IFS= read -r line; do
    [[ "${line}" == worktree\ * ]] || continue
    PRUNE_REGISTERED_CHECKOUTS+="${line#worktree }"$'\n'
  done <<<"${worktree_output}"
}

prune_list_candidates() {
  local format volume_candidates network_candidates
  format="{{.Label \"${PRUNE_OWNER_LABEL}\"}}|{{.Label \"${PRUNE_PROJECT_LABEL}\"}}"
  if ! volume_candidates="$(docker volume ls \
      --filter "label=${PRUNE_MANAGED_LABEL}=true" \
      --filter "label=${PRUNE_REPOSITORY_LABEL}=${PRUNE_REPOSITORY_ID}" \
      --format "${format}")"; then
    echo "error: could not enumerate managed Attesta volumes" >&2
    return 1
  fi
  if ! network_candidates="$(docker network ls \
      --filter "label=${PRUNE_MANAGED_LABEL}=true" \
      --filter "label=${PRUNE_REPOSITORY_LABEL}=${PRUNE_REPOSITORY_ID}" \
      --format "${format}")"; then
    echo "error: could not enumerate managed Attesta networks" >&2
    return 1
  fi
  printf '%s\n%s\n' "${volume_candidates}" "${network_candidates}"
}

prune_remove_project() {
  local project="$1"
  local owner="$2"
  local container_output network_output volume_output resource
  local containers=() networks=() volumes=()

  if ! container_output="$(docker ps -aq \
      --filter "label=${PRUNE_MANAGED_LABEL}=true" \
      --filter "label=${PRUNE_REPOSITORY_LABEL}=${PRUNE_REPOSITORY_ID}" \
      --filter "label=${PRUNE_PROJECT_LABEL}=${project}" \
      --filter "label=${PRUNE_OWNER_LABEL}=${owner}")"; then
    echo "error: could not enumerate containers for Attesta Compose project ${project}" >&2
    return 1
  fi
  if ! network_output="$(docker network ls -q \
      --filter "label=${PRUNE_MANAGED_LABEL}=true" \
      --filter "label=${PRUNE_REPOSITORY_LABEL}=${PRUNE_REPOSITORY_ID}" \
      --filter "label=${PRUNE_PROJECT_LABEL}=${project}" \
      --filter "label=${PRUNE_OWNER_LABEL}=${owner}")"; then
    echo "error: could not enumerate networks for Attesta Compose project ${project}" >&2
    return 1
  fi
  if ! volume_output="$(docker volume ls -q \
      --filter "label=${PRUNE_MANAGED_LABEL}=true" \
      --filter "label=${PRUNE_REPOSITORY_LABEL}=${PRUNE_REPOSITORY_ID}" \
      --filter "label=${PRUNE_PROJECT_LABEL}=${project}" \
      --filter "label=${PRUNE_OWNER_LABEL}=${owner}")"; then
    echo "error: could not enumerate volumes for Attesta Compose project ${project}" >&2
    return 1
  fi

  while IFS= read -r resource; do
    [[ -n "${resource}" ]] && containers+=("${resource}")
  done <<<"${container_output}"
  while IFS= read -r resource; do
    [[ -n "${resource}" ]] && networks+=("${resource}")
  done <<<"${network_output}"
  while IFS= read -r resource; do
    [[ -n "${resource}" ]] && volumes+=("${resource}")
  done <<<"${volume_output}"

  if [[ ${#containers[@]} -gt 0 ]]; then
    docker container rm -f "${containers[@]}"
  fi
  if [[ ${#networks[@]} -gt 0 ]]; then
    for resource in "${networks[@]}"; do
      if ! docker network rm "${resource}"; then
        echo "warning: could not remove network ${resource}; it may still have active endpoints" >&2
      fi
    done
  fi
  if [[ ${#volumes[@]} -gt 0 ]]; then
    docker volume rm "${volumes[@]}"
  fi
  return 0
}

prune_main() {
  local apply=0
  case "${1:-}" in
    "") ;;
    --apply) apply=1 ;;
    -h|--help)
      prune_usage
      return 0
      ;;
    *)
      prune_usage >&2
      prune_fail "unknown argument: $1"
      ;;
  esac
  [[ $# -le 1 ]] || prune_fail "expected at most one argument"
  command -v docker >/dev/null 2>&1 || prune_fail "Docker is required"
  PRUNE_REPOSITORY_ID="$(ATTESTA_ROOT_DIR="${ROOT_DIR}" bash "${ROOT_DIR}/scripts/checkout.sh" repository-id)"
  prune_load_registered_checkouts || prune_fail "prune aborted"

  local candidates
  if ! candidates="$(prune_list_candidates)"; then
    prune_fail "prune aborted"
  fi
  if ! candidates="$(sort -u <<<"${candidates}")"; then
    prune_fail "could not sort managed Attesta resources"
  fi
  if [[ -z "${candidates}" ]]; then
    echo "no managed Attesta Compose resources found"
    return 0
  fi

  local owner project owner_count
  while IFS='|' read -r owner project; do
    [[ -n "${owner}" && -n "${project}" ]] || continue
    [[ "${owner}" == /* ]] || {
      echo "warning: skipping ${project}: invalid checkout owner label" >&2
      continue
    }
    [[ "${project}" =~ ^[a-z0-9][a-z0-9_-]*$ ]] || {
      echo "warning: skipping invalid Compose project label: ${project}" >&2
      continue
    }

    owner_count="$(awk -F'|' -v project="${project}" \
      '$2 == project { print $1 }' <<<"${candidates}" | sort -u | awk 'NF { count++ } END { print count+0 }')"
    if [[ "${owner_count}" -ne 1 ]]; then
      echo "warning: skipping ${project}: resources disagree on owning checkout" >&2
      continue
    fi
    [[ ! -d "${owner}" ]] || continue
    if prune_registered_checkout "${owner}"; then
      continue
    fi

    if [[ "${apply}" -eq 0 ]]; then
      echo "would remove Attesta Compose project ${project} (missing checkout ${owner})"
    else
      echo "removing Attesta Compose project ${project} (missing checkout ${owner})"
      if ! prune_remove_project "${project}" "${owner}"; then
        prune_fail "cleanup aborted for Attesta Compose project ${project}"
      fi
    fi
  done <<<"${candidates}"
}
