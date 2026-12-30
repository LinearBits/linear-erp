UV ?= uv
CORE_CONTEXT ?= ../../linear-bits/ml/packages/core
IMAGE_PREFIX ?= linearml

.PHONY: sync check-locks lint typecheck test arch check image labeling-image images

sync:
	$(UV) sync --package linearml-erp --extra all --extra tf

check-locks:
	$(UV) lock --check
	$(UV) lock --project tooling/labeling --check

lint:
	$(UV) run --no-sync ruff check --config services/erp/pyproject.toml services/erp
	$(UV) run --no-sync ruff format --check --config services/erp/pyproject.toml services/erp

typecheck:
	$(UV) run --no-sync mypy --config-file services/erp/pyproject.toml services/erp/src

test:
	$(UV) run --no-sync pytest services/erp/tests

arch:
	python3 services/erp/tests/test_architecture.py

check: lint arch typecheck test

image:
	docker build --build-context linearml-core=$(CORE_CONTEXT) -f services/erp/Dockerfile -t $(IMAGE_PREFIX)-erp:local .

labeling-image:
	docker build --build-context linearml-core=$(CORE_CONTEXT) -f docker/labeling.Dockerfile -t $(IMAGE_PREFIX)-labeling:local .

images: image labeling-image
