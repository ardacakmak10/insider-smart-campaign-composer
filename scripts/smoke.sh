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
# Mock LLM zorunlu: anahtar tanimli olsa da smoke gercek API'ye gitmez (D80).
compose() { docker compose -p "$PROJECT" -f compose.yaml -f compose.mock.yaml "$@"; }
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
wait_healthy worker || fail "worker healthy olmadi"

# --- temel akis ---
body=$(curl -s "$BASE/api/config")
case "$body" in *'"llm_mode":"mock"'*) pass "/api/config mock modu" ;; *) fail "/api/config: $body" ;; esac
case "$body" in *demo1234*) fail "/api/config demo sifresini iceriyor" ;; *) pass "/api/config sifre icermez" ;; esac

# --- seed ---
users() { compose exec -T db psql -U scc -d scc -tAc 'SELECT count(*) FROM users' 2>/dev/null | tr -d '[:space:]'; }
seed_exit=$(docker inspect -f '{{.State.ExitCode}}' "$(compose ps -aq seed)" 2>/dev/null)
[ "$seed_exit" = 0 ] && [ "$(users)" = 1 ] && pass "seed 0 ile cikti, 1 demo kullanici" || fail "seed: exit=$seed_exit users=$(users)"
compose run --rm seed >/dev/null 2>&1 && [ "$(users)" = 1 ] \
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

# --- kampanya akisi (plan 05) ---
sql() { compose exec -T db psql -U scc -d scc -tAc "$1" 2>/dev/null | tr -d '\r'; }
field() { printf '%s' "$1" | grep -o "\"$2\":[0-9]*" | head -n 1 | cut -d: -f2; }
login_as() {
  curl -s -o /dev/null -w '%{http_code}' -c "$2" -H 'Content-Type: application/json' \
    --data "$(login_body "$1" demo1234)" "$BASE/api/auth/login"
}
api() { curl -s -b "$1" -H 'Content-Type: application/json' -w '\n%{http_code}' -X "$2" "$BASE/api$3" ${4:+--data "$4"}; }
status_of() { printf '%s' "$1" | tail -n 1; }

pending=$(sql "SELECT count(*) FROM campaigns WHERE status = 'pending_approval'")
[ "$pending" = 2 ] && pass "seed iki demo kampanyayi onay bekler yazdi" || fail "seed kampanyalari: pending=$pending"

AYSE=$(mktemp)
[ "$(login_as ayse@demo "$AYSE")" = 200 ] && pass "ayse giris yapti" || fail "kampanya akisi icin giris"

list=$(api "$AYSE" GET /campaigns)
n=$(printf '%s' "$list" | grep -o '"status":"pending_approval"' | wc -l | tr -d ' ')
[ "$(status_of "$list")" = 200 ] && [ "$n" -ge 2 ] && pass "liste demo kampanyalari pending_approval gosterir" \
  || fail "liste: $(status_of "$list") pending=$n"

