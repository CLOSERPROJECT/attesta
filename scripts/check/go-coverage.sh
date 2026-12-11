#!/usr/bin/env bash
# Go unit tests with a coverage gate (default 90%; override with COVER_MIN).
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "${ROOT_DIR}/server"

min="${COVER_MIN:-90.0}"
GOCACHE="${GOCACHE:-/tmp/gocache-attesta}"
export GOCACHE

go test $(go list ./... | grep -v "/gen") -coverprofile=coverage.out
total="$(go tool cover -func=coverage.out | awk '/^total:/ {gsub(/%/, "", $3); print $3}')"
echo "total coverage: ${total}%"

awk -v total="${total}" -v min="${min}" 'BEGIN { exit ((total+0) < (min+0)) ? 1 : 0 }' || {
  echo "lowest package coverage:"
  awk '
    /^mode:/ { next }
    {
      f = $1
      sub(/:[0-9].*/, "", f)
      sub(/\/[^\/]+\.go$/, "", f)
      stmts[f] += $2
      if ($3 + 0 > 0) hit[f] += $2
    }
    END {
      for (p in stmts) {
        pct = stmts[p] ? 100.0 * hit[p] / stmts[p] : 100.0
        printf "%7.1f%%  %s\n", pct, p
      }
    }
  ' coverage.out | sort -n | head -10
  printf 'coverage gate failed (< %.1f%%)\n' "${min}"
  exit 1
}
