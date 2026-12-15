#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
SCRIPT="${ROOT}/scripts/checkout.sh"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

tmpdir="$(mktemp -d)"
trap 'rm -rf -- "$tmpdir"' EXIT
mkdir -p "${tmpdir}/scripts" "${tmpdir}/bin"
cp "${ROOT}/scripts/classic-ports.env" "${tmpdir}/scripts/classic-ports.env"

# Make allocation deterministic and force every label to the same seed. The
# collision walk must still produce distinct ports.
cat >"${tmpdir}/bin/cksum" <<'EOF'
#!/usr/bin/env bash
input="$(cat)"
if [[ "$input" == attesta-* ]]; then
  [[ -z "${TEST_SEED_SLEEP_SECONDS:-}" ]] || sleep "${TEST_SEED_SLEEP_SECONDS}"
  printf '%s 0\n' "$(( ${TEST_SEED_PORT:-11000} - 10000 ))"
else
  printf '%s' "$input" | command -p cksum
fi
EOF
cat >"${tmpdir}/bin/lsof" <<'EOF'
#!/usr/bin/env bash
exit 1
EOF
cat >"${tmpdir}/bin/nc" <<'EOF'
#!/usr/bin/env bash
[[ "${*: -1}" == "${TEST_BUSY_PORT:-}" ]]
EOF
chmod +x "${tmpdir}/bin/cksum" "${tmpdir}/bin/lsof" "${tmpdir}/bin/nc"

PATH="${tmpdir}/bin:${PATH}" ATTESTA_ROOT_DIR="${tmpdir}" bash "${SCRIPT}" ports --generated
cat >"${tmpdir}/expected" <<'EOF'
# Generated ports for checkout tmpdir (branch detached).
# Seed includes checkout identity. Edit freely; not overwritten.
PORT=11000
VITE_PORT=11001
APP_PORT=11002
MONGODB_PORT=11003
CERBOS_PORT=11004
MAILPIT_SMTP_PORT=11005
MAILPIT_UI_PORT=11006
APPWRITE_HTTP_PORT=11007
DOCKER_APP_PORT=11008
ORG_HTTP_PORT=11009
COMPOSE_PROJECT_NAME=PROJECT_NAME
EOF
project_name="$(ATTESTA_ROOT_DIR="${tmpdir}" bash "${SCRIPT}" project-name)"
sed -i.bak "s/checkout tmpdir/checkout ${project_name}/" "${tmpdir}/expected"
rm "${tmpdir}/expected.bak"
sed -i.bak "s/COMPOSE_PROJECT_NAME=PROJECT_NAME/COMPOSE_PROJECT_NAME=${project_name}/" "${tmpdir}/expected"
rm "${tmpdir}/expected.bak"
diff -u "${tmpdir}/expected" "${tmpdir}/.env.checkout" || fail "unexpected generated format"

# Re-running bootstrap preserves manual edits.
sed -i.bak 's/^PORT=.*/PORT=12000/' "${tmpdir}/.env.checkout"
rm "${tmpdir}/.env.checkout.bak"
PATH="${tmpdir}/bin:${PATH}" ATTESTA_ROOT_DIR="${tmpdir}" bash "${SCRIPT}" ports --generated
grep -q '^PORT=12000$' "${tmpdir}/.env.checkout" || fail "overwrote existing PORT"

# Resolved output drives both host processes and the Compose stack.
resolved="$(ATTESTA_ROOT_DIR="${tmpdir}" bash "${SCRIPT}" info)"
grep -q '^MONGODB_URI=mongodb://localhost:11003/?directConnection=true$' <<<"${resolved}" || fail "Mongo URL missing"
grep -q '^APPWRITE_ENDPOINT=http://localhost:11007/v1$' <<<"${resolved}" || fail "Appwrite URL missing"
grep -q '^MAILPIT_UI_URL=http://localhost:11006$' <<<"${resolved}" || fail "Mailpit URL missing"
grep -q '^APP_DEV_SERVER=http://localhost:11002$' <<<"${resolved}" || fail "APP_DEV_SERVER missing"
grep -q '^ORG_HTTP_URL=http://localhost:11009$' <<<"${resolved}" || fail "ORG_HTTP_URL missing"
grep -q '^ORG_HTTP_TOKEN=dev-org-http-token$' <<<"${resolved}" || fail "ORG_HTTP_TOKEN missing"
grep -q '^COMPOSE_PROJECT_NAME=' <<<"${resolved}" || fail "Compose project missing"
grep -q '^ATTESTA_SEED=true$' <<<"${resolved}" || fail "ATTESTA_SEED flag missing"
grep -qx "ATTESTA_ROOT_DIR=${tmpdir}" <<<"${resolved}" \
  || fail "ATTESTA_ROOT_DIR missing from print"