# Ornek brief Turkce metindir; kod dosyasina yazilmaz, seed kampanyasindan JSON olarak alinir.
body=$(sql "SELECT json_build_object('channels', json_build_array('sms','email'), 'brief', c.brief)
            FROM campaigns c JOIN users u ON u.id = c.created_by WHERE u.email = 'ayse@demo' LIMIT 1")
r=$(api "$AYSE" POST /campaigns "$body")
CID=$(field "$r" id); V=$(field "$r" version)
[ "$(status_of "$r")" = 201 ] && [ -n "$CID" ] && pass "kampanya olusturuldu (201)" || fail "olusturma: $(status_of "$r")"

r=$(api "$AYSE" POST "/campaigns/$CID/segment" "{\"version\":$V}")
V=$(field "$r" version)
[ "$(status_of "$r")" = 200 ] && pass "segment uretildi" || fail "segment: $(printf '%s' "$r" | head -c 200)"

SSE=$(mktemp)
ctype=$(curl -s -N -b "$AYSE" -H 'Content-Type: application/json' -X POST --data "{\"version\":$V}" \
  -o "$SSE" -w '%{content_type}' -m 60 "$BASE/api/campaigns/$CID/content")
[ "$ctype" = "text/event-stream" ] && pass "icerik akisi text/event-stream" || fail "icerik akisi content-type: $ctype"
grep -q '^event: field' "$SSE" && grep -q '^event: done' "$SSE" \
  && pass "nginx uzerinden field ve done olaylari geldi" || fail "sse olaylari: $(head -c 200 "$SSE")"
V=$(grep -A1 '^event: done' "$SSE" | grep -o '"version":[0-9]*' | cut -d: -f2)
rm -f "$SSE"

r=$(api "$AYSE" POST "/campaigns/$CID/submit" "{\"version\":$V}")
V=$(field "$r" version)
[ "$(status_of "$r")" = 200 ] && pass "onaya gonderildi" || fail "submit: $(printf '%s' "$r" | head -c 200)"
# Tek hesap: yazan kisi kendi kampanyasini onaylar (D64).
r=$(api "$AYSE" POST "/campaigns/$CID/approve" "{\"version\":$V}")
case "$r" in *'"status":"approved"'*200) pass "ayse kendi kampanyasini onayladi (200)" ;; *) fail "onay: $(printf '%s' "$r" | tail -c 200)" ;; esac
# Dile gore icerik (D66): en dilli alicinin SMS'i en satirinin metniyle yazilir. Metin
# placeholder'la basladigi icin ilk placeholder'a kadarki kisim karsilastirilir.
set -- $(sql "SELECT count(*), count(*) FILTER (WHERE left(d.rendered_body, length(split_part(en.sms_body, '{{', 1))) = split_part(en.sms_body, '{{', 1)),
                     bool_and(split_part(en.sms_body, '{{', 1) <> split_part(trc.sms_body, '{{', 1))
              FROM deliveries d JOIN customers cu ON cu.id = d.customer_id
              JOIN campaign_contents en ON en.campaign_id = d.campaign_id AND en.language = 'en' AND en.variant = 'A'
              JOIN campaign_contents trc ON trc.campaign_id = d.campaign_id AND trc.language = 'tr' AND trc.variant = 'A'
              WHERE d.campaign_id = $CID AND d.channel = 'sms' AND cu.language = 'en'" | tr '|' ' ')
[ "${1:-0}" -gt 0 ] && [ "$1" = "${2:-}" ] && [ "${3:-}" = t ] \
  && pass "en dilli $1 alici SMS'i ingilizce metinle aldi" || fail "dile gore icerik: en=${1:-0} eslesen=${2:-} farkli=${3:-}"
# A/B (D67): ayni brief'le ikinci kampanya, A/B acik. Iki varyant da satirlara dusmeli ve
# B satirinin SMS'i B metniyle (ilk placeholder'a kadar) baslamali.
r=$(api "$AYSE" POST /campaigns "$body")
AB=$(field "$r" id); V=$(field "$r" version)
r=$(api "$AYSE" POST "/campaigns/$AB/segment" "{\"version\":$V}")
V=$(field "$r" version)
r=$(api "$AYSE" PATCH "/campaigns/$AB" "{\"version\":$V,\"ab_test\":true}")
V=$(field "$r" version)
case "$r" in *'"ab_test":true'*200) pass "A/B testi acildi (PATCH)" ;; *) fail "A/B ac: $(printf '%s' "$r" | tail -c 200)" ;; esac
SSE=$(mktemp)
curl -s -N -b "$AYSE" -H 'Content-Type: application/json' -X POST --data "{\"version\":$V}" \
  -o "$SSE" -m 60 "$BASE/api/campaigns/$AB/content"
