#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

tmpdir="$(mktemp -d)"
trap 'rm -rf -- "$tmpdir"' EXIT
primary="${tmpdir}/primary"
linked="${tmpdir}/linked"
mkdir -p "${primary}/scripts/lib"
cp "${ROOT}/scripts/lib/host-env.sh" "${primary}/scripts/lib/host-env.sh"
cp "${ROOT}/scripts/lib/common.sh" "${primary}/scripts/lib/common.sh"
cp "${ROOT}/scripts/checkout.sh" "${primary}/scripts/checkout.sh"
cp "${ROOT}/scripts/classic-ports.env" "${primary}/scripts/classic-ports.env"
cp "${ROOT}/scripts/services.sh" "${primary}/scripts/services.sh"
cp "${ROOT}/scripts/lib/compose.sh" "${ROOT}/scripts/lib/prune.sh" "${primary}/scripts/lib/"
mkdir "${primary}/server"
touch "${primary}/server/keep"

cat >"${primary}/.env" <<'EOF'
MONGODB_URI=mongodb://primary.example:27099/attesta
CERBOS_URL=https://cerbos.primary.example
APPWRITE_ENDPOINT=https://appwrite.primary.example/v1
SMTP_HOST=smtp.primary.example
SMTP_PORT=2525
COMPOSE_PROJECT_NAME=must-not-win
PUBLIC_BASE_URL=https://funny-cat.tailbda341.ts.net
PASSPORT_SIGNING_KEY=
PASSPORT_FORMER_KEYS='[{"id":"old"}]'
EOF

git -C "${primary}" init -q
git -C "${primary}" add .
git -C "${primary}" -c user.name=Test -c user.email=test@example.com commit -qm initial
git -C "${primary}" worktree add -q -b linked "${linked}"

ATTESTA_ROOT_DIR="${primary}" bash "${primary}/scripts/checkout.sh" ports --classic >/dev/null
ATTESTA_ROOT_DIR="${linked}" bash "${linked}/scripts/checkout.sh" ports --classic >/dev/null
sed -i.bak \
  -e 's/^PORT=.*/PORT=13000/' \
  -e 's/^VITE_PORT=.*/VITE_PORT=13001/' \
  -e 's/^MONGODB_PORT=.*/MONGODB_PORT=13002/' \
  -e 's/^CERBOS_PORT=.*/CERBOS_PORT=13003/' \
  -e 's/^MAILPIT_SMTP_PORT=.*/MAILPIT_SMTP_PORT=13004/' \
  -e 's/^APPWRITE_HTTP_PORT=.*/APPWRITE_HTTP_PORT=13005/' \
  "${linked}/.env.checkout"
rm "${linked}/.env.checkout.bak"

# mktemp may yield /var/... while git/checkout.sh resolve /private/var/... on macOS.
primary_root="$(git -C "${primary}" rev-parse --show-toplevel)"
linked_root="$(git -C "${linked}" rev-parse --show-toplevel)"

primary_output="$({
  cd "${primary}"
  APPWRITE_ENDPOINT=https://shell.primary.example/v1 bash -c '
    set -euo pipefail
    source scripts/lib/host-env.sh
    printf "%s\n" \
      "MONGODB_URI=${MONGODB_URI}" \
      "CERBOS_URL=${CERBOS_URL}" \
      "APPWRITE_ENDPOINT=${APPWRITE_ENDPOINT}" \
      "SMTP_HOST=${SMTP_HOST}" \
      "SMTP_PORT=${SMTP_PORT}" \
      "COMPOSE_PROJECT_NAME=${COMPOSE_PROJECT_NAME}" \
      "PUBLIC_BASE_URL=${PUBLIC_BASE_URL}" \
      "VITE_DEV_SERVER=${VITE_DEV_SERVER}" \
      "APP_DEV_SERVER=${APP_DEV_SERVER}" \
      "ATTESTA_ROOT_DIR=${ATTESTA_ROOT_DIR}"
  '
})"
grep -qx "ATTESTA_ROOT_DIR=${primary_root}" <<<"${primary_output}" \
  || fail "primary ATTESTA_ROOT_DIR is not the checkout root"
grep -qx 'MONGODB_URI=mongodb://primary.example:27099/attesta' <<<"${primary_output}" \
  || fail "primary MongoDB endpoint was clobbered"
