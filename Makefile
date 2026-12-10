TEST_COMPOSE := docker compose -f compose.test.yaml

.PHONY: up down reseed demo-withdraw-consent eval check lint lint-go lint-web test test-backend test-frontend test-hooks smoke e2e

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

# Is bitti tanimi: lint ve tum testler. Ajan bir isi bitirmeden once bunu calistirir.
check: lint test

# golangci-lint (Go) ve ESLint (Vue/TS), Docker'da (D69).
lint: lint-go lint-web

lint-go:
	@$(TEST_COMPOSE) run --rm go-lint; status=$$?; $(TEST_COMPOSE) down --remove-orphans >/dev/null 2>&1; exit $$status

lint-web:
	@$(TEST_COMPOSE) run --rm web-lint; status=$$?; $(TEST_COMPOSE) down --remove-orphans >/dev/null 2>&1; exit $$status

# Brief -> beklenen kural tablosunu (internal/llm/fake/data/parser_eval.json)
# api imajiyla ve api'nin LLM ayarlariyla kosar (D75). Anahtar yoksa mock'la.
# DIKKAT: ayar dosyasinda ANTHROPIC_API_KEY varsa gercek modele gider ve ucretlidir.
# Imaj (scc:local) migrate servisinden derlenir; veritabani gerekmez.
eval:
	docker compose build migrate >/dev/null && docker compose run --rm --no-deps api eval

test: test-backend test-frontend test-hooks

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

# .claude/hooks guard'larinin tablo testi (jq gerekir).
test-hooks:
	@sh .claude/hooks/guard_test.sh

# Tarayici e2e: stack'i ayri bir projede (scc-e2e, port 18200) kurar, Playwright ile
# giris -> brief -> uretim -> onay -> gonderim akisini arayuzden yurur ve siler.
e2e:
	@sh scripts/e2e.sh
