#!/usr/bin/env bash
# Rebuild and recreate only the org-http Compose service for this checkout.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "${ROOT_DIR}"

if [[ -f "${ROOT_DIR}/.env" ]]; then set -a; source "${ROOT_DIR}/.env"; set +a; fi
eval "$(bash "${ROOT_DIR}/scripts/worktree-env.sh" export)"
ATTESTA_ROOT_DIR="${ROOT_DIR}"
ATTESTA_WORKTREE_ROOT="$(cd "${ROOT_DIR}" && pwd -P)"
ATTESTA_REPOSITORY_ID="$(bash "${ROOT_DIR}/scripts/worktree-env.sh" repository-id)"
export ATTESTA_ROOT_DIR ATTESTA_WORKTREE_ROOT ATTESTA_REPOSITORY_ID

docker compose --project-name "${COMPOSE_PROJECT_NAME}" \
  -f "${ROOT_DIR}/deployment/docker-compose.local.yaml" \
  up -d --build --force-recreate --remove-orphans --no-deps org-http
