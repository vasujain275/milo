#!/usr/bin/env bash
set -euo pipefail
INFRA="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
ROOT="$(cd -- "$INFRA/.." && pwd)"
RUN="$(date -u +%Y%m%dT%H%M%SZ)-$$"
ARTIFACTS="/var/tmp/milo-acceptance-$RUN"
SERIAL=""
INFRA_ONLY=0
CHAT_ONLY="$(printenv MILO_ACCEPTANCE_CHAT_ONLY || true)"
[[ -n "$CHAT_ONLY" ]] || CHAT_ONLY=0
[[ "$CHAT_ONLY" == 0 || "$CHAT_ONLY" == 1 ]] || { echo "MILO_ACCEPTANCE_CHAT_ONLY must be 0 or 1" >&2; exit 2; }
TONIGHT="$(printenv MILO_ACCEPTANCE_TONIGHT || true)"
[[ -n "$TONIGHT" ]] || TONIGHT=0
[[ "$TONIGHT" == 0 || "$TONIGHT" == 1 ]] || { echo "MILO_ACCEPTANCE_TONIGHT must be 0 or 1" >&2; exit 2; }
CHAT_TONIGHT="$(printenv MILO_ACCEPTANCE_CHAT_TONIGHT || true)"
[[ -n "$CHAT_TONIGHT" ]] || CHAT_TONIGHT=0
[[ "$CHAT_TONIGHT" == 0 || "$CHAT_TONIGHT" == 1 ]] || { echo "MILO_ACCEPTANCE_CHAT_TONIGHT must be 0 or 1" >&2; exit 2; }
CHAT_ONLY_BOOL=false
if ((CHAT_ONLY == 1)); then CHAT_ONLY_BOOL=true; fi
IME_SETTING_CHANGED=0
IME_SETTING_ORIGINAL=""
VIEWPORT_SIZE_SAVED=0
VIEWPORT_SIZE_CHANGED=0
VIEWPORT_SIZE_WAS_OVERRIDDEN=0
VIEWPORT_SIZE_ORIGINAL=""
VIEWPORT_DENSITY=0
while (($#)); do
  case "$1" in
    --android-serial) SERIAL="${2:?missing serial}"; shift 2 ;;
    --artifact-dir) ARTIFACTS="${2:?missing path}"; shift 2 ;;
    --infra-only) INFRA_ONLY=1; shift ;;
    -h|--help) echo "Usage: infra/acceptance.sh [--android-serial SERIAL] [--artifact-dir PATH] [--infra-only]"; echo "Set MILO_ACCEPTANCE_TONIGHT=1 to include Tonight journey evidence in the compatible profile."; exit 0 ;;
    *) echo "unknown argument: $1" >&2; exit 2 ;;
  esac
