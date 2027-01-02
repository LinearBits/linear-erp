.DEFAULT_GOAL := help
.PHONY: help backend-native backend-test backend-database backend-test-database backend-vet backend-lint backend-arch web-arch web-test-chrome ml-arch menu generated arch check

ZEN_SENTINEL := backend/bin/zen-go/.prepared.json

help:
	@echo "make backend-native | backend-vet | backend-lint | backend-test | backend-database | backend-test-database | backend-arch | web-arch | web-test-chrome | ml-arch | menu | generated | arch | check"

$(ZEN_SENTINEL): backend/go.mod ../linear-bits/backend/scripts/prepare-zen-native.py
	python3 ../linear-bits/backend/scripts/prepare-zen-native.py backend

backend-native: $(ZEN_SENTINEL)

BACKEND_TEST_EXCLUDE ?=

backend-test: backend-native
	@set -e; if [ -n '$(value BACKEND_TEST_EXCLUDE)' ]; then \
		all_pkgs=$$(GOWORK=off go -C backend list ./...); \
		pkgs=$$(printf '%s\n' "$$all_pkgs" | grep -vE '$(value BACKEND_TEST_EXCLUDE)'); \
		GOWORK=off go -C backend test -short $$pkgs; \
	else \
		GOWORK=off go -C backend test -short ./...; \
	fi

# Migrates INTEGRATION_DATABASE_URL, which must name an empty, disposable database.
# The embedded workspace tests join ERP members to identity.users.
backend-database: backend-native
	@test -n "$$INTEGRATION_DATABASE_URL" || { echo "Set INTEGRATION_DATABASE_URL to an empty, disposable database." >&2; exit 1; }
	@GOWORK=off DATABASE_URL="$$INTEGRATION_DATABASE_URL" OWNER_DATABASE_URL="$$INTEGRATION_DATABASE_URL" \
		MIGRATIONS_DIR="$${MIGRATIONS_DIR:-$(abspath ../linear-bits/backend/db/migrations)}" \
		MIGRATE_REQUIRE_INTEGRATION_DATABASE=true MIGRATION_MODULES="$${MIGRATION_MODULES:-shop}" \
		PLATFORM_ADMIN_EMAIL="$${PLATFORM_ADMIN_EMAIL:-admin@example.test}" \
		go -C backend run ./cmd/migrate

# The tests behind the integration tag, on the database backend-database migrated.
backend-test-database: backend-native
	node scripts/integration-tests.mjs

backend-vet: backend-native
	GOWORK=off go -C backend vet ./...

backend-lint: backend-native
	cd backend && GOWORK=off golangci-lint run --config .golangci.yml ./...

backend-arch: backend-native
	GOWORK=off go -C backend test ./internal/quality/... -count=1

web-arch:
	node scripts/check-arch.mjs

web-test-chrome:
	cd ../linear-bits/web && npx --no-install vite-node "$(CURDIR)/scripts/check-chrome.mjs" -- $(ERP_CHROME_ROUTES)

ml-arch:
	python3 ml/services/erp/tests/test_architecture.py

# The sidebar and app launcher data, read from every web/modules/*/*/module.ts.
menu:
	cd ../linear-bits/web && npx --no-install vite-node $(CURDIR)/scripts/generators/build-erp-menu.mjs

# Generated ERP artifacts; all read toolchain files from ../linear-bits.
generated:
	node scripts/generators/build-erp-packs.mjs --check
	node scripts/generators/build-erp-fields.mjs --check
	cd ../linear-bits/web && npx --no-install vite-node $(CURDIR)/scripts/generators/build-erp-menu.mjs -- --check

arch: backend-arch web-arch ml-arch

check: backend-native
	@set -e; logdir=$$(mktemp -d); trap 'rm -rf -- "$$logdir"' EXIT; \
	$(MAKE) --no-print-directory backend-vet >"$$logdir/vet.log" 2>&1 & p_vet=$$!; \
	$(MAKE) --no-print-directory arch >"$$logdir/arch.log" 2>&1 & p_arch=$$!; \
	$(MAKE) --no-print-directory backend-test BACKEND_TEST_EXCLUDE='/internal/quality(/|$$)' >"$$logdir/test.log" 2>&1 & p_test=$$!; \
	$(MAKE) --no-print-directory generated >"$$logdir/gen.log" 2>&1 & p_gen=$$!; \
	rc=0; for pair in "vet:$$p_vet" "arch:$$p_arch" "test:$$p_test" "gen:$$p_gen"; do \
		name="$${pair%%:*}"; pid="$${pair#*:}"; \
		if ! wait "$$pid"; then rc=1; echo "--- FAILED: $$name ---" >&2; fi; \
		cat "$$logdir/$$name.log"; \
	done; exit $$rc
