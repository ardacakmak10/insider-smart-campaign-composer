TEST_COMPOSE := docker compose -f compose.test.yaml

.PHONY: up down reseed demo-withdraw-consent test test-backend test-frontend smoke

# Iki hedef ayni compose projesini (scc-test) kullanir ve sonunda kapatir;
# make -j ile paralel calisirlarsa birbirinin container'ini kapatabilirler.
.NOTPARALLEL:

# Uygulamayi derleyip arka planda baslatir: http://localhost:8000
up:
	docker compose up -d --build

# Uygulamayi durdurur. Veritabani (pgdata volume'u) korunur.
down:
	docker compose down

# Demo verisini siler ve yeniden yazar (kullanicilar, oturumlar). Stack acik olmali.
reseed:
	docker compose run --rm seed seed --reset

# Demo: gonderim surerken kampanyanin COUNT alicisinin iznini kaldirir; worker o
# satirlari skipped_no_consent yapar. Ornek: make demo-withdraw-consent CAMPAIGN=7 COUNT=6
COUNT ?= 6
demo-withdraw-consent:
	@test -n "$(CAMPAIGN)" || { echo "CAMPAIGN=<kampanya-id> gerekli"; exit 2; }
	docker compose run --rm seed demo withdraw-consent $(CAMPAIGN) $(COUNT)

test: test-backend test-frontend

# Go testleri (birim + gercek Postgres'e karsi entegrasyon). Cikista test DB'si silinir.
test-backend:
	@$(TEST_COMPOSE) run --rm go-test; status=$$?; $(TEST_COMPOSE) down --remove-orphans >/dev/null 2>&1; exit $$status

# Frontend: tip kontrolu (vue-tsc) ve vitest testleri.
test-frontend:
	@$(TEST_COMPOSE) run --rm web-test; status=$$?; $(TEST_COMPOSE) down --remove-orphans >/dev/null 2>&1; exit $$status

# Uctan uca duman testi: stack'i ayri bir projede (scc-smoke, port 18000) kurar,
# kontrolleri yapar ve siler. Calisan `make up` stack'ine dokunmaz.
smoke:
	@sh scripts/smoke.sh
