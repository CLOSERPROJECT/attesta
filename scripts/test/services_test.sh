#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

tmpdir="$(mktemp -d)"
trap 'rm -rf -- "$tmpdir"' EXIT
mkdir -p "${tmpdir}/bin"

cp "${ROOT}/deployment/docker-compose.coolify.yaml" "${tmpdir}/compose.yaml"
docker compose \
  -f "${tmpdir}/compose.yaml" \
  config --no-interpolate --format json >"${tmpdir}/standalone.json"

# Host .env / shell may already export PUBLIC_BASE_URL; clear it so
# DOCKER_APP_PORT drives the containerized Attesta default under test.
unset PUBLIC_BASE_URL COMPOSE_PROJECT_NAME

COMPOSE_PROJECT_NAME=label-test-a \
ATTESTA_WORKTREE_ROOT="${tmpdir}/owned-worktree-a" \
ATTESTA_REPOSITORY_ID=repo-test-a \
APPWRITE_HTTP_PORT=18080 \
DOCKER_APP_PORT=19030 \
  docker compose \
    --env-file "${ROOT}/deployment/appwrite/.env.appwrite.example" \
    -f "${ROOT}/deployment/docker-compose.local.yaml" \
    config --format json >"${tmpdir}/local-a.json"

COMPOSE_PROJECT_NAME=label-test-b \
ATTESTA_WORKTREE_ROOT="${tmpdir}/owned-worktree-b" \
ATTESTA_REPOSITORY_ID=repo-test-b \
APPWRITE_HTTP_PORT=28080 \
  docker compose \
    --env-file "${ROOT}/deployment/appwrite/.env.appwrite.example" \
    -f "${ROOT}/deployment/docker-compose.local.yaml" \
    config --format json >"${tmpdir}/local-b.json"

