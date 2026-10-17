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

build:
	docker build -t $(IMAGE) .

rules:
	@echo "rules: added in T-48" && exit 1