done
WORK="$(mktemp -d "${TMPDIR:-/var/tmp}/milo-acceptance.XXXXXX")"
mkdir -p "$ARTIFACTS"; chmod 700 "$WORK" "$ARTIFACTS"
RUN_SAFE="$(echo "$RUN" | tr '[:upper:]' '[:lower:]' | tr -cd '[:alnum:]')"
FRESH="milo-acc-$RUN_SAFE-f"
OLD="milo-acc-$RUN_SAFE-l"
API_PID=""; SIM_PID=""; FRESH_COMPOSE=(); OLD_COMPOSE=(); IMAGE_REF=""
restore_viewport() {
  ((VIEWPORT_SIZE_CHANGED)) || return 0
  local result=0
  if ((VIEWPORT_SIZE_WAS_OVERRIDDEN)); then
    adb -s "$SERIAL" shell wm size "$VIEWPORT_SIZE_ORIGINAL" >/dev/null || result=$?
  else
    adb -s "$SERIAL" shell wm size reset >/dev/null || result=$?
  fi
  if ((result == 0)); then
    VIEWPORT_SIZE_CHANGED=0
  else
    echo "failed to restore Android display size" >&2
  fi
  return "$result"
}
save_viewport() {
  ((VIEWPORT_SIZE_SAVED)) && return 0
  local size_output density_output
  size_output="$(adb -s "$SERIAL" shell wm size)" || { echo "failed to read Android display size" >&2; return 1; }
  if [[ "$size_output" =~ Override[[:space:]]size:[[:space:]]*([0-9]+x[0-9]+) ]]; then
    VIEWPORT_SIZE_ORIGINAL="${BASH_REMATCH[1]}"
    VIEWPORT_SIZE_WAS_OVERRIDDEN=1
  elif [[ "$size_output" != *"Physical size:"* ]]; then
    echo "could not determine Android display size" >&2
    return 1
  fi
  density_output="$(adb -s "$SERIAL" shell wm density)" || { echo "failed to read Android display density" >&2; return 1; }
  if [[ "$density_output" =~ Override[[:space:]]density:[[:space:]]*([0-9]+) ]]; then
    VIEWPORT_DENSITY="${BASH_REMATCH[1]}"
  elif [[ "$density_output" =~ Physical[[:space:]]density:[[:space:]]*([0-9]+) ]]; then
    VIEWPORT_DENSITY="${BASH_REMATCH[1]}"
  else
    echo "could not determine Android display density" >&2
    return 1
  fi
  if ((VIEWPORT_DENSITY <= 0)); then
    echo "invalid Android display density: $VIEWPORT_DENSITY" >&2
    return 1
  fi
  VIEWPORT_SIZE_SAVED=1
}
set_viewport() {
  local logical_width="$1" logical_height="$2" pixel_width pixel_height
  save_viewport || return 1
  pixel_width=$(((logical_width * VIEWPORT_DENSITY + 80) / 160))
  pixel_height=$(((logical_height * VIEWPORT_DENSITY + 80) / 160))
  if ((pixel_width < 1 || pixel_height < 1 || pixel_width > 16384 || pixel_height > 16384)); then
    echo "computed Android viewport is outside supported bounds: ${pixel_width}x${pixel_height}" >&2
    return 1
  fi
  VIEWPORT_SIZE_CHANGED=1
  adb -s "$SERIAL" shell wm size "${pixel_width}x${pixel_height}" >/dev/null || { echo "failed to set Android viewport to ${logical_width}x${logical_height} logical (${pixel_width}x${pixel_height} pixels)" >&2; return 1; }
  return 0
}
cleanup() {
  local status=$?
  trap - EXIT INT TERM
  if ((VIEWPORT_SIZE_CHANGED)); then
    restore_viewport || { ((status != 0)) || status=1; }
  fi
  if [[ -n "${SERIAL:-}" && "$INFRA_ONLY" == 0 ]]; then
    if ((IME_SETTING_CHANGED)); then
      if [[ "$IME_SETTING_ORIGINAL" == 0 || "$IME_SETTING_ORIGINAL" == 1 ]]; then
        adb -s "$SERIAL" shell settings put secure show_ime_with_hard_keyboard "$IME_SETTING_ORIGINAL" >/dev/null 2>&1 || true
      else
        adb -s "$SERIAL" shell settings delete secure show_ime_with_hard_keyboard >/dev/null 2>&1 || true
      fi
    fi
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
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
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
cp "$ROOT/VERSION" "$WORK/docker-context/VERSION"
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
log "checking hosted and compatible model transports with offline TLS fixtures"
(cd "$ROOT/api" && go test ./internal/conversation/model -count=1) >"$ARTIFACTS/conversation-model.log" 2>&1 || { cat "$ARTIFACTS/conversation-model.log" >&2; fail "conversation model transport tests failed"; }
log "conversation model transport tests passed"
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -keyout "$WORK/key.pem" -out "$WORK/ca.pem" \
  -subj '/CN=Milo acceptance fixture' -addext 'subjectAltName=DNS:localhost,IP:127.0.0.1,IP:10.0.2.2' \
  -addext 'basicConstraints=critical,CA:TRUE' -addext 'keyUsage=critical,digitalSignature,keyEncipherment,keyCertSign' >/dev/null 2>&1
SIMREDIRECT="https://10.0.2.2:$APIPORT/api/v1/auth/simkl/callback"
start_simulator() {
  python3 "$ROOT/test/fixtures/simkl/simulator.py" --host 0.0.0.0 --port "$SIMPORT" --redirect-uri "$SIMREDIRECT" --cert "$WORK/ca.pem" --key "$WORK/key.pem" >>"$ARTIFACTS/simkl-fixture.log" 2>&1 &
  SIM_PID=$!
  for _ in $(seq 1 30); do curl -ksf "https://127.0.0.1:$SIMPORT/__control/stats?account_id=123456" >/dev/null 2>&1 && return 0; sleep 1; done
  return 1
}
start_simulator || fail "SIMKL fixture failed to start"
start_api() {
  env DATABASE_URL="$1" SIMKL_CLIENT_ID=milo-fixture-client SIMKL_CLIENT_SECRET=milo-fixture-secret \
    SIMKL_REDIRECT_URL="https://10.0.2.2:$APIPORT/api/v1/auth/simkl/callback" SIMKL_TOKEN_ENCRYPTION_KEY="$TOKENKEY" \
    SIMKL_SETUP_CREDENTIAL="$SETUP" SPEECH_PROVIDER=custom SPEECH_API_KEY=synthetic-acceptance-key \
    SPEECH_ENDPOINT=https://speech.invalid/v1/audio/transcriptions SPEECH_MODEL=whisper-large-v3-turbo \
    MILO_TEST_SPEECH_TRANSCRIPTS="${MILO_TEST_SPEECH_TRANSCRIPTS:-Mark this episode watched|yes}" \
    AI_WORKFLOWS_ENABLED="${AI_WORKFLOWS_ENABLED:-false}" TONIGHT_AI_ENABLED="${TONIGHT_AI_ENABLED:-false}" \
    MILO_TEST_DISCOVERY_ORIGIN="https://127.0.0.1:$SIMPORT" \
    CONVERSATION_PROVIDER="${CONVERSATION_PROVIDER:-disabled}" \
    CONVERSATION_API_KEY="${CONVERSATION_API_KEY:-}" \
    CONVERSATION_ENDPOINT="${CONVERSATION_ENDPOINT:-}" \
    CONVERSATION_MODEL="${CONVERSATION_MODEL:-}" SSL_CERT_FILE="$WORK/ca.pem" \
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
  IME_SETTING_ORIGINAL="$(adb -s "$SERIAL" shell settings get secure show_ime_with_hard_keyboard | tr -d '\r')"
  adb -s "$SERIAL" shell settings put secure show_ime_with_hard_keyboard 1 >/dev/null
  IME_SETTING_CHANGED=1
  adb -s "$SERIAL" reverse "tcp:$APIPORT" "tcp:$APIPORT" >/dev/null
  adb -s "$SERIAL" reverse "tcp:$SIMPORT" "tcp:$SIMPORT" >/dev/null
  CA64="$(base64 -w0 "$WORK/ca.pem")"
  write_defines() {
    local path="$1" conversation="$2" disabled="$3" speech_disabled="$4" actions="$5" catalog="$6" discovery="$7" recommendations="$8" tonight="${9:-false}" chat_tonight="${10:-false}"
    cat > "$path" <<EOF
{"MILO_TEST_INSTANCE_URL":"https://10.0.2.2:$APIPORT","MILO_TEST_OAUTH_ORIGIN":"https://10.0.2.2:$SIMPORT","MILO_TEST_CA_BASE64":"$CA64","MILO_TEST_SETUP_CREDENTIAL":"$SETUP","MILO_TEST_VOICE":"true","MILO_TEST_CONVERSATION":"$conversation","MILO_TEST_CONVERSATION_DISABLED":"$disabled","MILO_TEST_CONVERSATION_SPEECH_DISABLED":"$speech_disabled","MILO_TEST_CONVERSATION_ACTIONS":"$actions","MILO_TEST_CHAT_ONLY":"$CHAT_ONLY_BOOL","MILO_TEST_CATALOG":"$catalog","MILO_TEST_DISCOVERY":"$discovery","MILO_TEST_RECOMMENDATIONS":"$recommendations","MILO_TEST_TONIGHT":"$tonight","MILO_TEST_CHAT_TONIGHT":"$chat_tonight","MILO_TEST_VISUALS":"true"}
EOF
    chmod 600 "$path"
  }
  capture_visuals() {
    local profile="$1" defines="$2"
    local log_path="$ARTIFACTS/flutter-$profile.log"
    local target line path label viewport evidence feedback_evidence
    target="$ARTIFACTS/visuals/$profile"
    local -a pipeline_status=()
    mkdir -p "$target"; chmod 700 "$ARTIFACTS/visuals" "$target"
    evidence="$target/tonight-evidence.tsv"
    feedback_evidence="$target/feedback-evidence.tsv"
    if [[ "$profile" == compatible && "$TONIGHT" == 1 ]]; then
      : >"$evidence"; chmod 600 "$evidence"
      : >"$feedback_evidence"; chmod 600 "$feedback_evidence"
    fi
    adb -s "$SERIAL" uninstall me.vasujain.milo >/dev/null 2>&1 || true
    set +e
    shopt -s lastpipe
    (cd "$ROOT/app" && flutter test integration_test/simkl_sign_in_test.dart -d "$SERIAL" --dart-define-from-file="$defines") 2>&1 | tee "$log_path" | while IFS= read -r line; do
      if [[ "$line" == *MILO_VIEWPORT\ * ]]; then
        viewport="${line#*MILO_VIEWPORT }"
        viewport="${viewport%% *}"
        case "$viewport" in
          narrow) set_viewport 320 640 || exit 1 ;;
          wide) set_viewport 800 850 || exit 1 ;;
          restore) restore_viewport || exit 1 ;;
          *) echo "unknown Android viewport marker: $viewport" >&2; exit 1 ;;
        esac
      elif [[ "$line" == *MILO_VISUAL\ * ]]; then
        path="${line#*MILO_VISUAL }"
        if [[ "$path" != /data/user/0/me.vasujain.milo/code_cache/milo-visual-*.png ]] || ! adb -s "$SERIAL" exec-out run-as me.vasujain.milo cat "$path" >"$target/${path##*/}"; then
          echo "failed to retain screenshot: $path" >&2
          exit 1
        fi
      elif [[ "$line" == *MILO_VISUAL_DEVICE\ * ]]; then
        label="${line#*MILO_VISUAL_DEVICE }"
        if [[ ! "$label" =~ ^[[:alnum:]_-]+$ ]] || ! adb -s "$SERIAL" exec-out screencap -p >"$target/milo-visual-device-$label.png"; then
          echo "failed to retain device screenshot: $label" >&2
          exit 1
        fi
      elif [[ "$line" == *MILO_TONIGHT_EVIDENCE\ * ]]; then
        label="${line#*MILO_TONIGHT_EVIDENCE }"
        if [[ ! "$label" =~ ^[[:alnum:]_.|:-]+$ ]]; then
          echo "invalid Tonight evidence marker" >&2
          exit 1
        fi
        printf '%s\n' "$label" >>"$evidence"
      elif [[ "$line" == *MILO_FEEDBACK_EVIDENCE\ * ]]; then
        label="${line#*MILO_FEEDBACK_EVIDENCE }"
        if [[ ! "$label" =~ ^[[:alnum:]_.|:-]+$ ]]; then
          echo "invalid feedback evidence marker" >&2
          exit 1
        fi
        printf '%s\n' "$label" >>"$feedback_evidence"
      fi
    done
    pipeline_status=("${PIPESTATUS[@]}")
    shopt -u lastpipe
    set -e
    if ((pipeline_status[0] != 0 || pipeline_status[2] != 0)); then
      tail -100 "$log_path"; fail "Android $profile journey or screenshot capture failed"
    fi
    compgen -G "$target/*.png" >/dev/null || fail "no $profile screenshots were captured"
    if [[ "$profile" == compatible && "$TONIGHT" == 1 ]]; then
      python3 - "$evidence" "$target" "$SERIAL" <<'PY'
