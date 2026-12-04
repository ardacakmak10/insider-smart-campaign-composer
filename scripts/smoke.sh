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
case "$body" in *'"llm_mode":"mock"'*) pass "/api/config mock modu" ;; *) fail "/api/config: $body" ;; esac
case "$body" in *demo1234*) fail "/api/config demo sifresini iceriyor" ;; *) pass "/api/config sifre icermez" ;; esac

# --- seed ---
users() { compose exec -T db psql -U scc -d scc -tAc 'SELECT count(*) FROM users' 2>/dev/null | tr -d '[:space:]'; }
seed_exit=$(docker inspect -f '{{.State.ExitCode}}' "$(compose ps -aq seed)" 2>/dev/null)
[ "$seed_exit" = 0 ] && [ "$(users)" = 4 ] && pass "seed 0 ile cikti, 4 demo kullanici" || fail "seed: exit=$seed_exit users=$(users)"
compose run --rm seed >/dev/null 2>&1 && [ "$(users)" = 4 ] \
  && pass "seed tekrar calisinca veri degismez" || fail "seed tekrar: users=$(users)"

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

loc=$(curl -s -D - -o /dev/null "$BASE/api" | tr -d '\r' | grep -i '^location:' | cut -d' ' -f2)
[ "$loc" = "/api/" ] && pass "yonlendirme portu korur (Location: /api/)" || fail "yonlendirme: Location=$loc"

big=$(head -c 2000000 /dev/zero | tr '\0' 'a' | curl -s -X POST -H 'Content-Type: application/json' \
  --data-binary @- -w '\n%{http_code}' "$BASE/api/anything")
case "$big" in
  *'"code":"payload_too_large"'*413) pass "buyuk govde 413 ve tek hata formatinda" ;;
  *) fail "buyuk govde: $(printf '%s' "$big" | tail -n 1) $(printf '%s' "$big" | head -c 80)" ;;
esac

# --- guvenlik basliklari ---
CSP="default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; font-src 'self'; object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"
for p in / /campaigns/5 /api/config; do
  got=$(curl -s -D - -o /dev/null "$BASE$p" | tr -d '\r' | grep -i '^content-security-policy:' | cut -d' ' -f2-)
  [ "$got" = "$CSP" ] && pass "CSP basligi birebir ($p)" || fail "CSP ($p): $got"
done

# --- giris akisi ---
JAR=$(mktemp)
login_body() { printf '{"email":"%s","password":"%s"}' "$1" "$2"; }
code=$(curl -s -o /dev/null -w '%{http_code}' -c "$JAR" -H 'Content-Type: application/json' \
  --data "$(login_body ayse@demo demo1234)" "$BASE/api/auth/login")
SESSION=$(awk '$6 == "scc_session" { print $7 }' "$JAR")
[ "$code" = 200 ] && [ -n "$SESSION" ] && pass "ayse@demo ile giris 200 ve cookie" || fail "giris: $code cookie=${SESSION:-yok}"
# curl'un cookie dosyasi HttpOnly cookie'yi "#HttpOnly_" onekiyle yazar.
grep -q '^#HttpOnly_.*scc_session' "$JAR" \
  && pass "oturum cookie'si HttpOnly" || fail "oturum cookie'si HttpOnly degil"
me=$(curl -s -b "$JAR" -w '\n%{http_code}' "$BASE/api/me")
case "$me" in *'"email":"ayse@demo"'*200) pass "cookie ile /api/me 200" ;; *) fail "/api/me: $me" ;; esac
code=$(curl -s -o /dev/null -w '%{http_code}' -b "$JAR" -X POST "$BASE/api/auth/logout")
[ "$code" = 204 ] && pass "cikis 204" || fail "cikis: $code"
code=$(curl -s -o /dev/null -w '%{http_code}' -b "scc_session=$SESSION" "$BASE/api/me")
[ "$code" = 401 ] && pass "cikistan sonra ayni cookie ile /api/me 401" || fail "cikis sonrasi /api/me: $code"
rm -f "$JAR"

# Istemcinin gonderdigi X-Forwarded-For sinirlamayi asmaya yaramamali: nginx
# basligi ezer, tum denemeler ayni IP'den sayilir (varsayilan 10/dk). Sinir
# sabit 1 dakikalik penceredir; pencere dongunun ortasinda dolabilir, bu yuzden
# "son cevap" degil "en az bir 429" aranir.
codes=""
for i in 1 2 3 4 5 6 7 8 9 10 11; do
  codes="$codes $(curl -s -o /dev/null -w '%{http_code}' -H "X-Forwarded-For: 198.51.100.$i" \
    -H 'Content-Type: application/json' --data "$(login_body ayse@demo yanlis)" "$BASE/api/auth/login")"
done
case "$codes" in
  *429*) pass "sahte X-Forwarded-For ile sinirlama asilamaz (429)" ;;
  *) fail "sahte XFF ile hic 429 gelmedi:$codes" ;;
esac

# --- log gizliligi (D23, D47) ---
# Hassas degeri sorgu dizesine koyup hem basarili hem hatali yollari dener:
# api ayakta, olmayan statik dosya (nginx 404) ve api kapaliyken (nginx 5xx).
curl -s -o /dev/null "$BASE/api/config?email=$SECRET_EMAIL"
curl -s -o /dev/null "$BASE/campaigns/5?email=$SECRET_EMAIL"
curl -s -o /dev/null "$BASE/assets/yok.js?email=$SECRET_EMAIL"
compose stop api >/dev/null 2>&1
down=$(curl -s -m 30 -w '\n%{http_code} %{time_total}' "$BASE/api/config?email=$SECRET_EMAIL")
compose start api >/dev/null 2>&1

# --- api kapaliyken cevap (bu blok yukaridaki istegin sonucunu kontrol eder) ---
down_body=$(printf '%s' "$down" | sed '$d')
down_status=$(printf '%s' "$down" | tail -n 1 | cut -d' ' -f1)
down_time=$(printf '%s' "$down" | tail -n 1 | cut -d' ' -f2 | cut -d. -f1)
case "$down_body" in
  *'"code":"upstream_unavailable"'*) pass "api kapaliyken /api tek hata formatinda ($down_status)" ;;
  *) fail "api kapaliyken /api cevabi JSON degil: $down_status $(printf '%s' "$down_body" | head -c 80)" ;;
esac
[ "${down_time:-99}" -lt 10 ] && pass "api kapaliyken cevap ${down_time}s icinde" || fail "api kapaliyken cevap ${down_time}s surdu"

wait_healthy api || fail "api yeniden baslamadi"
body=$(curl -s "$BASE/api/config")
case "$body" in *'"llm_mode":"mock"'*) pass "api yeniden baslayinca nginx tekrar ulasir" ;; *) fail "api yeniden basladiktan sonra: $body" ;; esac

logs=$(compose logs --no-color 2>&1)
if [ -n "${SESSION:-}" ] && printf '%s' "$logs" | grep -qF "$SESSION"; then
  fail "oturum token'i loglara dustu"
else
  pass "oturum token'i hicbir loga dusmedi"
fi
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
