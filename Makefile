VERSION ?= dev
IMAGE ?= vehicledetector:$(VERSION)

.PHONY: build test vet image e2e

# Build and tests run in containers: they need Linux, cgo and the ONNX Runtime library.
build:
	docker build --target build --build-arg VERSION=$(VERSION) .

test:
	docker build --target test --progress=plain .

vet: test

image:
	docker build --target runtime --build-arg VERSION=$(VERSION) -t $(IMAGE) .

e2e: image
	docker compose -f test/integration/compose.yaml up --build --abort-on-container-exit --exit-code-from e2e