bun -e '
  const fs = require("node:fs");
  const [standalonePath, localAPath, localBPath, ownerA] = process.argv.slice(1);
  const standalone = JSON.parse(fs.readFileSync(standalonePath, "utf8"));
  const localA = JSON.parse(fs.readFileSync(localAPath, "utf8"));
  const localB = JSON.parse(fs.readFileSync(localBPath, "utf8"));
  const assert = (condition, message) => {
    if (!condition) throw new Error(message);
  };
  const mounts = config => config.services["appwrite-mariadb"].volumes.map(volume => volume.target);
  const resourceNames = config => new Set([
    ...Object.values(config.networks).map(resource => resource.name),
    ...Object.values(config.volumes).map(resource => resource.name),
  ]);
  const isOwnedBy = (resource, project, owner, repository) =>
    resource.labels?.["eu.forkbomb.attesta.managed"] === "true" &&
    resource.labels?.["eu.forkbomb.attesta.project"] === project &&
    resource.labels?.["eu.forkbomb.attesta.worktree"] === owner &&
    resource.labels?.["eu.forkbomb.attesta.repository"] === repository;

  const [root, previewDir] = process.argv.slice(5);
  assert(Object.values(standalone.services).every(service => !service.ports?.length), "Coolify publishes host ports");
  assert(!standalone.services.mailpit, "Coolify includes local-only Mailpit");
  assert(standalone.services.attesta.build.context === previewDir, "Coolify Attesta build is not rooted in the repository");
  assert(standalone.services["appwrite-console"].environment.VITE_APPWRITE_ENDPOINT === "https://${SERVICE_FQDN_APPWRITE}/v1",
    "Coolify Console must override any injected APPWRITE_ENDPOINT");
  assert(standalone.services.attesta.environment.PUBLIC_BASE_URL === "https://${SERVICE_FQDN_ATTESTA}",
    "Coolify PUBLIC_BASE_URL must use base SERVICE_FQDN_ATTESTA (no listen port)");
  assert(Object.prototype.hasOwnProperty.call(standalone.services.attesta.environment, "SERVICE_FQDN_ATTESTA_3000"),
    "Coolify must still declare SERVICE_FQDN_ATTESTA_3000 for proxy routing");
  assert(!String(standalone.services.attesta.environment.PUBLIC_BASE_URL).includes("SERVICE_FQDN_ATTESTA_3000"),
    "Coolify PUBLIC_BASE_URL must not interpolate SERVICE_FQDN_ATTESTA_3000");
  for (const name of ["PASSPORT_SIGNING_KEY", "PASSPORT_SIGNING_KEY_USE", "PASSPORT_FORMER_KEYS"]) {
    assert(standalone.services.attesta.environment[name] === `\${${name}}`, `Coolify does not pass on ${name}`);
    assert(name in localA.services.attesta.environment, `the local container does not get ${name}`);
  }
  assert(standalone.services["appwrite-api"].volumes.some(volume =>
    volume.target === "/storage/uploads" && volume.source === "appwrite-uploads"), "Appwrite lost its existing uploads volume");
  assert(standalone.services["appwrite-mariadb"].volumes.some(volume =>
    volume.target === "/var/lib/mysql" && volume.source === "appwrite-mariadb"), "Appwrite lost its existing MariaDB volume");
  assert(Object.values(standalone.services).every(service => !service.labels?.["eu.forkbomb.attesta.managed"]), "standalone acquired worktree service labels");
  assert(Object.values(standalone.networks).every(network => !network.labels?.["eu.forkbomb.attesta.managed"]), "standalone acquired worktree network labels");
  assert(Object.values(standalone.volumes).every(volume => !volume.labels?.["eu.forkbomb.attesta.managed"]), "standalone acquired worktree volume labels");
  assert(!mounts(standalone).some(target => target.startsWith("/seed/")), "standalone acquired a local seed mount");

  assert(Object.values(localA.services).every(service => service.container_name == null), "local services retain fixed container names");
  assert(Object.values(localA.services).every(resource => isOwnedBy(resource, "label-test-a", ownerA, "repo-test-a")), "local services lack exact ownership labels");
  assert(Object.values(localA.networks).every(resource => isOwnedBy(resource, "label-test-a", ownerA, "repo-test-a")), "local networks lack exact ownership labels");
  assert(Object.values(localA.volumes).every(resource => isOwnedBy(resource, "label-test-a", ownerA, "repo-test-a")), "local volumes lack exact ownership labels");
  assert(String(localA.services.appwrite.ports[0].published) === "18080", "local Appwrite HTTP port was not published");
  assert(localA.networks.appwrite.name === "label-test-a_appwrite", "local Appwrite network is not project-scoped");
  assert(String(localA.services.attesta.ports[0].published) === "19030", "containerized Attesta port did not use DOCKER_APP_PORT");
  assert(localA.services.attesta.environment.PUBLIC_BASE_URL === "http://localhost:19030", "containerized PUBLIC_BASE_URL did not use DOCKER_APP_PORT");
  assert(localA.services.attesta.environment.ATTESTA_ROOT_DIR === "/app", "containerized ATTESTA_ROOT_DIR is not /app");
  assert(localA.services.attesta.build.context === root, "local Attesta build is not rooted in the repository");
  assert(localA.services.attesta.build.dockerfile === "deployment/Dockerfile.local", "local Attesta uses the wrong Dockerfile");
  assert(localA.services.attesta.environment.APPWRITE_ENDPOINT === "http://appwrite/v1", "local Appwrite endpoint changed");
  assert(localA.services["appwrite-console"].environment.VITE_APPWRITE_ENDPOINT == null &&
    localA.services["appwrite-console"].environment.APPWRITE_ENDPOINT_SAME_ORIGIN === "true",
    "local Console must use the browser origin and its worktree port");
  assert(localA.services.cerbos.build == null, "local Cerbos unexpectedly builds an image");
  assert(!mounts(localA).some(target => target.startsWith("/seed/")), "local MariaDB still mounts retired SQL seed artifacts");
  assert(localA.services["appwrite-mariadb"].entrypoint == null, "local MariaDB still uses a seed wrapper entrypoint");

  const resourcesA = resourceNames(localA);
  const overlap = [...resourceNames(localB)].filter(name => resourcesA.has(name));
  assert(overlap.length === 0, `local projects share resources: ${overlap.join(", ")}`);
' "${tmpdir}/standalone.json" "${tmpdir}/local-a.json" "${tmpdir}/local-b.json" \
  "${tmpdir}/owned-worktree-a" "${ROOT}" "${tmpdir}" || fail "standalone/local Compose separation failed"