import json, pathlib, sys
evidence, target, serial = map(pathlib.Path, sys.argv[1:])
rows = []
for line in evidence.read_text().splitlines():
    label, state, brightness, app_theme, viewport, scale, fixture = line.split("|")
    rows.append({
        "path": f"milo-visual-device-{label}.png",
        "device": f"Android emulator {serial}",
        "viewport": viewport,
        "theme": app_theme,
        "app_theme": app_theme,
        "platform_brightness": brightness,
        "text_scale": float(scale),
        "state": state,
        "synthetic_fixture": fixture,
    })
manifest = {
    "surface": "Tonight recommendation flow",
    "profile": "local compatible-model fixture run",
    "evidence": rows,
}
(target / "manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")
(target / "manifest.json").chmod(0o600)
PY
      python3 - "$feedback_evidence" "$target" "$SERIAL" <<'PY'
import json, pathlib, sys
evidence, target, serial = map(pathlib.Path, sys.argv[1:])
rows = []
for line in evidence.read_text().splitlines():
    label, state, brightness, app_theme, viewport, scale, fixture = line.split("|")
    rows.append({
        "path": f"visuals/{target.name}/milo-visual-device-{label}.png",
        "device": f"Android emulator {serial}",
        "viewport": viewport,
        "theme": app_theme,
        "app_theme": app_theme,
        "platform_brightness": brightness,
        "text_scale": float(scale),
        "state": state,
        "synthetic_fixture": fixture,
        "overlay": fixture if "controlled-feedback-503" in fixture or fixture.startswith("synthetic-old-") else None,
    })
