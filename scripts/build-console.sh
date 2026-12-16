#!/usr/bin/env bash
# build-console.sh — build the React console and stage it for go:embed.
#
# apps/artifacta-console → dist/ → services/artifacta-api/internal/web/console/dist/
# (gitignored). Go embeds that directory with `//go:embed all:console`; without
# it the binary serves a placeholder, which release builds refuse (spec 46 R5).
#
# Usage: scripts/build-console.sh [--check]
#   --check  only verify a real build is staged (used by release jobs)
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DEST="$ROOT/services/artifacta-api/internal/web/console/dist"

check() {
  if [ ! -f "$DEST/index.html" ] || grep -q "artifacta-console-placeholder" "$DEST/index.html"; then
    echo "✗ console build missing at $DEST (run scripts/build-console.sh)" >&2
    exit 1
  fi
  if ! ls "$DEST"/*.js >/dev/null 2>&1; then
    echo "✗ console build at $DEST has no JavaScript assets" >&2
    exit 1
  fi
  echo "✓ console build staged at $DEST"
}

if [ "${1:-}" = "--check" ]; then
  check
  exit 0
fi

cd "$ROOT"
pnpm install --frozen-lockfile --ignore-scripts
pnpm --filter artifacta-console build
rm -rf "$DEST"
cp -R "$ROOT/apps/artifacta-console/dist" "$DEST"
check