V=$(grep -A1 '^event: done' "$SSE" | grep -o '"version":[0-9]*' | cut -d: -f2)
rm -f "$SSE"
r=$(api "$AYSE" POST "/campaigns/$AB/submit" "{\"version\":$V}")
V=$(field "$r" version)
r=$(api "$AYSE" POST "/campaigns/$AB/approve" "{\"version\":$V}")
case "$r" in *'"status":"approved"'*200) pass "A/B kampanyasi onaylandi" ;; *) fail "A/B onay: $(printf '%s' "$r" | tail -c 200)" ;; esac
set -- $(sql "SELECT count(DISTINCT d.variant),
                     count(*) FILTER (WHERE d.variant = 'B' AND cu.language = 'tr'),
                     count(*) FILTER (WHERE d.variant = 'B' AND cu.language = 'tr'
                       AND left(d.rendered_body, length(split_part(b.sms_body, '{{', 1))) = split_part(b.sms_body, '{{', 1)),
                     bool_and(split_part(b.sms_body, '{{', 1) <> split_part(a.sms_body, '{{', 1))
              FROM deliveries d JOIN customers cu ON cu.id = d.customer_id
              JOIN campaign_contents a ON a.campaign_id = d.campaign_id AND a.language = 'tr' AND a.variant = 'A'
              JOIN campaign_contents b ON b.campaign_id = d.campaign_id AND b.language = 'tr' AND b.variant = 'B'
              WHERE d.campaign_id = $AB AND d.channel = 'sms'" | tr '|' ' ')
[ "${1:-0}" = 2 ] && [ "${2:-0}" -gt 0 ] && [ "$2" = "${3:-}" ] && [ "${4:-}" = t ] \
  && pass "iki varyant da gitti; $2 B alicisi B metnini aldi" || fail "A/B: varyant=${1:-0} B=${2:-0} eslesen=${3:-} farkli=${4:-}"

# --- gonderim (plan 06) ---
# Seed'in onay bekleyen iki kampanyasi da ayse'nin: ilki gonderilip biter,
# ikincisi zamanlanip hemen durdurulur.
seeded() {
  sql "SELECT c.id || ' ' || c.version FROM campaigns c JOIN users u ON u.id = c.created_by
       WHERE u.email = '$1' AND c.status = 'pending_approval' ORDER BY c.id LIMIT 1"
}
campaign_status() { sql "SELECT status FROM campaigns WHERE id = $1"; }

set -- $(seeded ayse@demo)
SA=${1:-0}; SAV=${2:-0}
r=$(api "$AYSE" POST "/campaigns/$SA/approve" "{\"version\":$SAV}")
[ "$(status_of "$r")" = 200 ] && pass "ayse seed kampanyasini onayladi" || fail "seed onay: $(printf '%s' "$r" | tail -c 200)"
r=$(api "$AYSE" POST "/campaigns/$SA/start")
case "$r" in *'"status":"sending"'*200) pass "ayse gonderimi baslatti (200)" ;; *) fail "baslat: $(printf '%s' "$r" | tail -c 200)" ;; esac
i=0; st=""
while [ $i -lt 60 ]; do
  st=$(campaign_status "$SA")
  [ "$st" = completed ] && break
  i=$((i + 1)); sleep 2
done
sent=$(sql "SELECT count(*) FROM deliveries WHERE campaign_id = $SA AND status = 'sent'")
[ "$st" = completed ] && [ "${sent:-0}" -gt 0 ] && pass "gonderim 120 sn icinde completed ($sent mesaj gitti)" \
  || fail "gonderim bitmedi: status=$st sent=$sent"
left=$(sql "SELECT count(*) FROM deliveries WHERE campaign_id = $SA AND status IN ('pending', 'in_flight')")
[ "$left" = 0 ] && pass "bitince bekleyen ya da ucusta satir kalmadi" || fail "bitince kalan satir: $left"

r=$(api "$AYSE" GET "/campaigns/$SA/stats")
case "$r" in *'"status":"completed"'*200) pass "dashboard ozeti 200 ve completed" ;; *) fail "stats: $(printf '%s' "$r" | tail -c 200)" ;; esac
case "$r" in *'+90'[0-9]*) fail "dashboard ozetinde maskesiz telefon var" ;; *) pass "dashboard ozetinde ham telefon yok" ;; esac
SSE=$(mktemp)
# Akis acik kalir; -m 3 ile kesilir (curl 28 doner).
curl -s -N -b "$AYSE" -m 3 -o "$SSE" "$BASE/api/campaigns/$SA/stats/stream" || true
grep -q '^event: stats' "$SSE" && pass "nginx uzerinden canli ozetin ilk olayi geldi" || fail "canli ozet: $(head -c 200 "$SSE")"
rm -f "$SSE"