manifest = {
    "surface": "Recommendation feedback controls",
    "profile": "local compatible-model fixture run",
    "evidence": rows,
}
(target / "feedback-manifest.json").write_text(json.dumps(manifest, indent=2) + "\n")
(target / "feedback-manifest.json").chmod(0o600)
PY
    fi
  }
  write_defines "$WORK/defines-disabled.json" true true true false false false false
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
  if ((CHAT_ONLY == 0)); then
  log "running model-disabled and conversation speech-disabled Android profile"
  capture_visuals disabled "$WORK/defines-disabled.json"
  for account in 123456 654321; do curl -ksf "https://127.0.0.1:$SIMPORT/__control/stats?account_id=$account" >"$ARTIFACTS/disabled-stats-$account.json"; done
  python3 - "$ARTIFACTS/disabled-stats-123456.json" "$ARTIFACTS/disabled-stats-654321.json" <<'PY'
import json, sys
stats = [json.load(open(p)) for p in sys.argv[1:]]
admin, member = (x[0] if isinstance(x, list) else x for x in stats)
assert admin.get("history", []) == [], admin
assert admin.get("status_writes", []) == [], admin
assert admin.get("model_requests", 0) == 0, admin
rows = member.get("history", [])
assert len(rows) == 2, rows
assert any(r.get("media_type") == "anime" and r.get("simkl_id") == 9105 and r.get("episode") == 403 for r in rows), rows
assert any(r.get("media_type") == "shows" and r.get("simkl_id") == 9105 and r.get("season") == 1 and r.get("episode") == 9 for r in rows), rows
assert member.get("status_writes", []) == [], member
assert member.get("model_requests", 0) == 0, member
print("disabled profile: member has anime E403 and TV S1E9; no model/status writes; admin has no writes")
PY
  fi
  log "creating independent PostgreSQL database for compatible-model profile"
  kill "$API_PID"; wait "$API_PID" 2>/dev/null || true; API_PID=""
  kill "$SIM_PID"; wait "$SIM_PID" 2>/dev/null || true; SIM_PID=""
  docker exec "$FRESHCID" createdb -U milo milo_compatible
  COMPATURL="postgres://milo:$DBPASS@127.0.0.1:$FRESHDB/milo_compatible?sslmode=disable"
  start_simulator || fail "SIMKL fixture failed to restart for compatible profile"
  TONIGHT_AI=false
  if ((TONIGHT == 1 || CHAT_TONIGHT == 1)); then TONIGHT_AI=true; fi
  MILO_TEST_SPEECH_TRANSCRIPTS='Mark this episode watched|yes|Something lighter|Mark the show Slice Sixteen Fixture Show S2E4 watched|yes' \
    AI_WORKFLOWS_ENABLED=true \
    TONIGHT_AI_ENABLED="$TONIGHT_AI" \
    CONVERSATION_PROVIDER=compatible CONVERSATION_API_KEY=synthetic-acceptance-key \
    CONVERSATION_ENDPOINT="https://127.0.0.1:$SIMPORT/v1/chat/completions" CONVERSATION_MODEL=fixture-model \
    start_api "$COMPATURL" "$ARTIFACTS/compatible-api.log"
  ready "$ARTIFACTS/compatible-api.log" || fail "compatible-model API startup/readiness failed"
  if ((CHAT_ONLY == 1)); then
    if [[ "$TONIGHT" == 1 ]]; then
      write_defines "$WORK/defines-compatible.json" true false true true false false false true true
    elif [[ "$CHAT_TONIGHT" == 1 ]]; then
      write_defines "$WORK/defines-compatible.json" true false true true false false false false true
    else
      write_defines "$WORK/defines-compatible.json" true false true true false false false
    fi
  else
    if [[ "$TONIGHT" == 1 ]]; then
      write_defines "$WORK/defines-compatible.json" true false false true true true true true
    else
      write_defines "$WORK/defines-compatible.json" true false false true true true true
    fi
  fi
  log "running compatible-model conversation proposal and confirmed-write Android profile"
  capture_visuals compatible "$WORK/defines-compatible.json"
  for account in 123456 654321; do curl -ksf "https://127.0.0.1:$SIMPORT/__control/stats?account_id=$account" >"$ARTIFACTS/compatible-stats-$account.json"; done
  if ((CHAT_ONLY == 1)); then
  if [[ "$TONIGHT" == 1 ]]; then
  python3 - "$ARTIFACTS/compatible-stats-123456.json" "$ARTIFACTS/compatible-stats-654321.json" <<'PY'
