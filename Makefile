GOLANGCI_VERSION := v2.16.0
GOLANGCI := $(CURDIR)/bin/golangci-lint-$(GOLANGCI_VERSION)
SQLC_VERSION := v1.31.1
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
COMPOSE := docker compose -f deploy/compose/docker-compose.yml

.PHONY: dev check lint test web-check build docker sqlc openapi bench

dev:
	@test -f deploy/compose/docker-compose.yml || { echo "dev: compose file arrives with T46"; exit 1; }
	$(COMPOSE) up -d postgres redis ner
	go run ./cmd/weir serve & cd web && pnpm dev

check: lint test web-check

lint: $(GOLANGCI)
	$(GOLANGCI) run ./...

$(GOLANGCI):
	GOTOOLCHAIN=$$(go env GOVERSION) GOBIN=$(CURDIR)/bin go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_VERSION)
	mv $(CURDIR)/bin/golangci-lint $@

test:
	go test ./...

web-check:
	@if [ -f web/package.json ]; then cd web && pnpm install --frozen-lockfile && pnpm lint && pnpm lint:copy && pnpm typecheck && pnpm test; else echo "web: no frontend yet, skipped"; fi

build:
	@if [ -f web/package.json ]; then cd web && pnpm install --frozen-lockfile && pnpm build; fi
	CGO_ENABLED=0 go build -trimpath -ldflags "-X main.version=$(VERSION)" -o bin/weir ./cmd/weir

docker:
	docker build -f deploy/compose/Dockerfile -t weir:$(VERSION) .

sqlc:
	go run github.com/sqlc-dev/sqlc/cmd/sqlc@$(SQLC_VERSION) generate

openapi:
	@test -f api/openapi.yaml || { echo "openapi: spec arrives with T09"; exit 1; }
	cd web && pnpm openapi

bench:
	go test -run '^$$' -bench . -benchmem ./...
