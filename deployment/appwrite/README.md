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

```bash
# Set these to the original project and runtime environment, not a new preview.
compose=(docker compose --project-name "$PROJECT" --env-file "$RUNTIME_ENV" \
  -f deployment/docker-compose.coolify.yaml)
# For local data, select deployment/docker-compose.local.yaml instead.
"${compose[@]}" config --format json | jq -r '.volumes[].name'
# Stop here if the existing MariaDB or storage volume names do not match.
(
  set -e
  "${compose[@]}" up -d --wait appwrite-mariadb appwrite-redis
  for version in 1.9.5 1.9.10 2.8.0; do
    APPWRITE_MIGRATION_VERSION="$version" \
      "${compose[@]}" run --rm --no-deps -T --entrypoint migrate appwrite-api
  done
)
```

Proceed with deployment only after all three runs report `Migration completed`.
Restore the backups before retrying a failed migration. The
[upstream upgrade guide](https://appwrite.io/docs/advanced/self-hosting/production/updates)
explains why `1.9.5` cannot be skipped when coming from `1.8.x`.
