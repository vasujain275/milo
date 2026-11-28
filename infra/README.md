# SIMKL API deployment

This Compose project runs the SIMKL API and PostgreSQL. Its default project is `milo-simkl`. Each project gets a separate volume named `simkl_<project>_postgres_data`, which keeps the SIMKL data isolated from the legacy `milo_postgres_data` volume.

## Configure

```bash
cd infra
cp .env.example .env
$EDITOR .env
```

Set `MILO_VERSION` to an explicit candidate image tag, choose a strong `POSTGRES_PASSWORD`, and keep the password in `DATABASE_URL` in sync. The example tag is a placeholder. `AUTO_MIGRATE=true` applies the guarded initial schema on startup. The API listens on container port `8080` and is published on host port `7008` by default.

## Start

```bash
docker compose pull
docker compose up -d
docker compose ps
curl http://localhost:7008/health
curl http://localhost:7008/ready
```

The deploy helper requires an explicit candidate tag and uses the fixed `milo-simkl` project:

```bash
chmod +x deploy.sh
printf '%s' '<github-token-with-read:packages>' > GHCR_TOKEN
./deploy.sh vX.Y.Z-candidate.1
```

The helper pulls and starts the selected stack without running Compose `down`. `GHCR_TOKEN` is only needed when the image is private and Docker is not already authenticated. Do not commit `.env` or `GHCR_TOKEN`.

Run a migration explicitly when needed:

```bash
docker compose run --rm simkl-api migrate up
```

## Storage and legacy deployment

The SIMKL project stores PostgreSQL data in a project-derived `simkl_<project>_postgres_data` volume. The previous `milo` Compose project and its `milo_postgres_data` and `milo_redis_data` volumes remain separate. The SIMKL project starts with a fresh database and does not import legacy data.

The former VERSION release workflow is removed from this branch. It remains available from the archived source. The SIMKL image release flow will be established with the fresh-install acceptance work.

## Back up PostgreSQL

```bash
docker compose exec -T simkl-postgres sh -c 'pg_dump -U "$POSTGRES_USER" "$POSTGRES_DB"' > milo-simkl-postgres-$(date +%F).sql
```

Restore only into an empty SIMKL database:

```bash
docker compose exec -T simkl-postgres sh -c 'psql -U "$POSTGRES_USER" "$POSTGRES_DB"' < milo-simkl-postgres-YYYY-MM-DD.sql
```