cat >"${tmpdir}/bin/bash" <<'EOF'
#!/bin/bash
set -euo pipefail
if [[ "${1:-}" == */scripts/checkout.sh && "${FAIL_CHECKOUT_ENV:-0}" == "1" ]]; then
  echo "simulated invalid checkout environment" >&2
  exit 23
fi
exec /bin/bash "$@"
EOF

cat >"${tmpdir}/bin/docker" <<'EOF'
#!/bin/bash
set -euo pipefail
if [[ "$*" == "compose version --short" ]]; then
  echo "${DOCKER_COMPOSE_VERSION:-2.40.3}"
  exit 0
fi
if [[ -n "${DOCKER_ENV_FILE:-}" ]]; then
  printf '%s\n' "${ATTESTA_REPOSITORY_ID:-<unset>}" >>"${DOCKER_ENV_FILE}"
fi
if [[ -n "${DOCKER_PUBLIC_BASE_URL_FILE:-}" ]]; then
  printf '%s\n' "${PUBLIC_BASE_URL:-<unset>}" >>"${DOCKER_PUBLIC_BASE_URL_FILE}"
fi
if [[ "$*" == volume\ ls\ --filter\ label=com.docker.compose.project=* ]]; then
  if [[ "${VOLUME_ENUMERATION_FAILURE:-0}" == "1" ]]; then
    echo "simulated volume enumeration failure" >&2
    exit 71
  fi
  owner="${ATTESTA_WORKTREE_ROOT:-}"
  repository="${ATTESTA_REPOSITORY_ID:-}"
  if [[ "${VOLUME_OWNER_MODE:-}" == "mismatch" ]]; then
    owner="/another/worktree"
  fi
  if [[ "${VOLUME_OWNER_MODE:-}" == "unlabeled" ]]; then
    printf 'legacy-volume||||\n'
  else
    printf 'managed-volume|true|%s|%s|%s\n' \
      "${COMPOSE_PROJECT_NAME}" "${owner}" "${repository}"
  fi
  exit 0
fi
if [[ " $* " == *" config --services "* ]]; then
  printf '%s\n' mongodb cerbos mailpit appwrite-mariadb appwrite-redis appwrite appwrite-api attesta
  exit 0
fi
printf '%s\n' "$*" >>"${DOCKER_CALLS_FILE}"
# Capture ephemeral compose override file contents at call time (cleaned up after up --with-attesta).
prev=""
for arg in "$@"; do
  if [[ "${prev}" == "-f" || "${prev}" == "--file" ]]; then
    if [[ "${arg}" != *"/deployment/docker-compose.local.yaml" && -f "${arg}" ]]; then
      printf 'COMPOSE_OVERRIDE_BEGIN\n' >>"${DOCKER_CALLS_FILE}"
      cat "${arg}" >>"${DOCKER_CALLS_FILE}"
      printf 'COMPOSE_OVERRIDE_END\n' >>"${DOCKER_CALLS_FILE}"
    fi
  fi
  prev="${arg}"
done
EOF
cat >"${tmpdir}/bin/go" <<'EOF'
#!/bin/bash
set -euo pipefail
# Stub prepare so compose up tests do not need a live Appwrite stack.
if [[ " $* " == *" prepare "* ]]; then
  printf 'attesta-prepare\n' >>"${DOCKER_CALLS_FILE}"
  exit 0
fi
echo "unexpected go invocation: $*" >&2
exit 1
EOF
chmod +x "${tmpdir}/bin/bash" "${tmpdir}/bin/docker" "${tmpdir}/bin/go"

expected_project="$(/bin/bash "${ROOT}/scripts/checkout.sh" project-name)"

grep -Fq 'go run ./cmd/server prepare --policy=worktree' \
  "${ROOT}/scripts/services.sh" \
  || fail "services.sh does not invoke attesta prepare with worktree policy"
grep -Fq 'ATTESTA_ROOT_DIR="${ROOT_DIR}"' \
  "${ROOT}/scripts/services.sh" \
  || fail "services.sh does not export ATTESTA_ROOT_DIR for prepare"
grep -Fq 'ATTESTA_SEED_COMMAND' "${ROOT}/scripts/services.sh" \
  && fail "services.sh still exposes retired ATTESTA_SEED_COMMAND hatch"
