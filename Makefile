TEST_COMPOSE := docker compose -f compose.test.yaml

.PHONY: test test-backend test-frontend

test: test-backend test-frontend

# Go testleri (birim + gercek Postgres'e karsi entegrasyon). Cikista test DB'si silinir.
test-backend:
	@$(TEST_COMPOSE) run --rm go-test; status=$$?; $(TEST_COMPOSE) down --remove-orphans >/dev/null 2>&1; exit $$status

# Frontend testleri Task 6'da eklenir.
test-frontend:
	@echo "frontend testleri henuz yok"
