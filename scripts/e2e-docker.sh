#!/usr/bin/env bash
# Live Docker validation for one catalog service.
#
# Usage: scripts/e2e-docker.sh <service-id> <image> <host-port> [health-path]
# Example: scripts/e2e-docker.sh caddy caddy:latest 18080 /
#          scripts/e2e-docker.sh sonarr lscr.io/linuxserver/sonarr:latest 18989 /
#          MODE=job scripts/e2e-docker.sh configarr ghcr.io/raydak-labs/configarr:latest 0
#
# Builds arrpilot into a temp dir, writes a single-service config rooted
# in the temp dir, runs `arrpilot install` (which renders Compose and
# runs `docker compose up`), polls the service over HTTP, then tears
# everything down (`docker compose down -v`, temp dir removed — set
# KEEP=1 to preserve the work dir and running stack for debugging).
#
# MODE=job validates a one-shot tools-profile job (Configarr) instead:
# `arrpilot install` must render the generated config and start nothing,
# then `arrpilot configarr` runs `docker compose run --rm configarr`.
# The job passes when that command exits 0.
set -euo pipefail

SVC="${1:?service id required}"
IMAGE="${2:?image required}"
PORT="${3:?host port required}"
HEALTH_PATH="${4:-/}"

REPO_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
WORK="$(mktemp -d /tmp/arrpilot-e2e.XXXXXXXX)"
cleanup() {
  if [ "${KEEP:-0}" != "1" ]; then
    if [ -f "$WORK/root/compose/compose.yaml" ]; then
      docker compose -f "$WORK/root/compose/compose.yaml" down -v >/dev/null 2>&1 || true
    fi
    # Container-created files may be owned by the service user; fall
    # back to removing the tree as root inside a throwaway container.
    rm -rf "$WORK" 2>/dev/null || docker run --rm -v "$(dirname "$WORK"):/host" alpine rm -rf "/host/$(basename "$WORK")"
  else
    echo "KEEP=1: work dir preserved at $WORK" >&2
  fi
}
trap cleanup EXIT

mkdir -p "$WORK/data/torrents/incomplete" "$WORK/data/media/movies" \
  "$WORK/data/media/tv" "$WORK/data/media/music" "$WORK/data/backups"

cat > "$WORK/arrpilot.yaml" <<EOF
version: 1
installation:
  name: home-media
  root: $WORK/root
  timezone: UTC
  puid: 1000
  pgid: 1000
paths:
  data: $WORK/data
  downloads: $WORK/data/torrents
  incomplete: $WORK/data/torrents/incomplete
  movies: $WORK/data/media/movies
  television: $WORK/data/media/tv
  music: $WORK/data/media/music
  backups: $WORK/data/backups
services:
  $SVC: {enabled: true, port: $PORT, image: $IMAGE}
network:
  exposure: lan
quality:
  preset: balanced
EOF

(cd "$REPO_DIR" && go build -o "$WORK/arrpilot" ./cmd/arrpilot)
echo "== installing $SVC ($IMAGE) on port $PORT"
"$WORK/arrpilot" install --config "$WORK/arrpilot.yaml" --non-interactive --json | head -c 2000
echo

if [ "${MODE:-service}" = "job" ]; then
  echo "== running one-shot job: arrpilot configarr"
  if "$WORK/arrpilot" configarr --config "$WORK/arrpilot.yaml"; then
    echo "job $SVC exited 0"
    exit 0
  fi
  echo "job $SVC failed: arrpilot configarr exited non-zero" >&2
  docker compose -f "$WORK/root/compose/compose.yaml" ps -a >&2 || true
  docker compose -f "$WORK/root/compose/compose.yaml" logs --tail 80 configarr >&2 || true
  exit 1
fi

echo "== polling http://127.0.0.1:$PORT$HEALTH_PATH"
deadline=$(( $(date +%s) + 240 ))
code="000"
while [ "$(date +%s)" -lt "$deadline" ]; do
  code="$(curl -s -o /dev/null -w '%{http_code}' "http://127.0.0.1:$PORT$HEALTH_PATH" || true)"
  if [ "$code" != "000" ]; then
    echo "service answered HTTP $code"
    exit 0
  fi
  # Also accept a container that is up but whose HTTP probe via curl
  # raced startup; keep polling until deadline regardless.
  sleep 5
done
echo "service did not answer on port $PORT (last code $code)" >&2
docker compose -f "$WORK/root/compose/compose.yaml" ps >&2 || true
docker compose -f "$WORK/root/compose/compose.yaml" logs --tail 50 >&2 || true
exit 1
