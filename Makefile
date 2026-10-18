# Flags go in SHELL, not .SHELLFLAGS: macOS ships GNU make 3.81, which ignores it.
SHELL := /bin/bash -eo pipefail

IMAGE ?= api-gateway
MAX_IMAGE_BYTES := 20000000
# Same tag as compose.yaml.
PROMETHEUS_IMAGE := prom/prometheus:v3.15.0

.PHONY: test lint integration e2e build rules

test:
	go test -race ./...

lint:
	golangci-lint run ./...

integration:
	go test -race -tags integration ./...

e2e:
	go test -tags e2e ./test/e2e/...

# Builds the image and fails if it weighs 20 MB or more (RNF-05), lacks the
# CA certificates, runs as root or ships a binary that cannot start (CA-33.1).
# Size is the uncompressed file system (`docker export` of a container), so it does
# not depend on the daemon's image store: under containerd `docker save` exports
# compressed layers. pipefail makes a failing export fail the build.
build:
	docker build -t $(IMAGE) .
	@cid=$$(docker create $(IMAGE)); \
	size=$$(docker export $$cid | wc -c | tr -d ' '); \
	docker rm $$cid > /dev/null; \
	echo "image $(IMAGE): $$size bytes (limit $(MAX_IMAGE_BYTES))"; \
	test $$size -lt $(MAX_IMAGE_BYTES) || { echo "image too large"; exit 1; }
	@user=$$(docker image inspect -f '{{.Config.User}}' $(IMAGE)); \
	test "$$user" = "65532:65532" || { echo "image user is '$$user', want 65532:65532"; exit 1; }
	@cid=$$(docker create $(IMAGE)); \
	certs=$$(docker cp $$cid:/etc/ssl/certs/ca-certificates.crt - | grep -a -c 'BEGIN CERTIFICATE'); \
	docker rm $$cid > /dev/null; \
	test "$$certs" -gt 100 || { echo "image has $$certs CA certificates, want > 100"; exit 1; }
	@# Nothing listens, so the check must fail with its own error, not exec's.
	@out=$$(docker run --rm $(IMAGE) -healthcheck 2>&1) && { echo "-healthcheck exited 0 without a server"; exit 1; }; \
	echo "$$out" | grep -q '^healthcheck:' || { echo "-healthcheck did not run: $$out"; exit 1; }

# Checks the scrape config and checks and tests the alert rules with the promtool of the
# compose's Prometheus (CA-30.2, CA-30.3). /dev/null stands in for the token secret.
rules:
	docker run --rm -v "$(CURDIR)/deploy/prometheus:/etc/prometheus:ro" -v /dev/null:/run/secrets/prometheus_token:ro \
		-w /etc/prometheus --entrypoint promtool $(PROMETHEUS_IMAGE) check config prometheus.yml
	docker run --rm -v "$(CURDIR)/deploy/prometheus:/etc/prometheus:ro" \
		-w /etc/prometheus --entrypoint promtool $(PROMETHEUS_IMAGE) test rules alerts_test.yml