grep -qx 'CERBOS_URL=https://cerbos.primary.example' <<<"${primary_output}" \
  || fail "primary Cerbos endpoint was clobbered"
grep -qx 'APPWRITE_ENDPOINT=https://shell.primary.example/v1' <<<"${primary_output}" \
  || fail "primary shell Appwrite endpoint was clobbered"
grep -qx 'SMTP_HOST=smtp.primary.example' <<<"${primary_output}" \
  || fail "primary SMTP host was clobbered"
grep -qx 'SMTP_PORT=2525' <<<"${primary_output}" \
  || fail "primary SMTP port was clobbered"
grep -qx 'PUBLIC_BASE_URL=https://funny-cat.tailbda341.ts.net' <<<"${primary_output}" \
  || fail "primary PUBLIC_BASE_URL from .env was clobbered"
grep -qx 'VITE_DEV_SERVER=' <<<"${primary_output}" \
  || fail "primary VITE_DEV_SERVER should derive empty from non-loopback PUBLIC_BASE_URL"
grep -qx 'APP_DEV_SERVER=http://localhost:5180' <<<"${primary_output}" \
  || fail "primary APP_DEV_SERVER should stay on loopback for Go proxy"

# Explicit non-empty VITE_DEV_SERVER wins over PUBLIC_BASE_URL derivation.
override_output="$({
  cd "${primary}"
  VITE_DEV_SERVER=http://localhost:9999 bash -c '
    set -euo pipefail
    source scripts/lib/host-env.sh
    printf "%s\n" "VITE_DEV_SERVER=${VITE_DEV_SERVER}"
  '
})"
grep -qx 'VITE_DEV_SERVER=http://localhost:9999' <<<"${override_output}" \
  || fail "explicit VITE_DEV_SERVER should win over derivation"

# Loopback PUBLIC_BASE_URL derives localhost Vite when unset.
loopback_output="$({
  cd "${primary}"
  PUBLIC_BASE_URL=http://localhost:3000 bash -c '
    set -euo pipefail
    unset VITE_DEV_SERVER
    source scripts/lib/host-env.sh
    printf "%s\n" "VITE_DEV_SERVER=${VITE_DEV_SERVER}" "VITE_PORT=${VITE_PORT}"
  '
})"
_loopback_vite_port="$(grep -E '^VITE_PORT=' <<<"${loopback_output}" | cut -d= -f2-)"
grep -qx "VITE_DEV_SERVER=http://localhost:${_loopback_vite_port}" <<<"${loopback_output}" \
  || fail "loopback PUBLIC_BASE_URL should derive localhost VITE_DEV_SERVER"
if grep -qx 'COMPOSE_PROJECT_NAME=must-not-win' <<<"${primary_output}"; then
  fail "primary .env overrode persisted Compose identity"
fi

linked_output="$({
  cd "${linked}"
  APPWRITE_ENDPOINT=https://unsafe.example/v1 COMPOSE_PROJECT_NAME=unsafe bash -c '
    set -euo pipefail
    source scripts/lib/host-env.sh
    printf "%s\n" \
      "PORT=${PORT}" \
      "VITE_PORT=${VITE_PORT}" \
      "MONGODB_URI=${MONGODB_URI}" \
      "CERBOS_URL=${CERBOS_URL}" \
      "APPWRITE_ENDPOINT=${APPWRITE_ENDPOINT}" \
      "SMTP_HOST=${SMTP_HOST}" \
      "SMTP_PORT=${SMTP_PORT}" \
      "COMPOSE_PROJECT_NAME=${COMPOSE_PROJECT_NAME}" \
      "PUBLIC_BASE_URL=${PUBLIC_BASE_URL}" \
      "VITE_DEV_SERVER=${VITE_DEV_SERVER}" \
      "ATTESTA_ROOT_DIR=${ATTESTA_ROOT_DIR}"
  '
})"
grep -qx "ATTESTA_ROOT_DIR=${linked_root}" <<<"${linked_output}" \
  || fail "linked ATTESTA_ROOT_DIR is not the checkout root"