[[ ! -e "${ROOT}/deployment/attesta-appwrite-ready.sh" ]] \
  || fail "retired attesta-appwrite-ready.sh still present"
grep -Fq './attesta prepare' "${ROOT}/deployment/coolify-entrypoint.sh" \
  || fail "Coolify entrypoint does not invoke attesta prepare"
# Coolify bakes self-ref ${KEY:-default} / ${KEY:?} into deployable from Production.
coolify_attesta_env_keys='ATTESTA_SEED APPWRITE_PROJECT_ID APPWRITE_API_KEY APPWRITE_CONSOLE_EMAIL APPWRITE_CONSOLE_PASSWORD APPWRITE_ORG_ASSETS_BUCKET ADMIN_EMAIL ADMIN_PASSWORD TURNSTILE_SITE_KEY TURNSTILE_SECRET_KEY'
for key in ${coolify_attesta_env_keys}; do
  grep -Eq "^[[:space:]]+${key}:[[:space:]]+\\\$\\{${key}\\}" "${ROOT}/deployment/docker-compose.coolify.yaml" \
    || fail "Coolify compose must use \${${key}} without :- / :? (Coolify bakes self-ref defaults)"
  grep -Eq "^[[:space:]]+${key}:[[:space:]]+\\\$\\{${key}:-" "${ROOT}/deployment/docker-compose.coolify.yaml" \
    && fail "Coolify compose must not use ${key}:-default (bakes Production into deployable)"
  grep -Eq "^[[:space:]]+${key}:[[:space:]]+\\\$\\{${key}:\\?" "${ROOT}/deployment/docker-compose.coolify.yaml" \
    && fail "Coolify compose must not use ${key}:? (bakes Production into deployable)"
done
grep -Fq 'bootstrap-appwrite' "${ROOT}/deployment/coolify-entrypoint.sh" \
  && fail "Coolify entrypoint still runs bootstrap-appwrite in shell"
grep -Eq '(^|[[:space:]])(\./)?attesta seed([[:space:]]|$)' "${ROOT}/deployment/coolify-entrypoint.sh" \
  && fail "Coolify entrypoint still runs attesta seed in shell"
grep -Eq 'load_appwrite_runtime_env|^[[:space:]]*\.[[:space:]]' "${ROOT}/deployment/coolify-entrypoint.sh" \
  && fail "Coolify entrypoint still sources runtime Appwrite env in shell"

if PATH="${tmpdir}/bin:${PATH}" DOCKER_CALLS_FILE="${tmpdir}/calls" \
  FAIL_CHECKOUT_ENV=1 COMPOSE_PROJECT_NAME=stale-project \
  /bin/bash "${ROOT}/scripts/services.sh" status \
  >"${tmpdir}/env-failure.out" 2>"${tmpdir}/env-failure.err"; then
  fail "Compose continued after checkout environment export failed"
fi
grep -q 'simulated invalid checkout environment' "${tmpdir}/env-failure.err" \
  || fail "checkout environment failure was hidden"
[[ ! -e "${tmpdir}/calls" ]] \
  || fail "Docker was called after checkout environment export failed"

if PATH="${tmpdir}/bin:${PATH}" DOCKER_CALLS_FILE="${tmpdir}/calls" \
  DOCKER_COMPOSE_VERSION=2.24.3 \
  /bin/bash "${ROOT}/scripts/services.sh" config \
  >"${tmpdir}/old-compose.out" 2>"${tmpdir}/old-compose.err"; then
  fail "Compose older than 2.24.4 was accepted"
fi
grep -q 'Docker Compose 2.24.4 or newer is required' "${tmpdir}/old-compose.err" \
  || fail "old Compose rejection did not explain the required version"
[[ ! -e "${tmpdir}/calls" ]] \
  || fail "local Compose configuration was parsed before the version preflight"

PATH="${tmpdir}/bin:${PATH}" DOCKER_CALLS_FILE="${tmpdir}/calls" \
  DOCKER_ENV_FILE="${tmpdir}/repository-ids" \
  /bin/bash "${ROOT}/scripts/services.sh" up

expected_repository_id="$(/bin/bash "${ROOT}/scripts/checkout.sh" repository-id)"
if grep -Fvxq "${expected_repository_id}" "${tmpdir}/repository-ids"; then
  fail "Compose resources did not receive the stable repository identity"