set -- $(seeded ayse@demo)
SZ=${1:-0}; SZV=${2:-0}
r=$(api "$AYSE" POST "/campaigns/$SZ/approve" "{\"version\":$SZV}")
[ "$(status_of "$r")" = 200 ] || fail "ikinci seed kampanyasi onay: $(status_of "$r")"
# Saatin gelip worker'in baslatmasini smoke beklemez; o gecis Go testindedir (D60).
r=$(api "$AYSE" POST "/campaigns/$SZ/start" '{"scheduled_at":"2020-01-01T00:00:00Z"}')
[ "$(status_of "$r")" = 422 ] && pass "gecmis saate zamanlama reddedildi (422)" || fail "gecmis zamanlama: $(status_of "$r")"
at=$(date -u -v+1H +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d '+1 hour' +%Y-%m-%dT%H:%M:%SZ)
r=$(api "$AYSE" POST "/campaigns/$SZ/start" "{\"scheduled_at\":\"$at\"}")
case "$r" in *'"status":"scheduled"'*200) pass "kampanya 1 saat sonraya zamanlandi (200)" ;; *) fail "zamanla: $(printf '%s' "$r" | tail -c 200)" ;; esac
r=$(api "$AYSE" POST "/campaigns/$SZ/stop")
case "$r" in *'"status":"stopped"'*200) pass "zamanlanmis kampanya durduruldu (200)" ;; *) fail "durdur: $(printf '%s' "$r" | tail -c 200)" ;; esac
pend=$(sql "SELECT count(*) FROM deliveries WHERE campaign_id = $SZ AND status = 'pending'")
[ "$pend" = 0 ] && pass "durdurulunca bekleyen satir kalmadi (cancelled)" || fail "durdurulunca pending: $pend"

# Gonderimi suren kampanya duraklatilir, devam ettirilir, yine duraklatilip iptal
# edilir (D65): API'den olusturulan onayli kampanya.
r=$(api "$AYSE" POST "/campaigns/$CID/start")
case "$r" in *'"status":"sending"'*200) ;; *) fail "kampanya baslat: $(printf '%s' "$r" | tail -c 200)" ;; esac
r=$(api "$AYSE" POST "/campaigns/$CID/pause")
case "$r" in *'"status":"paused"'*200) pass "gonderim duraklatildi (200)" ;; *) fail "duraklat: $(printf '%s' "$r" | tail -c 200)" ;; esac
r=$(api "$AYSE" POST "/campaigns/$CID/resume")
case "$r" in *'"status":"sending"'*200|*'"status":"completed"'*200) pass "gonderime devam edildi (200)" ;; *) fail "devam: $(printf '%s' "$r" | tail -c 200)" ;; esac
r=$(api "$AYSE" POST "/campaigns/$CID/pause")
case "$r" in *'"status":"paused"'*200) ;; *) fail "ikinci duraklat: $(printf '%s' "$r" | tail -c 200)" ;; esac
r=$(api "$AYSE" POST "/campaigns/$CID/stop")
case "$r" in *'"status":"stopped"'*200) pass "duraklatilan gonderim iptal edildi (200)" ;; *) fail "iptal: $(printf '%s' "$r" | tail -c 200)" ;; esac
sleep 5
[ "$(campaign_status "$CID")" = stopped ] && pass "durdurulan kampanya 5 sn sonra hala stopped" \
  || fail "durdurulan kampanya: $(campaign_status "$CID")"
pend=$(sql "SELECT count(*) FROM deliveries WHERE campaign_id = $CID AND status = 'pending'")
[ "$pend" = 0 ] && pass "durdurulan gonderimde bekleyen satir kalmadi" || fail "durdurulunca kalan: $pend"

for svc in worker mock-provider; do
  id=$(compose ps -q "$svc")
  [ -n "$id" ] && [ "$(docker inspect -f '{{.State.Health.Status}}' "$id" 2>/dev/null)" = healthy ] \
    && pass "$svc healthy" || fail "$svc healthy degil"
done

CAMPAIGN_COOKIES="$(awk '$6 == "scc_session" { print $7 }' "$AYSE")"
rm -f "$AYSE"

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
for c in ${CAMPAIGN_COOKIES:-}; do
  printf '%s' "$logs" | grep -qF "$c" && fail "kampanya akisindaki oturum token'i loglara dustu"
done
# Seed musterilerinin e-posta ve telefonlari (musteriNNNNN@, +90...) hicbir loga
# dusmemeli: api, worker ve mock-provider dahil (compose logs hepsini kapsar).
if printf '%s' "$logs" | grep -qE 'musteri[0-9]{5}@|\+90[0-9]{10}'; then
  fail "musteri e-postasi ya da telefonu loglara dustu"
else
  pass "musteri e-postasi ve telefonu hicbir loga dusmedi"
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
