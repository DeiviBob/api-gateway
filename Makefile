IMAGE ?= api-gateway
MAX_IMAGE_BYTES := 20000000

.PHONY: test lint integration e2e build rules

test:
	go test -race ./...

lint:
	golangci-lint run ./...

integration:
	go test -race -tags integration ./...

e2e:
	go test -tags e2e ./test/e2e/...

# Builds the image and fails if it weighs 20 MB or more (RNF-05).
build:
	docker build -t $(IMAGE) .
	@size=$$(docker image inspect -f '{{.Size}}' $(IMAGE)); \
	echo "image $(IMAGE): $$size bytes (limit $(MAX_IMAGE_BYTES))"; \
	test $$size -lt $(MAX_IMAGE_BYTES) || { echo "image too large"; exit 1; }

rules:
	@echo "rules: added in T-48" && exit 1
