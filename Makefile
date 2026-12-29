.DEFAULT_GOAL := help
.PHONY: help backend-native backend-test backend-database backend-test-database backend-vet backend-lint backend-arch web-arch ml-arch menu generated arch check

help:
	@echo "make backend-native | backend-vet | backend-lint | backend-test | backend-database | backend-test-database | backend-arch | web-arch | ml-arch | menu | generated | arch | check"

backend-native:
	python3 ../linear-bits/backend/scripts/prepare-zen-native.py backend

backend-test: backend-native
	GOWORK=off go -C backend test -short ./...

# Migrates INTEGRATION_DATABASE_URL, which must name an empty, disposable database.
backend-database: backend-native
	@test -n "$$INTEGRATION_DATABASE_URL" || { echo "Set INTEGRATION_DATABASE_URL to an empty, disposable database." >&2; exit 1; }
	@GOWORK=off DATABASE_URL="$$INTEGRATION_DATABASE_URL" OWNER_DATABASE_URL="$$INTEGRATION_DATABASE_URL" \
		MIGRATIONS_DIR="$${MIGRATIONS_DIR:-$(abspath ../linear-bits/backend/db/migrations)}" \
		MIGRATE_REQUIRE_INTEGRATION_DATABASE=true \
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
	GOWORK=off go -C backend test ./internal/quality/...

web-arch:
	node scripts/check-arch.mjs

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

check: backend-vet arch backend-test generated