fi

grep -Fq -- "--project-name ${expected_project}" "${tmpdir}/calls" \
  || fail "Compose project name missing"
grep -q ' up -d --remove-orphans .*mongodb .*appwrite .*appwrite-api' "${tmpdir}/calls" \
  || fail "infra services missing (expected up -d --remove-orphans …)"
if grep ' up -d ' "${tmpdir}/calls" | sed -E 's/.* up -d (--build )?--remove-orphans //' | grep -q '\(^\| \)attesta\($\| \)'; then
  fail "host-dev up unexpectedly starts the attesta container"
fi
grep -q '^attesta-prepare$' "${tmpdir}/calls" || fail "attesta prepare did not run after infra up"
if grep -q ' ps$' "${tmpdir}/calls"; then
  fail "host-dev up printed the Compose status table"
fi
! grep -q 'relabel' "${tmpdir}/calls" \
  || fail "compose up still invoked retired volume relabel"
! grep -q '^data ' "${tmpdir}/calls" \
  || fail "compose up still invoked retired worktree-data snapshot/restore"

assert_up_app_call_order() {
  local calls_file="$1"
  local infra_up=0 prepare=0 attesta_up=0
  local line services
  while IFS= read -r line; do
    if [[ "${line}" == "attesta-prepare" ]]; then
      [[ "${infra_up}" -eq 1 ]] || fail "up --with-attesta ran prepare before infra compose up"
      [[ "${attesta_up}" -eq 0 ]] || fail "up --with-attesta ran prepare after attesta up"
      prepare=1
      continue
    fi
    [[ "${line}" == *" up -d"* ]] || continue
    # Service list follows "up -d" / "up -d --build" / "… --remove-orphans"; project paths may contain "attesta".
    services="${line##* up -d }"
    services="${services#--build }"
    services="${services#--remove-orphans }"
    if [[ "${services}" == "attesta" ]]; then
      [[ "${prepare}" -eq 1 ]] || fail "up --with-attesta started attesta before prepare"
      attesta_up=1
    elif [[ " ${services} " == *" mongodb "* ]]; then
      [[ "${prepare}" -eq 0 ]] || fail "up --with-attesta started infra after prepare"
      [[ "${attesta_up}" -eq 0 ]] || fail "up --with-attesta started infra after attesta"
      if [[ " ${services} " == *" attesta "* ]]; then
        fail "up --with-attesta infra compose up unexpectedly includes attesta"
      fi
      infra_up=1
    fi
  done <"${calls_file}"
  [[ "${infra_up}" -eq 1 ]] || fail "up --with-attesta did not start infrastructure services"
  [[ "${prepare}" -eq 1 ]] || fail "up --with-attesta did not run attesta prepare after infra up"
  [[ "${attesta_up}" -eq 1 ]] || fail "up --with-attesta did not start attesta after prepare"
  ! grep -Eq '(^|[[:space:]])run([[:space:]]|$)' "${calls_file}" \
    || fail "up --with-attesta used docker run instead of compose up"
}

# Preserve a pre-existing checkout .env.appwrite and .env.signing across
# absent/present mount cases.
created_env_signing=0
restore_env_signing() {
  if [[ "${created_env_signing}" -eq 1 ]]; then
    rm -f -- "${ROOT}/.env.signing"
    created_env_signing=0
  fi
  if [[ -e "${tmpdir}/.env.signing.preserved" ]]; then
    mv "${tmpdir}/.env.signing.preserved" "${ROOT}/.env.signing"
  fi
}
trap 'restore_env_signing; rm -rf -- "$tmpdir"' EXIT
if [[ -e "${ROOT}/.env.signing" ]]; then
  mv "${ROOT}/.env.signing" "${tmpdir}/.env.signing.preserved"
fi
had_env_appwrite=0
created_env_appwrite=0
if [[ -e "${ROOT}/.env.appwrite" ]]; then
  had_env_appwrite=1
  mv "${ROOT}/.env.appwrite" "${tmpdir}/.env.appwrite.preserved"
