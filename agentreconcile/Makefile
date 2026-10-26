# Common developer tasks. Integration targets need AR_TEST_DATABASE_URL pointing
# at a disposable database whose name is agentreconcile_test.
GO ?= go
GO_IMAGE ?= golang:1.27.3-bookworm

.PHONY: help env build test test-integration test-race fault-matrix vet up down demo logs clean

help:
	@grep -E '^[a-z-]+:.*##' $(MAKEFILE_LIST) | sed 's/:.*## /\t/'

env: ## generate .env with random local credentials
	scripts/dev-env.sh

build: ## build bin/agentreconcile
	CGO_ENABLED=0 $(GO) build -trimpath -o bin/agentreconcile ./cmd/agentreconcile

vet: ## go vet and gofmt check
	$(GO) vet ./...
	@test -z "$$(gofmt -l .)" || (gofmt -l . && exit 1)

test: ## unit tests (no database)
	$(GO) test -count=1 ./internal/... ./pkg/... ./migrations/...

test-integration: ## unit + PostgreSQL integration, fault matrix and process restart tests
	@test -n "$(AR_TEST_DATABASE_URL)" || (echo "set AR_TEST_DATABASE_URL" && exit 1)
	$(GO) test -count=1 ./...

test-race: ## race detector in a Linux container (cgo); reaches the host database
	docker run --rm -v "$(CURDIR)":/src -w /src -e AR_TEST_DATABASE_URL="$(subst 127.0.0.1,host.docker.internal,$(AR_TEST_DATABASE_URL))" \
		-v agentreconcile-gomod:/go/pkg/mod -v agentreconcile-gocache:/root/.cache/go-build $(GO_IMAGE) \
		go test -race -count=1 ./...

fault-matrix: ## run the fault-injection matrix and write reports/fault-results.json
	@mkdir -p reports
	AR_FAULT_REPORT=$(CURDIR)/reports/fault-results.json $(GO) test -count=1 -run TestPostgreSQLFaultMatrix -v ./tests/integration/

up: ## start the Compose stack
	@test -f .env || scripts/dev-env.sh
	docker compose up -d --build --wait

down: ## stop the Compose stack (data is kept)
	docker compose down

demo: ## run the full documented demonstration
	scripts/demo.sh

logs:
	docker compose logs -f api worker ticketlab

clean:
	rm -rf bin reports
