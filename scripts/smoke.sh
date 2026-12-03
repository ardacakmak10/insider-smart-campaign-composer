#!/bin/sh
# Uctan uca duman testi. Stack'i ayri bir compose projesinde kurar, HTTP
# uzerinden kontrol eder ve sonunda siler. Gerekenler: Docker ve curl.
# Herhangi bir kontrol basarisizsa 1 ile cikar.

set -u
PATH="$PATH:$HOME/.docker/bin"
PROJECT=scc-smoke
export WEB_PORT="${SMOKE_PORT:-18000}"
BASE="http://127.0.0.1:$WEB_PORT"
# Loglarda aranacak, baska hicbir yerde gecmeyen hassas bir deger.
TOKEN="smokepii$(date +%s)$$"
SECRET_EMAIL="$TOKEN@example.com"

failed=0
compose() { docker compose -p "$PROJECT" "$@"; }
pass() { echo "ok    $1"; }
fail() { echo "FAIL  $1"; failed=1; }
cleanup() { compose down -v --remove-orphans >/dev/null 2>&1; }
trap cleanup EXIT INT TERM

wait_healthy() {
  i=0
  while [ $i -lt 60 ]; do
    id=$(compose ps -q "$1")
    if [ -n "$id" ] && [ "$(docker inspect -f '{{.State.Health.Status}}' "$id" 2>/dev/null)" = healthy ]; then
      return 0
    fi
    i=$((i + 1))
    sleep 2
  done
  return 1
}

echo "stack kuruluyor ($PROJECT, $BASE)..."
compose up -d --build >/dev/null 2>&1 || { echo "FAIL  docker compose up"; exit 1; }
wait_healthy web || { fail "web healthy olmadi"; compose ps -a; exit 1; }
pass "db -> migrate -> api -> web ayakta"

# --- temel akis ---
body=$(curl -s "$BASE/api/config")
[ "$body" = '{"llm_mode":"mock"}' ] && pass "/api/config mock modu" || fail "/api/config: $body"

got=$(curl -s -o /dev/null -w '%{http_code} %{content_type}' "$BASE/campaigns/5")
[ "$got" = "200 text/html" ] && pass "derin link index.html doner" || fail "derin link: $got"

for p in metrics readyz healthz; do
  b=$(curl -s "$BASE/$p")
  case "$b" in
    *'<div id="app">'*) pass "/$p disari acik degil (SPA doner)" ;;
    *) fail "/$p api'ye ulasti" ;;
  esac
done

b=$(curl -s "$BASE/api/yok")
case "$b" in *'"code":"not_found"'*) pass "/api 404 tek hata formatinda" ;; *) fail "/api 404: $b" ;; esac

# --- log gizliligi (D23, D47) ---
# Hassas degeri sorgu dizesine koyup hem basarili hem hatali yollari dener:
# api ayakta, olmayan statik dosya (nginx 404) ve api kapaliyken (nginx 5xx).
curl -s -o /dev/null "$BASE/api/config?email=$SECRET_EMAIL"
curl -s -o /dev/null "$BASE/campaigns/5?email=$SECRET_EMAIL"
curl -s -o /dev/null "$BASE/assets/yok.js?email=$SECRET_EMAIL"
compose stop api >/dev/null 2>&1
curl -s -o /dev/null "$BASE/api/config?email=$SECRET_EMAIL"
compose start api >/dev/null 2>&1

logs=$(compose logs --no-color 2>&1)
if printf '%s' "$logs" | grep -q "$TOKEN"; then
  fail "hassas deger loglara dustu:"
  printf '%s\n' "$logs" | grep "$TOKEN" | sed 's/^/        /'
else
  pass "sorgu dizesindeki hassas deger hicbir loga dusmedi"
fi

weblogs=$(compose logs --no-color --no-log-prefix web 2>&1)
printf '%s' "$weblogs" | grep -q '"path":"/campaigns/5"' \
  && pass "access log gercek yolu yazar (/campaigns/5)" \
  || fail "access log /campaigns/5 yolunu yazmadi"
if printf '%s' "$weblogs" | grep -q '"path":"/api/config","status":5[0-9][0-9]'; then
  pass "api kapaliyken istek access log'da 5xx olarak gorunur"
else
  fail "api kapaliyken istek access log'da 5xx olarak gorunmuyor"
  printf '%s\n' "$weblogs" | grep '/api/config' | sed 's/^/        /'
fi
if printf '%s' "$weblogs" | grep -q 'nginx-health\|"path":"/index.html"'; then
  fail "healthcheck istekleri access log'a dusuyor"
else
  pass "healthcheck access log'a dusmuyor"
fi

if [ $failed -ne 0 ]; then
  echo "SMOKE: BASARISIZ"
  exit 1
fi
echo "SMOKE: TAMAM"