import json, sys
stats = [json.load(open(p)) for p in sys.argv[1:]]
admin, member = (x[0] if isinstance(x, list) else x for x in stats)
assert admin.get("history", []) == [], admin
assert admin.get("status_writes", []) == [], admin
assert member.get("history", []) == [], member
assert member.get("status_writes", []) == [], member
assert member.get("model_requests") == 0, member
print("Tonight-only profile: no model calls or library writes")
PY
  else
  python3 - "$ARTIFACTS/compatible-stats-123456.json" "$ARTIFACTS/compatible-stats-654321.json" "$CHAT_TONIGHT" <<'PY'
import json, sys
stats = [json.load(open(p)) for p in sys.argv[1:3]]
chat_tonight = sys.argv[3] == "1"
admin, member = (x[0] if isinstance(x, list) else x for x in stats)
assert admin.get("history", []) == [], admin
assert admin.get("status_writes", []) == [], admin
assert member.get("history", []) == [], member
assert member.get("status_writes", []) == [], member
expected_calls = 3 if chat_tonight else 2
assert member.get("model_requests") == expected_calls, member
print(f"chat-only profile: {expected_calls} model calls; no library writes")
PY
  fi
  else
  python3 - "$ARTIFACTS/compatible-stats-123456.json" "$ARTIFACTS/compatible-stats-654321.json" <<'PY'
