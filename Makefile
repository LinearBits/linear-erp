.DEFAULT_GOAL := help
.PHONY: help backend-native backend-test backend-vet backend-arch web-arch ml-arch generated arch check

help:
	@echo "make backend-native | backend-vet | backend-test | backend-arch | web-arch | ml-arch | generated | arch | check"

backend-native:
	python3 ../linear-bits/backend/scripts/prepare-zen-native.py backend

backend-test: backend-native
	GOWORK=off go -C backend test -short ./erp/...

backend-vet: backend-native
	GOWORK=off go -C backend vet ./...

backend-arch: backend-native
	GOWORK=off go -C backend test -v ./internal/quality -run "TestArchitecture_|TestHygiene|TestSuiteBoundaries|TestRuntimeHygiene"

web-arch:
	node scripts/check-arch.mjs

ml-arch:
	python3 ml/services/erp/tests/test_architecture.py

# Generated ERP artifacts; both read toolchain files from ../linear-bits.
generated:
	node scripts/generators/build-erp-packs.mjs --check
	node scripts/generators/build-erp-fields.mjs --check

arch: backend-arch web-arch ml-arch

check: backend-vet arch backend-test generated
