#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
COMPOSE_FILE="$SCRIPT_DIR/docker-compose.yml"
ENV_FILE="$SCRIPT_DIR/.env"
TOKEN_FILE="$SCRIPT_DIR/GHCR_TOKEN"
PROJECT_NAME="milo-simkl"
DEFAULT_IMAGE="ghcr.io/vasujain275/milo"
GHCR_USERNAME="${GHCR_USERNAME:-vasujain275}"

usage() {
  echo "Usage: $0 <candidate-image-tag>" >&2
}

if [[ $# -ne 1 ]]; then
  usage
  exit 1
fi

if [[ ! "$1" =~ ^[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$ || "$1" == "latest" ]]; then
  echo "candidate-image-tag must be an explicit tag other than latest" >&2
  exit 1
fi

if ! command -v docker >/dev/null 2>&1; then
  echo "docker not found" >&2
  exit 1
fi

if ! docker compose version >/dev/null 2>&1; then
  echo "docker compose not found" >&2
  exit 1
fi

if [[ ! -f "$ENV_FILE" ]]; then
  echo "missing env file: $ENV_FILE" >&2
  exit 1
fi

set -a
# shellcheck disable=SC1090
source "$ENV_FILE"
set +a

MILO_IMAGE="${MILO_IMAGE:-$DEFAULT_IMAGE}"
MILO_VERSION="$1"
export MILO_IMAGE MILO_VERSION
IMAGE_REF="$MILO_IMAGE:$MILO_VERSION"
COMPOSE=(docker compose --project-name "$PROJECT_NAME" --project-directory "$SCRIPT_DIR" --env-file "$ENV_FILE" -f "$COMPOSE_FILE")

ensure_ghcr_auth() {
  if docker manifest inspect "$IMAGE_REF" >/dev/null 2>&1; then
    return 0
  fi

  if [[ ! -s "$TOKEN_FILE" ]]; then
    echo "GHCR access failed and token file missing: $TOKEN_FILE" >&2
    exit 1
  fi

  docker login ghcr.io -u "$GHCR_USERNAME" --password-stdin < "$TOKEN_FILE"
  docker manifest inspect "$IMAGE_REF" >/dev/null
}

ensure_ghcr_auth
"${COMPOSE[@]}" pull
"${COMPOSE[@]}" up -d
"${COMPOSE[@]}" ps