import json, sys
stats = [json.load(open(p)) for p in sys.argv[1:]]
admin, member = (x[0] if isinstance(x, list) else x for x in stats)
assert admin.get("history", []) == [], admin
assert admin.get("status_writes", []) == [], admin
assert admin.get("model_requests") == 4, admin
history = member.get("history", [])
assert len(history) == 3, history
assert any(r.get("media_type") == "anime" and r.get("simkl_id") == 9105 and r.get("episode") == 403 for r in history), history
assert any(r.get("media_type") == "shows" and r.get("simkl_id") == 9105 and r.get("season") == 1 and r.get("episode") == 9 for r in history), history
assert any(r.get("media_type") == "shows" and r.get("simkl_id") == 9160 and r.get("season") == 2 and r.get("episode") == 4 for r in history), history
assert member.get("status_writes", []) == [
    {"media_type": "movies", "simkl_id": 9111, "to": "plantowatch"},
    {"media_type": "shows", "simkl_id": 9111, "to": "plantowatch"},
], member
assert member.get("model_requests") == 4, member
assert (member.get("requests") or {}).get("history") == 3, member
assert (member.get("requests") or {}).get("add-to-list") == 2, member
assert sum((x.get("requests") or {}).get("discover/trending/today_100", 0) for x in (admin, member)) == 1, (admin, member)
print("compatible profile: 4 model calls, catalog/discovery reads, two typed Watchlist writes and three exact episode records; admin has no writes")
PY
  fi
  log "installing and launching signed release APK"
  adb -s "$SERIAL" uninstall me.vasujain.milo >/dev/null 2>&1 || true
  adb -s "$SERIAL" install "$RELEASE" >"$ARTIFACTS/release-install.log"
  adb -s "$SERIAL" shell monkey -p me.vasujain.milo 1 >"$ARTIFACTS/release-launch.log" 2>&1
  log "release install/launch passed"
fi
log "acceptance passed; artifacts: $ARTIFACTS"