# Duplicate manual edits are rejected before Docker sees them.
sed -i.bak 's/^VITE_PORT=.*/VITE_PORT=12000/' "${tmpdir}/.env.checkout"
rm "${tmpdir}/.env.checkout.bak"
if ATTESTA_ROOT_DIR="${tmpdir}" bash "${SCRIPT}" info \
  >"${tmpdir}/duplicate-out" 2>"${tmpdir}/duplicate-error"; then
  fail "duplicate ports unexpectedly succeeded"
fi
grep -q 'must use different ports' "${tmpdir}/duplicate-error" || fail "missing collision error"

# Classic mode remains available for the primary checkout.
rm "${tmpdir}/.env.checkout"
ATTESTA_ROOT_DIR="${tmpdir}" bash "${SCRIPT}" ports --classic
grep -q '^PORT=3000$' "${tmpdir}/.env.checkout" || fail "classic PORT missing"
grep -q '^APPWRITE_HTTP_PORT=80$' "${tmpdir}/.env.checkout" || fail "classic Appwrite port missing"

# Positional manual ports are intentionally unsupported; edit the generated file.
rm "${tmpdir}/.env.checkout"
if PATH="${tmpdir}/bin:${PATH}" ATTESTA_ROOT_DIR="${tmpdir}" \
  bash "${SCRIPT}" ports 3101 >"${tmpdir}/arg-out" 2>"${tmpdir}/arg-error"; then
  fail "positional port unexpectedly succeeded"
fi
grep -q 'ports accepts --classic or --generated' "${tmpdir}/arg-error" || fail "missing positional-port error"

# Codex creates managed worktrees at detached HEAD. Their checkout paths, not
# their shared branch label, must make the initial port selections distinct.
detached_one="$(mktemp -d)"
detached_two="$(mktemp -d)"
trap 'rm -rf -- "$tmpdir" "$detached_one" "$detached_two"' EXIT
for detached_root in "${detached_one}" "${detached_two}"; do
  mkdir -p "${detached_root}/scripts"
  cp "${ROOT}/scripts/classic-ports.env" "${detached_root}/scripts/classic-ports.env"
  PATH="/usr/bin:/bin" ATTESTA_ROOT_DIR="${detached_root}" bash "${SCRIPT}" ports --generated
done
if cmp -s "${detached_one}/.env.checkout" "${detached_two}/.env.checkout"; then
  fail "detached worktrees received identical generated ports"
fi

# Compose identity is stable and derives from the canonical checkout path, not
# only the directory basename. Git worktree managers may place equally named
# worktrees under different parents.
primary_root="${tmpdir}/Legacy_Primary"
same_name_one="${tmpdir}/parent-one/shared-worktree"
same_name_two="${tmpdir}/parent-two/shared-worktree"
mkdir -p "${primary_root}" "$(dirname "${same_name_one}")" "$(dirname "${same_name_two}")"
git -C "${primary_root}" init -q
git -C "${primary_root}" -c user.name=Test -c user.email=test@example.com \
  commit -q --allow-empty -m initial
git -C "${primary_root}" worktree add -q -b test-one "${same_name_one}"
git -C "${primary_root}" worktree add -q -b test-two "${same_name_two}"
project_one="$(ATTESTA_ROOT_DIR="${same_name_one}" bash "${SCRIPT}" project-name)"
project_two="$(ATTESTA_ROOT_DIR="${same_name_two}" bash "${SCRIPT}" project-name)"
project_primary="$(ATTESTA_ROOT_DIR="${primary_root}" bash "${SCRIPT}" project-name)"
repository_primary="$(ATTESTA_ROOT_DIR="${primary_root}" bash "${SCRIPT}" repository-id)"
repository_one="$(ATTESTA_ROOT_DIR="${same_name_one}" bash "${SCRIPT}" repository-id)"
repository_two="$(ATTESTA_ROOT_DIR="${same_name_two}" bash "${SCRIPT}" repository-id)"
[[ -n "${project_primary}" && "${project_primary}" != deployment ]] \
  || fail "primary Compose project defaulted to ${project_primary}, want path-qualified name"
