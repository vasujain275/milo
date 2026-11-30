# SIMKL API deployment

This Compose project runs the SIMKL API and PostgreSQL. Its default project is `milo-simkl`. Each project gets a separate volume named `simkl_<project>_postgres_data`, which keeps the SIMKL data isolated from the legacy `milo_postgres_data` volume.

## Configure

```bash
cd infra
cp .env.example .env
$EDITOR .env
```

Set `MILO_VERSION` to an explicit candidate image tag, choose a strong `POSTGRES_PASSWORD`, and set `DATABASE_URL` to use the same password. The example tag is a placeholder. `AUTO_MIGRATE=true` applies the guarded initial schema on startup. The API listens on container port `8080` and is published on host port `7008` by default.

## SIMKL operator setup

Register an AUTH V2 **Server apps & services** application with SIMKL. Set its callback to the exact public HTTPS `SIMKL_REDIRECT_URL` for this instance, ending in `/api/v1/auth/simkl/callback`. Configure TLS at the public proxy and forward that callback path unchanged; the API does not infer its callback from proxy headers. Copy the registered client ID and secret into `SIMKL_CLIENT_ID` and `SIMKL_CLIENT_SECRET`. The app requests `media:read media:write`.

Generate both `SIMKL_TOKEN_ENCRYPTION_KEY` and `SIMKL_SETUP_CREDENTIAL` with `openssl rand -base64 32`. Keep the encryption key stable while encrypted SIMKL credentials exist. Set the setup credential before the first Instance Admin claim. The app sends it in the first bootstrap request; a successful claim consumes it, after which it can be removed from `.env`. Keep `.env` private and out of source control. The placeholders in `.env.example` are not usable credentials.

The API requires `SIMKL_CLIENT_ID`, `SIMKL_CLIENT_SECRET`, `SIMKL_REDIRECT_URL`, and `SIMKL_TOKEN_ENCRYPTION_KEY` at startup. The encryption key must be at least 32 bytes. While no admin has claimed the instance, it also requires the setup credential; after the first claim, it may be removed. Missing required settings stop startup. `/ready` checks PostgreSQL and auth-config readiness, so Compose marks the API healthy only after both are ready.

## Optional speech transcription

Transcription is disabled by default. To enable it, set `SPEECH_PROVIDER` to `openai`, `groq`, or `custom` and supply `SPEECH_API_KEY` in the private `infra/.env` file. OpenAI uses `gpt-transcribe` at `https://api.openai.com/v1/audio/transcriptions`. Groq uses `whisper-large-v3-turbo` at `https://api.groq.com/openai/v1/audio/transcriptions`. These built-in choices use their fixed endpoint and model.

Choose `custom` only when you explicitly intend to send audio to a host you control. Set `SPEECH_ENDPOINT` to that host's HTTPS transcription endpoint and `SPEECH_MODEL` to its model alias. Do not set custom endpoint or model values for the built-in providers. The app identifies whether transcription is disabled, hosted, or custom before recording. Review your provider's privacy terms before enabling speech. Audio is sent only when the user records a command, and the configured API key remains server-side.

## Start

```bash
docker compose pull
docker compose up -d
docker compose ps
curl http://localhost:7008/health
curl http://localhost:7008/ready
```

`/health` reports that the API process is running. `/ready` reports readiness after the API can reach PostgreSQL and has valid auth configuration. Compose uses `/ready` for the API container health check.

The deploy helper requires an explicit candidate tag and uses the fixed `milo-simkl` project:

```bash
chmod +x deploy.sh
./deploy.sh vX.Y.Z-candidate.1
```

The helper pulls and starts the selected stack without running Compose `down`. `GHCR_TOKEN` is only needed when the image is private and Docker is not already authenticated; create it using a protected input method and restrict file access. Do not place the token in shell history or logs. Do not commit `.env` or `GHCR_TOKEN`.

Run a migration explicitly when needed:

```bash
docker compose run --rm simkl-api migrate up
```

For a lost or revoked admin session, run the local recovery flow from the instance host (available in a release with the recovery CLI):

```bash
docker compose run --rm simkl-api admin-recover
```

The command prompts for confirmation, starts a one-time SIMKL identity transfer, and prints its authorization URL. Complete the verified SIMKL flow; no credentials are passed as command arguments.

## Storage and legacy deployment

The SIMKL project stores PostgreSQL data in a project-derived `simkl_<project>_postgres_data` volume. The previous `milo` Compose project and its `milo_postgres_data` and `milo_redis_data` volumes remain separate. The SIMKL project starts with a fresh database and does not import legacy data.

The API image uses pinned Go 1.25.5 and Debian Bookworm slim base image digests; PostgreSQL uses `pgvector/pgvector:pg16` pinned by digest. The former VERSION release workflow is removed from this branch. It remains available from the archived source.

## Clean-install acceptance

Run the unattended acceptance flow from the repository root:

```bash
infra/acceptance.sh --android-serial emulator-5564
```

It requires Docker Compose 5.6.1, Go 1.25.x, Flutter 3.50.1, Android SDK build tools, and a dedicated Android emulator. The run builds the pinned production API image from a filtered API-only context, starts it with disposable PostgreSQL, verifies container health/readiness and restart, runs the documented Free/PRO/VIP quota-profile integration test, then checks the TLS integration API, restart, and refusal of a synthetic legacy schema without changing its archive row. The Android core journey uses only local TLS SIMKL/speech fixtures and asserts the exact member anime/show history mutations and zero admin writes. It creates a one-run signing key, installs the signed x86_64 release APK, and launches it. The selected emulator's Milo app is uninstalled during the run; use a disposable emulator with no user data.

Artifacts are written to `/var/tmp/milo-acceptance-<run-id>` by default, or to `--artifact-dir PATH`. The runner removes its temporary config, keys, Compose projects/volumes, API image, processes, and adb reverse rules on exit. `--infra-only` skips Flutter/emulator gates. No external SIMKL or speech service is contacted.

Rollback remains a deployment/operator action: select the explicit previously released image tag with `./deploy.sh <tag>`. The legacy Compose project and its volumes stay separate and untouched; do not point the new deployment at them or restore legacy data into the SIMKL volume. TLS for the public callback remains configured at the external HTTPS proxy, with the exact callback URL preserved.

## Back up PostgreSQL

```bash
docker compose exec -T simkl-postgres sh -c 'pg_dump -U "$POSTGRES_USER" "$POSTGRES_DB"' > milo-simkl-postgres-$(date +%F).sql
```

This dump includes saved conversation threads and their turns. Restrict access and retention for backups accordingly. Deleting a thread or revoking a member removes its active database rows, but does not erase older dumps; expire or securely remove those backups under the operator’s backup policy. Backup deletion also cannot retract text or candidate metadata already delivered to an external model provider, or audio delivered to a speech provider. See [conversation data boundaries](../api/docs/conversation.md#6-model-configuration-and-data-boundary).

Restore only into an empty SIMKL database:

```bash
docker compose exec -T simkl-postgres sh -c 'psql -U "$POSTGRES_USER" "$POSTGRES_DB"' < milo-simkl-postgres-YYYY-MM-DD.sql
```
