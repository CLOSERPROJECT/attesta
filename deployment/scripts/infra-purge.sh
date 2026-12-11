#!/usr/bin/env bash
# Interactive wipe of this checkout's Compose volumes (MongoDB + Appwrite data).
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "${ROOT_DIR}"

read -r -p "This will delete this worktree's MongoDB and Appwrite data. Type PURGE to continue: " confirm
if [[ "${confirm}" == "PURGE" ]]; then
  bash "${ROOT_DIR}/scripts/worktree-compose.sh" down-v
else
  echo "Purge cancelled."
fi
