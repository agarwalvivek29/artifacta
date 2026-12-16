#!/usr/bin/env bash
# rollback-check.sh — prove that an older release still runs on data written by
# this checkout (spec 48, ADR-0032). Builds both binaries and goes
# new → old → new on one data set, through the HTTP API.
#
# Usage: scripts/rollback-check.sh [tag]          (default v0.3.0)
#   ROLLBACK_DATABASE_URL=postgres://…  also checks Postgres. Use an empty database.
set -euo pipefail

OLD_TAG="${1:-v0.3.0}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TMP="$(mktemp -d)"
PORT="${ROLLBACK_PORT:-8497}"
URL="http://127.0.0.1:$PORT"
PID=""
stop() { if [ -n "$PID" ]; then kill "$PID" 2>/dev/null || true; wait "$PID" 2>/dev/null || true; PID=""; fi; }
trap 'stop; rm -rf "$TMP"' EXIT

echo "building $OLD_TAG and this checkout"
mkdir "$TMP/old"
git -C "$ROOT" archive "$OLD_TAG" services/artifacta-api packages/schema/generated/go | tar -x -C "$TMP/old"
(cd "$TMP/old/services/artifacta-api" && go build -o "$TMP/artifacta-old" ./cmd/artifacta)
(cd "$ROOT/services/artifacta-api" && go build -o "$TMP/artifacta-new" ./cmd/artifacta)

start() { # <old|new>
  stop
  env ARTIFACTA_SUB=local:owner ARTIFACTA_EMAIL=owner@example.com ARTIFACTA_TOKEN=t \
    ARTIFACTA_HOME="$TMP/home" ARTIFACTA_DATA_DIR="$TMP/data-$STORE" ARTIFACTA_BLOB=file \
    ARTIFACTA_STORE="$STORE" ARTIFACTA_DATABASE_URL="${ROLLBACK_DATABASE_URL:-}" \
    ARTIFACTA_BASE_URL="$URL" ARTIFACTA_ADDR="127.0.0.1:$PORT" \
    "$TMP/artifacta-$1" serve >"$TMP/$STORE-$1.log" 2>&1 &
  PID=$!
  for _ in $(seq 100); do
    curl -sf "$URL/health" >/dev/null 2>&1 && return
    kill -0 "$PID" 2>/dev/null || break
    sleep 0.1
  done
  echo "✗ $STORE: the $1 binary did not start:" >&2; tail -5 "$TMP/$STORE-$1.log" >&2; exit 1
}
api() { curl -sf -H "Authorization: Bearer t" "$@"; }
json() { python3 -c "import json,sys; d=json.load(sys.stdin); print($1)"; }
expect() { [ "$2" = "$3" ] || { echo "✗ $STORE: $1: got '$2', want '$3'" >&2; exit 1; }; echo "  ✓ $1"; }

for STORE in file ${ROLLBACK_DATABASE_URL:+postgres}; do
  echo "$STORE store"
  mkdir -p "$TMP/data-$STORE" "$TMP/home"
  start new
  SLUG=$(api -X POST -H 'Content-Type: text/html' --data '<h1>v1</h1>' "$URL/artifacts?title=Doc" | json "d['slug']")
  T="$URL/artifacts/$SLUG/threads"
  A=$(api -X POST -d '{"body":"first","anchor":{"quote":"v1"},"via":"claude-code"}' "$T" | json "d['id']")
  B=$(api -X POST -d '{"body":"second"}' "$T" | json "d['id']")
  api -X POST -d '{"body":"a reply","via":"claude-code"}' "$T/$A/comments" >/dev/null
  api -X POST "$T/$B/acknowledge" >/dev/null
  api -X POST "$T/$A/resolve" >/dev/null
  api -X POST "$T/$B/resolve" >/dev/null
  api -X POST "$T/$B/reopen" >/dev/null

  start old
  expect "$OLD_TAG lists every comment" "$(api "$URL/artifacts/$SLUG/comments" | json "sorted(c['body'] for c in d)")" "['a reply', 'first', 'second']"
  expect "$OLD_TAG shows what is resolved" "$(api "$URL/artifacts/$SLUG/comments" | json "[c['body'] for c in d if c['resolved']]")" "['first']"
  expect "$OLD_TAG refuses a conflict-checked publish" "$(curl -s -o /dev/null -w '%{http_code}' -H 'Authorization: Bearer t' -X POST --data x "$URL/artifacts/$SLUG/versions/from/1")" "404"
  expect "$OLD_TAG published nothing" "$(api "$URL/artifacts/$SLUG" | json "d['latest_version']")" "1"
  api -X POST "$URL/artifacts/$SLUG/comments/$B/resolve" >/dev/null
  api -X POST -d '{"body":"written by the old version"}' "$URL/artifacts/$SLUG/comments" >/dev/null

  start new
  expect "back on this version: the old version's resolve counts" "$(api "$T" | json "sorted(t['comments'][0]['body'] for t in d['threads'] if t['resolved'])")" "['first', 'second']"
  expect "back on this version: its comment is a thread" "$(api "$T" | json "len(d['threads'])")" "3"
  expect "back on this version: extra facts survived" "$(api "$T" | json "[c['via'] for t in d['threads'] for c in t['comments'] if c['body']=='a reply']")" "['claude-code']"
  stop
done
echo "✓ $OLD_TAG runs on this version's data"