fi
restore_env_appwrite() {
  if [[ "${had_env_appwrite}" -eq 1 && -e "${tmpdir}/.env.appwrite.preserved" ]]; then
    mv "${tmpdir}/.env.appwrite.preserved" "${ROOT}/.env.appwrite"
  fi
  if [[ "${created_env_appwrite}" -eq 1 && -e "${ROOT}/.env.appwrite" ]]; then
    rm -f -- "${ROOT}/.env.appwrite"
  fi
}
trap 'restore_env_appwrite; restore_env_signing; rm -rf -- "$tmpdir"' EXIT

: >"${tmpdir}/calls"
PATH="${tmpdir}/bin:${PATH}" DOCKER_CALLS_FILE="${tmpdir}/calls" \
  DOCKER_PUBLIC_BASE_URL_FILE="${tmpdir}/container-public-base-url" \
  /bin/bash "${ROOT}/scripts/services.sh" up --build --with-attesta
assert_up_app_call_order "${tmpdir}/calls"
grep -q ' up -d --build attesta$' "${tmpdir}/calls" \
  || fail "containerized start did not build and start only the Attesta service"
! grep -q 'COMPOSE_OVERRIDE_BEGIN' "${tmpdir}/calls" \
  || fail "up --with-attesta mounted .env.appwrite when the host file was absent"
! grep -Fq '/app/.env.appwrite' "${tmpdir}/calls" \
  || fail "up --with-attesta referenced .env.appwrite mount when the host file was absent"
docker_app_port="$(/bin/bash "${ROOT}/scripts/checkout.sh" info | awk -F= '$1 == "DOCKER_APP_PORT" { print $2 }')"
expected_public_base_url="http://localhost:${docker_app_port}"
if grep -Fvxq "${expected_public_base_url}" "${tmpdir}/container-public-base-url"; then
  fail "containerized start did not pass DOCKER_APP_PORT PUBLIC_BASE_URL to Compose"
fi

if [[ "${had_env_appwrite}" -eq 1 ]]; then
  mv "${tmpdir}/.env.appwrite.preserved" "${ROOT}/.env.appwrite"
  had_env_appwrite=0
else
  printf 'APPWRITE_API_KEY=test-key\n' >"${ROOT}/.env.appwrite"
  created_env_appwrite=1
fi
printf '# no key: only the mount matters here\n' >"${ROOT}/.env.signing"
created_env_signing=1
: >"${tmpdir}/calls"
PATH="${tmpdir}/bin:${PATH}" DOCKER_CALLS_FILE="${tmpdir}/calls" \
  /bin/bash "${ROOT}/scripts/services.sh" up --build --with-attesta
assert_up_app_call_order "${tmpdir}/calls"
grep -q 'COMPOSE_OVERRIDE_BEGIN' "${tmpdir}/calls" \
  || fail "up --with-attesta did not pass a compose override when .env.appwrite exists"
grep -Fq "${ROOT}/.env.appwrite:/app/.env.appwrite:ro" "${tmpdir}/calls" \
  || fail "up --with-attesta override did not bind-mount .env.appwrite read-only into attesta"
grep -Fq "${ROOT}/.env.signing:/app/.env.signing:ro" "${tmpdir}/calls" \
  || fail "up --with-attesta did not give the container the test key of this checkout"
restore_env_signing
if [[ "${created_env_appwrite}" -eq 1 ]]; then
  rm -f -- "${ROOT}/.env.appwrite"
  created_env_appwrite=0
fi

for file in .env.signing .env.signing.draft; do
  git -C "${ROOT}" check-ignore -q "${file}" || fail "${file} could be committed"
done
grep -Fxq '**/.env*' "${ROOT}/.dockerignore" \
  || fail "local env files could enter an image"

# Pit-of-success: DOCKER.md must not claim prepare applies .env.appwrite into the
# process for seed (seed-by-value / mount-for-runtime handoff).
for forbidden in \
  'prepare applies it for seed' \
  'apply env →' \
  'apply runtime env → empty-only seed'; do
  if grep -Fq "${forbidden}" "${ROOT}/DOCKER.md"; then
    fail "DOCKER.md still claims outdated prepare/env wording: ${forbidden}"
  fi
done

task_list="$(mise tasks ls --json)"
grep -Eq '"name"[[:space:]]*:[[:space:]]*"docker"' <<<"${task_list}" \
  || fail "mise does not expose the containerized Attesta docker path"

