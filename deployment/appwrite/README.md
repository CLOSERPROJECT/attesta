# Appwrite for Attesta

Local and Coolify use the same Appwrite 2.8.0 module. Caddy serves the new
Console at `/`, the API at `/v1`, and Realtime at `/v1/realtime`. The Rust mail
worker handles email. This identity/storage stack omits ClickHouse, usage
stats, execution logs, Functions, Sites, Reviews, and the screenshot browser.
Appwrite 2.8 may retry log schema setup at startup before skipping it.

## Upgrade existing 1.8.1 data

Fresh installs skip migration. For existing installs, first back up MariaDB
and persistent storage using the [Appwrite backup guide](https://appwrite.io/docs/advanced/self-hosting/production/backups).
Keep the exact database credentials and `_APP_OPENSSL_KEY_V1` (Coolify:
`SERVICE_PASSWORD_64_APPWRITE`). Use the existing Compose **project name**,
not the path-derived name of a new checkout. Confirm the new configuration
uses the original volumes, especially `appwrite-mariadb` and `appwrite-uploads`.
On Coolify, keep the same resource and confirm physical volume names under
Persistent Storage. If names differ, map the original volumes before continuing.

Stop the old project with its original Compose configuration (do not use
`down -v`). Disable concurrent deployments for the maintenance window. On
the Docker host, use the new Compose file and the existing runtime environment.

Each version's API server creates its missing platform tables at startup, and `migrate` refuses to run ("Console is not ready yet") until it has. So start the API at each version first, then run `migrate` inside it.

```bash
# Set these to the original project and runtime environment, not a new preview.
# Coolify: PROJECT is the resource UUID, RUNTIME_ENV is /data/coolify/applications/$PROJECT/.env.
compose=(docker compose --project-name "$PROJECT" --env-file "$RUNTIME_ENV" \
  -f deployment/docker-compose.coolify.yaml)
# For local data, select deployment/docker-compose.local.yaml instead.
"${compose[@]}" config --format json | jq -r '.volumes[].name'
# Stop here if the existing MariaDB or storage volume names do not match.
"${compose[@]}" up -d --wait appwrite-mariadb appwrite-redis

upgrade() {
  export APPWRITE_MIGRATION_VERSION="$1"
  "${compose[@]}" up -d --no-deps appwrite-api || return 1
  for _ in $(seq 60); do
    "${compose[@]}" exec -T appwrite-api sh -c \
      'curl -fsS -H "Host: $_APP_DOMAIN" http://localhost/v1/health/version' && break
    sleep 5
  done
  "${compose[@]}" exec -T appwrite-api migrate
}
upgrade 1.9.5 && upgrade 1.9.10 && upgrade 2.8.0
"${compose[@]}" down  # never -v; deploy afterwards starts the full stack
```

Deploy only after each `upgrade` reports `Migration completed`.
Restore the backups before retrying a failed migration. The
[upstream upgrade guide](https://appwrite.io/docs/advanced/self-hosting/production/updates)
explains why `1.9.5` cannot be skipped when coming from `1.8.x`.