grep -qx 'PORT=13000' <<<"${linked_output}" || fail "linked worktree ignored its persisted port"
grep -qx 'MONGODB_URI=mongodb://localhost:13002/?directConnection=true' <<<"${linked_output}" \
  || fail "linked worktree retained the primary MongoDB endpoint"
grep -qx 'CERBOS_URL=http://localhost:13003' <<<"${linked_output}" \
  || fail "linked worktree retained the primary Cerbos endpoint"
grep -qx 'APPWRITE_ENDPOINT=http://localhost:13005/v1' <<<"${linked_output}" \
  || fail "linked worktree retained an inherited Appwrite endpoint"
grep -qx 'SMTP_HOST=localhost' <<<"${linked_output}" || fail "linked SMTP host is not isolated"
grep -qx 'SMTP_PORT=13004' <<<"${linked_output}" || fail "linked SMTP port is not isolated"
# Linked checkouts inherit a copied primary .env (Tailscale PUBLIC); they must
# keep checkout.sh localhost origins, not restore the Tailscale URL.
grep -qx 'PUBLIC_BASE_URL=http://localhost:13000' <<<"${linked_output}" \
  || fail "linked worktree restored primary Tailscale PUBLIC_BASE_URL"
grep -qx 'VITE_DEV_SERVER=http://localhost:13001' <<<"${linked_output}" \
  || fail "linked worktree should derive localhost VITE_DEV_SERVER from loopback PUBLIC"
if grep -Eq 'COMPOSE_PROJECT_NAME=(unsafe|must-not-win)' <<<"${linked_output}"; then
  fail "linked worktree retained an inherited Compose identity"
fi

# prepare seeds signed Passports, and the server can check them only if both have
# the same origin and keys.
mkdir "${tmpdir}/bin"
cat >"${tmpdir}/bin/go" <<'EOF'
#!/bin/bash
printf 'seen %s|%s|%s\n' "${PUBLIC_BASE_URL}" "${PASSPORT_SIGNING_KEY}" "${PASSPORT_FORMER_KEYS}"
EOF
cat >"${tmpdir}/bin/docker" <<'EOF'
#!/bin/bash
[[ "$*" != "compose version --short" ]] || echo 2.40.3
[[ "$*" != *" config --services" ]] || echo mongodb
EOF
chmod +x "${tmpdir}/bin/go" "${tmpdir}/bin/docker"
same_for_seed_and_server() {
  local checkout="$1" want="$2" seed server
  seed="$(cd "${checkout}" && PATH="${tmpdir}/bin:${PATH}" bash scripts/services.sh up | grep '^seen ')"
  server="$(cd "${checkout}" && bash -c 'set -euo pipefail; source scripts/lib/host-env.sh; "$1"' _ "${tmpdir}/bin/go")"
  [[ "${server}" == "seen ${want}" ]] || fail "server of ${checkout}: ${server}, want ${want}"
  [[ "${seed}" == "${server}" ]] || fail "seed of ${checkout}: ${seed}, but its server: ${server}"
}
same_for_seed_and_server "${primary}" 'https://funny-cat.tailbda341.ts.net||[{"id":"old"}]'
PASSPORT_SIGNING_KEY=from-shell PUBLIC_BASE_URL=http://localhost:3000 \
  same_for_seed_and_server "${primary}" 'http://localhost:3000|from-shell|[{"id":"old"}]'
cp "${primary}/.env" "${linked}/.env"
same_for_seed_and_server "${linked}" 'http://localhost:13000||[{"id":"old"}]'

# Invalid persisted ports fail before a host process can start with fallback
# endpoints from .env or the shell.
sed -i.bak 's/^VITE_PORT=.*/VITE_PORT=13000/' "${linked}/.env.checkout"
rm "${linked}/.env.checkout.bak"
if (
  cd "${linked}"
  bash -c 'set -euo pipefail; source scripts/lib/host-env.sh; echo survived'
) >"${tmpdir}/invalid-out" 2>"${tmpdir}/invalid-error"; then
  fail "invalid worktree environment unexpectedly succeeded"
fi
if grep -q '^survived$' "${tmpdir}/invalid-out"; then
  fail "dev environment continued after exporter failure"
fi
grep -q 'must use different ports' "${tmpdir}/invalid-error" \
  || fail "dev environment hid the exporter failure"

echo "ok: host-env_test"