: >"${tmpdir}/calls"
PATH="${tmpdir}/bin:${PATH}" DOCKER_CALLS_FILE="${tmpdir}/calls" \
  /bin/bash "${ROOT}/scripts/services.sh" stop
grep -q -- "--project-name ${expected_project} .* stop$" "${tmpdir}/calls" \
  || fail "stop did not stay scoped to this Compose project"
if grep -q -- ' -v\|--volumes' "${tmpdir}/calls"; then
  fail "stop unexpectedly removes data volumes"
fi

: >"${tmpdir}/calls"
if PATH="${tmpdir}/bin:${PATH}" DOCKER_CALLS_FILE="${tmpdir}/calls" \
  VOLUME_OWNER_MODE=mismatch \
  /bin/bash "${ROOT}/scripts/services.sh" wipe --yes \
  >"${tmpdir}/unsafe-down.out" 2>"${tmpdir}/unsafe-down.err"; then
  fail "wipe accepted a managed volume owned by another checkout"
fi
grep -q 'refusing to remove volumes' "${tmpdir}/unsafe-down.err" \
  || fail "wipe ownership refusal was not explained"
if grep -q ' down -v ' "${tmpdir}/calls"; then
  fail "wipe reached Compose after the ownership mismatch"
fi

: >"${tmpdir}/calls"
if PATH="${tmpdir}/bin:${PATH}" DOCKER_CALLS_FILE="${tmpdir}/calls" \
  VOLUME_OWNER_MODE=unlabeled \
  /bin/bash "${ROOT}/scripts/services.sh" wipe --yes \
  >"${tmpdir}/unlabeled-down.out" 2>"${tmpdir}/unlabeled-down.err"; then
  fail "wipe accepted an unlabeled legacy project volume"
fi
grep -q 'missing or mismatched Attesta ownership labels' "${tmpdir}/unlabeled-down.err" \
  || fail "unlabeled legacy volume refusal was not explained"
if grep -q ' down -v ' "${tmpdir}/calls"; then
  fail "wipe reached Compose after finding an unlabeled legacy volume"
fi

: >"${tmpdir}/calls"
if PATH="${tmpdir}/bin:${PATH}" DOCKER_CALLS_FILE="${tmpdir}/calls" \
  VOLUME_ENUMERATION_FAILURE=1 \
  /bin/bash "${ROOT}/scripts/services.sh" wipe --yes \
  >"${tmpdir}/enumeration-down.out" 2>"${tmpdir}/enumeration-down.err"; then
  fail "wipe continued after volume enumeration failed"
fi
grep -q 'ownership could not be verified' "${tmpdir}/enumeration-down.err" \
  || fail "volume enumeration failure was not explained"
if grep -q ' down -v ' "${tmpdir}/calls"; then
  fail "wipe reached Compose after volume enumeration failed"
fi

: >"${tmpdir}/calls"
PATH="${tmpdir}/bin:${PATH}" DOCKER_CALLS_FILE="${tmpdir}/calls" \
  /bin/bash "${ROOT}/scripts/services.sh" wipe --yes
grep -q -- "--project-name ${expected_project} .* down -v --remove-orphans$" "${tmpdir}/calls" \
  || fail "wipe did not remove only this Compose project's volumes"

: >"${tmpdir}/calls"
PATH="${tmpdir}/bin:${PATH}" DOCKER_CALLS_FILE="${tmpdir}/calls" \
  /bin/bash "${ROOT}/scripts/services.sh" wipe <<<"no" >"${tmpdir}/wipe-cancel.out"
grep -q 'Wipe cancelled' "${tmpdir}/wipe-cancel.out" \
  || fail "unconfirmed wipe did not cancel"
if grep -q ' down -v ' "${tmpdir}/calls"; then
  fail "unconfirmed wipe reached Compose"
fi

: >"${tmpdir}/calls"
PATH="${tmpdir}/bin:${PATH}" DOCKER_CALLS_FILE="${tmpdir}/calls" \
  /bin/bash "${ROOT}/scripts/services.sh" rebuild
grep -q -- "--project-name ${expected_project} .* up -d --build --force-recreate --remove-orphans --no-deps org-http$" "${tmpdir}/calls" \
  || fail "rebuild did not default to recreating only org-http"

echo "ok: services_test"
