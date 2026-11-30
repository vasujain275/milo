#!/usr/bin/env bash
set -euo pipefail
INFRA="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd -- "$INFRA/.." && pwd)"
RUN="$(date -u +%Y%m%dT%H%M%SZ)-$$"
ARTIFACTS="/var/tmp/milo-acceptance-$RUN"
SERIAL=""
INFRA_ONLY=0
while (($#)); do
  case "$1" in
    --android-serial) SERIAL="${2:?missing serial}"; shift 2 ;;
    --artifact-dir) ARTIFACTS="${2:?missing path}"; shift 2 ;;
    --infra-only) INFRA_ONLY=1; shift ;;
    -h|--help) echo "Usage: infra/acceptance.sh [--android-serial SERIAL] [--artifact-dir PATH] [--infra-only]"; exit 0 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done
WORK="$(mktemp -d "${TMPDIR:-/var/tmp}/milo-acceptance.XXXXXX")"
mkdir -p "$ARTIFACTS"; chmod 700 "$WORK" "$ARTIFACTS"
RUN_SAFE="$(echo "$RUN" | tr '[:upper:]' '[:lower:]' | tr -cd '[:alnum:]')"
FRESH="milo-acc-$RUN_SAFE-f"
OLD="milo-acc-$RUN_SAFE-l"
API_PID=""; SIM_PID=""; FRESH_COMPOSE=(); OLD_COMPOSE=(); IMAGE_REF=""
cleanup() {
  local status=$?
  trap - EXIT INT TERM
  if [[ -n "${SERIAL:-}" && "$INFRA_ONLY" == 0 ]]; then
    [[ -z "${APIPORT:-}" ]] || adb -s "$SERIAL" reverse --remove "tcp:$APIPORT" >/dev/null 2>&1 || true
    [[ -z "${SIMPORT:-}" ]] || adb -s "$SERIAL" reverse --remove "tcp:$SIMPORT" >/dev/null 2>&1 || true
  fi
  for pid in "$API_PID" "$SIM_PID"; do [[ -z "$pid" ]] || kill "$pid" 2>/dev/null || true; done
  "${FRESH_COMPOSE[@]}" down --volumes --remove-orphans >/dev/null 2>&1 || true
  if ((${#OLD_COMPOSE[@]})); then "${OLD_COMPOSE[@]}" down --volumes --remove-orphans >/dev/null 2>&1 || true; fi
  [[ -z "$IMAGE_REF" ]] || docker image rm "$IMAGE_REF" >/dev/null 2>&1 || true
  rm -rf -- "$WORK"
  exit "$status"
}
trap cleanup EXIT INT TERM
fail() { echo "FAIL: $*" >&2; exit 1; }
need() { command -v "$1" >/dev/null 2>&1 || fail "missing required command: $1"; }
log() { echo "[$(date -u +%H:%M:%S)] $*" | tee -a "$ARTIFACTS/runner.log"; }
for c in docker go python3 openssl curl; do need "$c"; done
docker compose version | grep -F 'Docker Compose version 5.6.1' >/dev/null || fail "requires Docker Compose 5.6.1"
go version | grep -E 'go1\.25\.[0-9]+' >/dev/null || fail "requires Go 1.25.x"
if ((INFRA_ONLY == 0)); then
  for c in flutter adb keytool; do need "$c"; done
  [[ "$(flutter --version | head -1)" == *"Flutter 3.50.1"* ]] || fail "requires Flutter 3.50.1"
  [[ -n "$SERIAL" ]] || SERIAL="$(adb devices | awk '$2=="device" && $1~/^emulator-/{print $1; exit}')"
  [[ -n "$SERIAL" ]] || fail "start a dedicated Android emulator or pass --android-serial"
  [[ "$(adb -s "$SERIAL" shell getprop ro.kernel.qemu | tr -d '\r')" == 1 ]] || fail "refusing to modify a non-emulator device"
fi
log "Docker $(docker --version); Compose $(docker compose version); $(go version); $(python3 --version)"
((INFRA_ONLY)) || log "Flutter $(flutter --version | head -1); Android $SERIAL"

# Copy the production Compose definition but point its env_file at private fixture config.
sed "s#- ./.env#- $WORK/runtime.env#" "$INFRA/docker-compose.yml" > "$WORK/compose.yml"
cat > "$WORK/ports.yml" <<'EOF'
services:
  simkl-postgres:
    ports:
      - "127.0.0.1::5432"
EOF
DBPASS="$(openssl rand -hex 24)"; SETUP="$(openssl rand -hex 32)"
TOKENKEY="$(openssl rand -base64 48 | tr -d '\n')"
APIPORT="$(python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1]);s.close()')"
SIMPORT="$(python3 -c 'import socket;s=socket.socket();s.bind(("127.0.0.1",0));print(s.getsockname()[1]);s.close()')"
IMAGE_REF="milo-acceptance-$RUN_SAFE:local"
cat > "$WORK/compose.env" <<EOF
MILO_IMAGE=milo-acceptance-$RUN_SAFE
MILO_VERSION=local
COMPOSE_PROJECT_NAME=$FRESH
POSTGRES_DB=milo
POSTGRES_USER=milo
POSTGRES_PASSWORD=$DBPASS
DATABASE_URL=postgres://milo:$DBPASS@simkl-postgres:5432/milo?sslmode=disable
API_HOST_PORT=127.0.0.1:$APIPORT
EOF
cat > "$WORK/runtime.env" <<EOF
AUTO_MIGRATE=true
PORT=8080
POSTGRES_DB=milo
POSTGRES_USER=milo
POSTGRES_PASSWORD=$DBPASS
DATABASE_URL=postgres://milo:$DBPASS@simkl-postgres:5432/milo?sslmode=disable
SIMKL_CLIENT_ID=milo-fixture-client
SIMKL_CLIENT_SECRET=milo-fixture-secret
SIMKL_REDIRECT_URL=https://10.0.2.2:$APIPORT/api/v1/auth/simkl/callback
SIMKL_TOKEN_ENCRYPTION_KEY=$TOKENKEY
SIMKL_SETUP_CREDENTIAL=$SETUP
SPEECH_PROVIDER=custom
SPEECH_API_KEY=synthetic-acceptance-key
SPEECH_ENDPOINT=https://speech.invalid/v1/audio/transcriptions
SPEECH_MODEL=whisper-large-v3-turbo
EOF
chmod 600 "$WORK/compose.env" "$WORK/runtime.env"
FRESH_COMPOSE=(docker compose --project-name "$FRESH" --project-directory "$WORK" --env-file "$WORK/compose.env" -f "$WORK/compose.yml" -f "$WORK/ports.yml")
log "starting fresh disposable PostgreSQL volume ($FRESH)"
log "building pinned production API image $IMAGE_REF"
mkdir -p "$WORK/docker-context/api"
cp -a "$ROOT/api/go.mod" "$ROOT/api/go.sum" "$ROOT/api/cmd" "$ROOT/api/internal" "$WORK/docker-context/api/"
docker build --file "$INFRA/api/Dockerfile" --tag "$IMAGE_REF" "$WORK/docker-context" >"$ARTIFACTS/docker-build.log" 2>&1 || { tail -100 "$ARTIFACTS/docker-build.log"; fail "pinned production API image build failed"; }
"${FRESH_COMPOSE[@]}" up -d simkl-postgres >"$ARTIFACTS/fresh-compose.log" 2>&1
FRESHDB="$("${FRESH_COMPOSE[@]}" port simkl-postgres 5432 | sed 's/.*://')"
FRESHURL="postgres://milo:$DBPASS@127.0.0.1:$FRESHDB/milo?sslmode=disable"
FRESHCID="$("${FRESH_COMPOSE[@]}" ps -q simkl-postgres)"
for _ in $(seq 1 60); do docker exec "$FRESHCID" psql -U milo -d milo -Atc 'SELECT 1' >/dev/null 2>&1 && break; sleep 1; done
docker exec "$FRESHCID" psql -U milo -d milo -Atc 'SELECT 1' >/dev/null 2>&1 || fail "fresh PostgreSQL not ready"

log "starting production Compose API and checking container /ready"
"${FRESH_COMPOSE[@]}" up -d simkl-api >"$ARTIFACTS/production-compose.log" 2>&1 || { cat "$ARTIFACTS/production-compose.log" >&2; fail "production Compose API startup failed"; }
PRODCID="$("${FRESH_COMPOSE[@]}" ps -q simkl-api)"
wait_prod_ready() {
  for _ in $(seq 1 90); do
    status="$(docker inspect -f '{{.State.Health.Status}}' "$PRODCID" 2>/dev/null || true)"
    if [[ "$status" == healthy ]] && "${FRESH_COMPOSE[@]}" exec -T simkl-api curl -fsS http://127.0.0.1:8080/ready >/dev/null 2>&1; then return 0; fi
    if [[ "$status" == unhealthy || "$status" == exited ]]; then "${FRESH_COMPOSE[@]}" logs simkl-api >"$ARTIFACTS/production-api.log" 2>&1; cat "$ARTIFACTS/production-api.log" >&2; return 1; fi
    sleep 1
  done
  "${FRESH_COMPOSE[@]}" logs simkl-api >"$ARTIFACTS/production-api.log" 2>&1
  cat "$ARTIFACTS/production-api.log" >&2
  return 1
}
wait_prod_ready || fail "production Compose API did not become ready"
log "production Compose API ready; restarting container"
"${FRESH_COMPOSE[@]}" restart simkl-api >"$ARTIFACTS/production-restart.log" 2>&1
PRODCID="$("${FRESH_COMPOSE[@]}" ps -q simkl-api)"
wait_prod_ready || fail "production Compose API did not recover after restart"
"${FRESH_COMPOSE[@]}" stop simkl-api >/dev/null
"${FRESH_COMPOSE[@]}" rm -f simkl-api >/dev/null
log "production Compose API readiness/restart passed"

log "checking Free/PRO/VIP quota caps and cooldown behavior in isolated PostgreSQL databases"
(cd "$ROOT/api" && MILO_TEST_DATABASE_URL="$FRESHURL" go test -tags=integration ./internal/auth -run TestLibraryDocumentedQuotaProfilesPostgres -count=1) >"$ARTIFACTS/quota-profiles.log" 2>&1 || { cat "$ARTIFACTS/quota-profiles.log" >&2; fail "documented quota profile test failed"; }
log "documented quota profile integration test passed"

log "building production-compatible Go integration entrypoint"
(cd "$ROOT/api" && go build -tags=integration -o "$WORK/milo-instance" ./test/instance) >"$ARTIFACTS/go-build.log" 2>&1
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -keyout "$WORK/key.pem" -out "$WORK/ca.pem" \
  -subj '/CN=Milo acceptance fixture' -addext 'subjectAltName=DNS:localhost,IP:127.0.0.1,IP:10.0.2.2' \
  -addext 'basicConstraints=critical,CA:TRUE' -addext 'keyUsage=critical,digitalSignature,keyEncipherment,keyCertSign' >/dev/null 2>&1
SIMREDIRECT="https://10.0.2.2:$APIPORT/api/v1/auth/simkl/callback"
python3 "$ROOT/test/fixtures/simkl/simulator.py" --host 0.0.0.0 --port "$SIMPORT" --redirect-uri "$SIMREDIRECT" --cert "$WORK/ca.pem" --key "$WORK/key.pem" >"$ARTIFACTS/simkl-fixture.log" 2>&1 &
SIM_PID=$!
for _ in $(seq 1 30); do curl -ksf "https://127.0.0.1:$SIMPORT/__control/stats?account_id=123456" >/dev/null 2>&1 && break; sleep 1; done
curl -ksf "https://127.0.0.1:$SIMPORT/__control/stats?account_id=123456" >/dev/null 2>&1 || fail "SIMKL fixture failed to start"
start_api() {
  env DATABASE_URL="$1" SIMKL_CLIENT_ID=milo-fixture-client SIMKL_CLIENT_SECRET=milo-fixture-secret \
    SIMKL_REDIRECT_URL="https://10.0.2.2:$APIPORT/api/v1/auth/simkl/callback" SIMKL_TOKEN_ENCRYPTION_KEY="$TOKENKEY" \
    SIMKL_SETUP_CREDENTIAL="$SETUP" SPEECH_PROVIDER=custom SPEECH_API_KEY=synthetic-acceptance-key \
    SPEECH_ENDPOINT=https://speech.invalid/v1/audio/transcriptions SPEECH_MODEL=whisper-large-v3-turbo \
    MILO_TEST_SIMKL_ORIGIN="https://127.0.0.1:$SIMPORT" MILO_TEST_SIMKL_BROWSER_ORIGIN="https://10.0.2.2:$SIMPORT" \
    MILO_TEST_TLS_CA="$WORK/ca.pem" MILO_TEST_TLS_CERT="$WORK/ca.pem" MILO_TEST_TLS_KEY="$WORK/key.pem" \
    MILO_TEST_SPEECH_FIXTURE=1 MILO_TEST_LISTEN="0.0.0.0:$APIPORT" "$WORK/milo-instance" >"$2" 2>&1 &
  API_PID=$!
}
ready() {
  for _ in $(seq 1 60); do
    curl -sf --cacert "$WORK/ca.pem" "https://127.0.0.1:$APIPORT/ready" >/dev/null 2>&1 && return 0
    kill -0 "$API_PID" 2>/dev/null || { cat "$1" >&2; return 1; }
    sleep 1
  done
  cat "$1" >&2; return 1
}
start_api "$FRESHURL" "$ARTIFACTS/fresh-api.log"
ready "$ARTIFACTS/fresh-api.log" || fail "fresh API startup/readiness failed"
log "fresh API ready; restart check"
kill "$API_PID"; wait "$API_PID" 2>/dev/null || true; API_PID=""
start_api "$FRESHURL" "$ARTIFACTS/restart-api.log"
ready "$ARTIFACTS/restart-api.log" || fail "API readiness after restart failed"
kill "$API_PID"; wait "$API_PID" 2>/dev/null || true; API_PID=""

OLDENV="$WORK/old.env"
sed "s/$FRESH/$OLD/g" "$WORK/compose.env" > "$OLDENV"
OLD_COMPOSE=(docker compose --project-name "$OLD" --project-directory "$WORK" --env-file "$OLDENV" -f "$WORK/compose.yml" -f "$WORK/ports.yml")
log "starting separate synthetic legacy/archive volume ($OLD)"
"${OLD_COMPOSE[@]}" up -d simkl-postgres >"$ARTIFACTS/legacy-compose.log" 2>&1
OLDCID="$("${OLD_COMPOSE[@]}" ps -q simkl-postgres)"
OLDDB="$("${OLD_COMPOSE[@]}" port simkl-postgres 5432 | sed 's/.*://')"
OLDURL="postgres://milo:$DBPASS@127.0.0.1:$OLDDB/milo?sslmode=disable"
for _ in $(seq 1 60); do docker exec "$OLDCID" psql -U milo -d milo -Atc 'SELECT 1' >/dev/null 2>&1 && break; sleep 1; done
docker exec "$OLDCID" psql -U milo -d milo -Atc 'SELECT 1' >/dev/null 2>&1 || fail "legacy PostgreSQL not ready"
docker exec "$OLDCID" psql -U milo -d milo -v ON_ERROR_STOP=1 -c "CREATE TABLE public.users (id BIGINT PRIMARY KEY, username TEXT NOT NULL); INSERT INTO public.users VALUES (1, 'synthetic-archive');" >/dev/null
start_api "$OLDURL" "$ARTIFACTS/legacy-api.log"
OLDPID="$API_PID"
if wait "$OLDPID"; then fail "API accepted legacy schema"; fi
API_PID=""
grep -F 'test API schema initialization failed' "$ARTIFACTS/legacy-api.log" >/dev/null || fail "old-schema refusal not observed"
[[ "$(docker exec "$OLDCID" psql -U milo -d milo -Atc 'SELECT username FROM public.users WHERE id=1')" == synthetic-archive ]] || fail "legacy archive row changed"
log "old schema refused; synthetic archived row preserved"

# The legacy refusal intentionally exits its process; bring the fresh instance back for the app journey.
start_api "$FRESHURL" "$ARTIFACTS/final-api.log"
ready "$ARTIFACTS/final-api.log" || fail "fresh API failed to restart after legacy refusal"
log "fresh API ready for Android journey"

if ((INFRA_ONLY == 0)); then
  adb -s "$SERIAL" reverse "tcp:$APIPORT" "tcp:$APIPORT" >/dev/null
  adb -s "$SERIAL" reverse "tcp:$SIMPORT" "tcp:$SIMPORT" >/dev/null
  CA64="$(base64 -w0 "$WORK/ca.pem")"
  cat > "$WORK/defines.json" <<EOF
{"MILO_TEST_INSTANCE_URL":"https://10.0.2.2:$APIPORT","MILO_TEST_OAUTH_ORIGIN":"https://10.0.2.2:$SIMPORT","MILO_TEST_CA_BASE64":"$CA64","MILO_TEST_SETUP_CREDENTIAL":"$SETUP","MILO_TEST_VOICE":"true"}
EOF
  chmod 600 "$WORK/defines.json"
  KEYSTORE="$WORK/test-key.jks"
  keytool -genkeypair -noprompt -keystore "$KEYSTORE" -storepass acceptance-only -keypass acceptance-only -alias milo-acceptance -keyalg RSA -keysize 2048 -validity 1 -dname 'CN=Milo acceptance only' >/dev/null 2>&1
  log "building x86_64 release APK with disposable signing key"
  (cd "$ROOT/app" && ANDROID_KEYSTORE_PATH="$KEYSTORE" ANDROID_KEYSTORE_PASSWORD=acceptance-only ANDROID_KEY_ALIAS=milo-acceptance ANDROID_KEY_PASSWORD=acceptance-only flutter build apk --release --target-platform android-x64) >"$ARTIFACTS/release-build.log" 2>&1 || { tail -100 "$ARTIFACTS/release-build.log"; fail "release package failed"; }
  RELEASE="$ROOT/app/build/app/outputs/flutter-apk/app-release.apk"
  cp "$RELEASE" "$ARTIFACTS/milo-release.apk"
  SDK="${ANDROID_SDK_ROOT:-${ANDROID_HOME:-$HOME/Android/Sdk}}"
  SIGNER="$(find "$SDK/build-tools" -name apksigner -type f | sort -V | tail -1)"
  [[ -x "$SIGNER" ]] || fail "apksigner unavailable"
  "$SIGNER" verify --print-certs "$RELEASE" >"$ARTIFACTS/signature.txt"
  adb -s "$SERIAL" uninstall me.vasujain.milo >/dev/null 2>&1 || true
  (cd "$ROOT/app" && flutter test integration_test/simkl_sign_in_test.dart -d "$SERIAL" --dart-define-from-file="$WORK/defines.json") >"$ARTIFACTS/flutter-integration.log" 2>&1 || { tail -100 "$ARTIFACTS/flutter-integration.log"; fail "Android core journey failed"; }
  for account in 123456 654321; do curl -ksf "https://127.0.0.1:$SIMPORT/__control/stats?account_id=$account" >"$ARTIFACTS/stats-$account.json"; done
  python3 - "$ARTIFACTS/stats-123456.json" "$ARTIFACTS/stats-654321.json" <<'PY'
import json, sys
stats = [json.load(open(p)) for p in sys.argv[1:]]
admin, member = (x[0] if isinstance(x, list) else x for x in stats)
assert admin.get("history", []) == [], admin
rows = member.get("history", [])
assert len(rows) == 2, rows
assert any(r.get("media_type") == "anime" and r.get("simkl_id") == 9105 and r.get("episode") == 403 for r in rows), rows
assert any(r.get("media_type") == "shows" and r.get("simkl_id") == 9105 and r.get("season") == 1 and r.get("episode") == 9 for r in rows), rows
print("fixture state: member has anime E403 and TV S1E9; admin has no writes")
PY
  log "installing and launching signed release APK"
  adb -s "$SERIAL" uninstall me.vasujain.milo >/dev/null 2>&1 || true
  adb -s "$SERIAL" install "$RELEASE" >"$ARTIFACTS/release-install.log"
  adb -s "$SERIAL" shell monkey -p me.vasujain.milo 1 >"$ARTIFACTS/release-launch.log" 2>&1
  log "release install/launch passed"
fi
log "acceptance passed; artifacts: $ARTIFACTS"
