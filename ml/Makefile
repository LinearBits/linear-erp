UV ?= uv
CORE_CONTEXT ?= ../../linear-bits-oss/ml/packages/core
IMAGE_PREFIX ?= linearml

.PHONY: sync check-locks image labeling-image images

sync:
	$(UV) sync --package linearml-erp --extra all --extra tf

check-locks:
	$(UV) lock --check
	$(UV) lock --project tooling/labeling --check

image:
	docker build --build-context linearml-core=$(CORE_CONTEXT) -f services/erp/Dockerfile -t $(IMAGE_PREFIX)-erp:local .

labeling-image:
	docker build --build-context linearml-core=$(CORE_CONTEXT) -f docker/labeling.Dockerfile -t $(IMAGE_PREFIX)-labeling:local .

images: image labeling-image
