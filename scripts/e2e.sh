#!/bin/sh
# Tarayici e2e testi (D69). Stack'i ayri bir compose projesinde (scc-e2e) kurar,
# Playwright'i ayni Docker aginda kosar ve sonunda siler. Calisan `make up`
# stack'ine dokunmaz. Gereken yalnizca Docker.

set -u
PATH="$PATH:$HOME/.docker/bin"
PROJECT=scc-e2e
export WEB_PORT="${E2E_PORT:-18200}"
PW_IMAGE="mcr.microsoft.com/playwright:v1.65.0-noble"
ROOT=$(cd "$(dirname "$0")/.." && pwd)

# Mock LLM zorunlu: anahtar tanimli olsa da e2e gercek API'ye gitmez (D80).
compose() { docker compose -p "$PROJECT" -f "$ROOT/compose.yaml" -f "$ROOT/compose.mock.yaml" "$@"; }
cleanup() { compose down -v --remove-orphans >/dev/null 2>&1; }
trap cleanup EXIT INT TERM

echo "stack kuruluyor ($PROJECT)..."
compose up -d --build --wait >/dev/null 2>&1 || { echo "FAIL  docker compose up"; compose ps -a; exit 1; }

# Playwright surumu web/package.json'daki @playwright/test ile ayni olmali.
docker run --rm --network "${PROJECT}_default" \
  -v "$ROOT/web":/app -w /app \
  -v scc-e2e-webmodules:/app/node_modules \
  -e E2E_BASE_URL=http://web \
  "$PW_IMAGE" sh -c 'npm ci --no-fund --no-audit >/dev/null && npx playwright test'
status=$?
[ $status -eq 0 ] || compose logs --tail 50 api worker
exit $status