[[ "${project_primary}" == attesta-* && "${project_one}" == attesta-* && "${project_two}" == attesta-* ]] \
  || fail "generated Compose project must start with attesta-: ${project_primary} / ${project_one} / ${project_two}"
[[ "${project_one}" != "${project_two}" ]] \
  || fail "same-basename worktrees received the same Compose project name"
[[ "${project_one}" != "${project_primary}" && "${project_two}" != "${project_primary}" ]] \
  || fail "linked worktrees reused the primary Compose project name"
[[ "${project_one}" == "$(ATTESTA_ROOT_DIR="${same_name_one}" bash "${SCRIPT}" project-name)" ]] \
  || fail "Compose project name is not stable"
[[ "${project_one}" =~ ^[a-z0-9][a-z0-9_-]*$ ]] \
  || fail "Compose project name is not Compose-safe: ${project_one}"
[[ ${#project_one} -le 63 ]] \
  || fail "Compose project name is not reasonably bounded: ${project_one}"
[[ "${repository_primary}" == "${repository_one}" && "${repository_one}" == "${repository_two}" ]] \
  || fail "linked worktrees did not share one repository identity"
[[ "${repository_one}" =~ ^repo-[0-9a-f]{32}$ ]] \
  || fail "repository identity is not bounded and label-safe: ${repository_one}"

# Independent primary clones each get a path-qualified Compose project so they
# never share volumes without an explicit persisted override.
independent_one="${tmpdir}/independent-one/shared-primary"
independent_two="${tmpdir}/independent-two/shared-primary"
mkdir -p "${independent_one}" "${independent_two}"
git -C "${independent_one}" init -q
git -C "${independent_two}" init -q
independent_project_one="$(ATTESTA_ROOT_DIR="${independent_one}" bash "${SCRIPT}" project-name)"
independent_project_two="$(ATTESTA_ROOT_DIR="${independent_two}" bash "${SCRIPT}" project-name)"
independent_repository_one="$(ATTESTA_ROOT_DIR="${independent_one}" bash "${SCRIPT}" repository-id)"
independent_repository_two="$(ATTESTA_ROOT_DIR="${independent_two}" bash "${SCRIPT}" repository-id)"
[[ "${independent_project_one}" != "${independent_project_two}" ]] \
  || fail "independent primaries shared Compose project: ${independent_project_one}"
[[ "${independent_project_one}" != deployment && "${independent_project_two}" != deployment ]] \
  || fail "independent primaries reused the legacy deployment name"
[[ "${independent_project_one}" == attesta-* && "${independent_project_two}" == attesta-* ]] \
  || fail "independent primaries must start with attesta-: ${independent_project_one} / ${independent_project_two}"
[[ "${independent_repository_one}" != "${independent_repository_two}" ]] \
  || fail "independent clones received the same repository identity"

# An explicit legacy identity can be adopted once during bootstrap. The
# persisted value then drives every read command without another override.
override_root="${tmpdir}/override-root"
mkdir -p "${override_root}/scripts"
cp "${ROOT}/scripts/classic-ports.env" "${override_root}/scripts/classic-ports.env"
COMPOSE_PROJECT_NAME=legacy-name ATTESTA_ROOT_DIR="${override_root}" \
  bash "${SCRIPT}" ports --classic
grep -qx 'COMPOSE_PROJECT_NAME=legacy-name' "${override_root}/.env.checkout" \
  || fail "explicit Compose project override was not persisted"
[[ "$(ATTESTA_ROOT_DIR="${override_root}" bash "${SCRIPT}" project-name)" == legacy-name ]] \
  || fail "project-name ignored the persisted Compose project"
grep -qx 'COMPOSE_PROJECT_NAME=legacy-name' \
  <<<"$(ATTESTA_ROOT_DIR="${override_root}" bash "${SCRIPT}" info)" \
  || fail "info ignored the persisted Compose project"
grep -qx 'export COMPOSE_PROJECT_NAME=legacy-name' \
  <<<"$(ATTESTA_ROOT_DIR="${override_root}" bash "${SCRIPT}" export)" \
  || fail "export ignored the persisted Compose project"
[[ "$(COMPOSE_PROJECT_NAME=intruder ATTESTA_ROOT_DIR="${override_root}" bash "${SCRIPT}" project-name)" == legacy-name ]] \
  || fail "environment overrode the persisted Compose project"
grep -qx 'COMPOSE_PROJECT_NAME=legacy-name' \
  <<<"$(COMPOSE_PROJECT_NAME=intruder ATTESTA_ROOT_DIR="${override_root}" bash "${SCRIPT}" info)" \
  || fail "info let the environment override the persisted Compose project"
[[ "$(COMPOSE_PROJECT_NAME=manual_project ATTESTA_ROOT_DIR="${same_name_one}" bash "${SCRIPT}" project-name)" == "manual_project" ]] \
  || fail "explicit Compose project override was not preserved"

# Older generated files did not persist a project name. They derive the stable
# canonical identity and still ignore inherited shell/.env values.
legacy_file_root="${tmpdir}/legacy-file-root"
mkdir -p "${legacy_file_root}/scripts"
cp "${ROOT}/scripts/classic-ports.env" "${legacy_file_root}/scripts/classic-ports.env"
cp "${ROOT}/scripts/classic-ports.env" "${legacy_file_root}/.env.worktree"
legacy_generated="$(ATTESTA_ROOT_DIR="${legacy_file_root}" bash "${SCRIPT}" project-name)"
[[ -n "${legacy_generated}" && "${legacy_generated}" != intruder ]] \
  || fail "legacy env file did not derive a safe project identity"
[[ "$(COMPOSE_PROJECT_NAME=intruder ATTESTA_ROOT_DIR="${legacy_file_root}" bash "${SCRIPT}" project-name)" == "${legacy_generated}" ]] \
  || fail "environment overrode a legacy env file's generated identity"
[[ -f "${legacy_file_root}/.env.checkout" && ! -e "${legacy_file_root}/.env.worktree" ]] \
  || fail "legacy .env.worktree was not renamed to .env.checkout"

# The exporter is safe to evaluate from checkout paths containing shell syntax,
# and it does not leak its internal repository path into callers.
export_root="${tmpdir}/path with spaces/\$(touch should-not-run)"
mkdir -p "${export_root}/scripts"
cp "${ROOT}/scripts/classic-ports.env" "${export_root}/scripts/classic-ports.env"
ATTESTA_ROOT_DIR="${export_root}" bash "${SCRIPT}" ports --classic >/dev/null
export_output="$(ATTESTA_ROOT_DIR="${export_root}" bash "${SCRIPT}" export)"
if grep -q '^export ROOT_DIR=' <<<"${export_output}"; then
  fail "export exposed internal ROOT_DIR"
fi
(
  unset ROOT_DIR ATTESTA_ROOT_DIR
  eval "${export_output}"
  [[ "${PORT}" == 3000 ]]
  [[ -z "${ROOT_DIR+x}" ]]
  [[ "${ATTESTA_ROOT_DIR}" == "${export_root}" ]]
) || fail "export output was not safe to evaluate"
[[ ! -e "${ROOT}/should-not-run" && ! -e "${tmpdir}/should-not-run" ]] \
  || fail "evaluating exports executed checkout-path shell syntax"

# A TCP probe can report a listener even when lsof cannot see it (for example
# a Docker-published port owned by another user).
listener_port=13000
tcp_root="${tmpdir}/tcp-root"
mkdir -p "${tcp_root}/scripts"
cp "${ROOT}/scripts/classic-ports.env" "${tcp_root}/scripts/classic-ports.env"
PATH="${tmpdir}/bin:${PATH}" TEST_SEED_PORT="${listener_port}" TEST_BUSY_PORT="${listener_port}" \
  ATTESTA_ROOT_DIR="${tcp_root}" bash "${SCRIPT}" ports --generated >/dev/null
if grep -qx "PORT=${listener_port}" "${tcp_root}/.env.checkout"; then
  fail "allocated a port with an active TCP listener"
fi

# Stopped sibling worktrees still reserve every manually persisted port, even
# from a not-yet-migrated .env.worktree.
reservation_repo="${tmpdir}/reservation-repo"
reservation_sibling="${tmpdir}/reservation-sibling"
mkdir -p "${reservation_repo}/scripts"
cp "${ROOT}/scripts/classic-ports.env" "${reservation_repo}/scripts/classic-ports.env"
git -C "${reservation_repo}" init -q
git -C "${reservation_repo}" -c user.name=Test -c user.email=test@example.com \
  commit -q --allow-empty -m initial
git -C "${reservation_repo}" worktree add -q -b reservation-sibling "${reservation_sibling}"
cat >"${reservation_sibling}/.env.worktree" <<'EOF'
PORT=11000
VITE_PORT=11001
MONGODB_PORT=11002
CERBOS_PORT=11003
MAILPIT_SMTP_PORT=11004
MAILPIT_UI_PORT=11005
APPWRITE_HTTP_PORT=11006
DOCKER_APP_PORT=11007
ORG_HTTP_PORT=11008
COMPOSE_PROJECT_NAME=reserved-sibling
EOF
PATH="${tmpdir}/bin:${PATH}" ATTESTA_ROOT_DIR="${reservation_repo}" \
  bash "${SCRIPT}" ports --generated >/dev/null
grep -qx 'PORT=11009' "${reservation_repo}/.env.checkout" \
  || fail "allocated a port reserved by a stopped sibling worktree"

# Concurrent first bootstraps serialize allocation and atomically publish two
# complete, disjoint files. Sleeping in the deterministic checksum stub keeps
# the first allocator inside the critical section while the second starts.
concurrent_repo="${tmpdir}/concurrent-repo"
concurrent_sibling="${tmpdir}/concurrent-sibling"
mkdir -p "${concurrent_repo}/scripts"
cp "${ROOT}/scripts/classic-ports.env" "${concurrent_repo}/scripts/classic-ports.env"
git -C "${concurrent_repo}" init -q
git -C "${concurrent_repo}" add scripts/classic-ports.env
git -C "${concurrent_repo}" -c user.name=Test -c user.email=test@example.com \
  commit -qm initial
git -C "${concurrent_repo}" worktree add -q -b concurrent-sibling "${concurrent_sibling}"

port_lock_dir="$(git -C "${concurrent_repo}" rev-parse --path-format=absolute --git-common-dir)/attesta-worktree-port-allocation.lock"
PATH="${tmpdir}/bin:${PATH}" TEST_SEED_PORT=14000 TEST_SEED_SLEEP_SECONDS=0.05 \
  ATTESTA_ROOT_DIR="${concurrent_repo}" bash "${SCRIPT}" ports --generated \
  >"${tmpdir}/concurrent-primary.out" 2>"${tmpdir}/concurrent-primary.err" &
concurrent_primary_pid=$!
# Wait until the primary holds the repository lock so the sibling contends for
# the same critical section instead of racing past a too-short seed sleep.
concurrent_lock_wait=0
while [[ ! -d "${port_lock_dir}" ]]; do
  if ! kill -0 "${concurrent_primary_pid}" 2>/dev/null; then
    cat "${tmpdir}/concurrent-primary.err" >&2
    fail "primary exited before acquiring the port-allocation lock"
  fi
  if ((concurrent_lock_wait >= 50)); then
    fail "timed out waiting for primary to acquire the port-allocation lock"
  fi
  sleep 0.01
  concurrent_lock_wait=$((concurrent_lock_wait + 1))
done
PATH="${tmpdir}/bin:${PATH}" TEST_SEED_PORT=14000 TEST_SEED_SLEEP_SECONDS=0.05 \
  ATTESTA_ROOT_DIR="${concurrent_sibling}" bash "${SCRIPT}" ports --generated \
  >"${tmpdir}/concurrent-sibling.out" 2>"${tmpdir}/concurrent-sibling.err" &
concurrent_sibling_pid=$!
concurrent_status=0
wait "${concurrent_primary_pid}" || concurrent_status=1
wait "${concurrent_sibling_pid}" || concurrent_status=1
if [[ "${concurrent_status}" != "0" ]]; then
  cat "${tmpdir}/concurrent-primary.err" "${tmpdir}/concurrent-sibling.err" >&2
  fail "concurrent port allocation did not complete"
fi

port_keys() {
  sed -n -E 's/^(PORT|[A-Z][A-Z0-9_]*_PORT)=[0-9]+$/\1/p' "$1" | sort
}
expected_port_keys="$(port_keys "${tmpdir}/expected")"
for env_file in "${concurrent_repo}/.env.checkout" "${concurrent_sibling}/.env.checkout"; do
  [[ -f "${env_file}" ]] || fail "concurrent allocation did not publish ${env_file}"
  [[ "$(port_keys "${env_file}")" == "${expected_port_keys}" ]] \
    || fail "concurrent allocation published an incomplete port file: ${env_file}"
  [[ "$(grep -c '^COMPOSE_PROJECT_NAME=' "${env_file}")" -eq 1 ]] \
    || fail "concurrent allocation published an incomplete project identity: ${env_file}"
done
concurrent_ports="$(
  sed -n -E 's/^(PORT|[A-Z][A-Z0-9_]*_PORT)=([0-9]+)$/\2/p' \
    "${concurrent_repo}/.env.checkout" "${concurrent_sibling}/.env.checkout"
)"
[[ "$(sort -u <<<"${concurrent_ports}" | wc -l)" -eq "$(wc -l <<<"${concurrent_ports}")" ]] \
  || fail "concurrent sibling worktrees received overlapping ports"
if find "${concurrent_repo}" "${concurrent_sibling}" -maxdepth 1 -name '.env.checkout.tmp.*' | grep -q .; then
  fail "concurrent allocation left a partial publication file"
fi

# A killed allocator must not leave the repository permanently blocked.
port_lock_dir="$(git -C "${concurrent_repo}" rev-parse --path-format=absolute --git-common-dir)/attesta-worktree-port-allocation.lock"
rm "${concurrent_repo}/.env.checkout"
mkdir "${port_lock_dir}"
printf '%s\n' 99999999 >"${port_lock_dir}/pid"
PATH="${tmpdir}/bin:${PATH}" TEST_SEED_PORT=14000 \
  ATTESTA_ROOT_DIR="${concurrent_repo}" bash "${SCRIPT}" ports --generated >/dev/null
[[ -f "${concurrent_repo}/.env.checkout" ]] \
  || fail "port allocation did not recover from a stale repository lock"
[[ ! -e "${port_lock_dir}" ]] \
  || fail "stale repository port-allocation lock was not cleaned up"

# dotenv copies from .env.example when no .env exists, and never overwrites.
dotenv_root="${tmpdir}/dotenv-root"
mkdir -p "${dotenv_root}"
printf 'FROM_EXAMPLE=1\n' >"${dotenv_root}/.env.example"
ATTESTA_ROOT_DIR="${dotenv_root}" bash "${SCRIPT}" dotenv >/dev/null
grep -qx 'FROM_EXAMPLE=1' "${dotenv_root}/.env" \
  || fail "dotenv did not create .env from .env.example"
printf 'KEEP=1\n' >"${dotenv_root}/.env"
ATTESTA_ROOT_DIR="${dotenv_root}" bash "${SCRIPT}" dotenv >/dev/null
grep -qx 'KEEP=1' "${dotenv_root}/.env" \
  || fail "dotenv overwrote an existing .env"

# Linked worktrees prefer the primary checkout's .env over .env.example.
dotenv_repo="${tmpdir}/dotenv-repo"
dotenv_sibling="${tmpdir}/dotenv-sibling"
mkdir -p "${dotenv_repo}"
git -C "${dotenv_repo}" init -q
git -C "${dotenv_repo}" -c user.name=Test -c user.email=test@example.com \
  commit -q --allow-empty -m initial
printf 'FROM_PRIMARY=1\n' >"${dotenv_repo}/.env"
git -C "${dotenv_repo}" worktree add -q -b dotenv-sibling "${dotenv_sibling}"
printf 'FROM_EXAMPLE=1\n' >"${dotenv_sibling}/.env.example"
ATTESTA_ROOT_DIR="${dotenv_sibling}" bash "${SCRIPT}" dotenv >/dev/null
grep -qx 'FROM_PRIMARY=1' "${dotenv_sibling}/.env" \
  || fail "dotenv did not copy .env from the primary checkout"

# Bare `ports` keeps classic ports on the primary checkout and generates them
# for linked checkouts.
mkdir -p "${dotenv_repo}/scripts" "${dotenv_sibling}/scripts"
cp "${ROOT}/scripts/classic-ports.env" "${dotenv_repo}/scripts/classic-ports.env"
cp "${ROOT}/scripts/classic-ports.env" "${dotenv_sibling}/scripts/classic-ports.env"
ATTESTA_ROOT_DIR="${dotenv_repo}" bash "${SCRIPT}" ports >/dev/null
grep -qx 'PORT=3000' "${dotenv_repo}/.env.checkout" \
  || fail "primary checkout did not get classic ports"
PATH="${tmpdir}/bin:${PATH}" ATTESTA_ROOT_DIR="${dotenv_sibling}" bash "${SCRIPT}" ports >/dev/null
if grep -qx 'PORT=3000' "${dotenv_sibling}/.env.checkout"; then
  fail "linked checkout got classic ports"
fi

echo "ok: checkout_test"
