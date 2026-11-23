.PHONY: local-backend local-backend-stop build test unit web-unit coverage smoke integration e2e e2e-clean test-all test-report test-report-quick vet check web-install web-dev radar-dev web-check radar-check setup setup-remote configure start status doctor up down logs run backup restore remote-on remote-off remote-status

GO_PACKAGES := $(shell go list ./... | grep -v '/web/node_modules/')

.PHONY: inbox-dev inbox-check
inbox-dev:
	node web/inbox/server.mjs

inbox-check:
	go test -race -p 1 ./internal/inbox
	node --test web/inbox/server.test.mjs

build:
	go build -o bin/rori ./cmd/rori
	go build -o bin/rorid ./cmd/rorid
	go build -o bin/rori-device ./cmd/rori-device
	mkdir -p bin/device
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o bin/device/rori-device-linux-amd64 ./cmd/rori-device
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o bin/device/rori-device-linux-arm64 ./cmd/rori-device
	CGO_ENABLED=0 GOOS=darwin GOARCH=amd64 go build -trimpath -o bin/device/rori-device-darwin-amd64 ./cmd/rori-device
	CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -o bin/device/rori-device-darwin-arm64 ./cmd/rori-device
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -o bin/device/rori-device-windows-amd64.exe ./cmd/rori-device
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -trimpath -o bin/device/rori-device-windows-arm64.exe ./cmd/rori-device

test:
	go test -race -timeout 60s $(GO_PACKAGES)

unit: test

web-unit:
	cd web && npm run test:unit

coverage:
	./scripts/go_coverage.sh
	cd web && npm run test:unit:coverage
	python3 scripts/check_quality.py

smoke:
	./scripts/smoke.sh

integration:
	./scripts/integration.sh

e2e:
	./scripts/e2e.sh

e2e-clean:
	./scripts/purge-e2e-projects.sh

test-all: test-report

test-report:
	python3 scripts/test_report.py

test-report-quick:
	python3 scripts/test_report.py --quick

vet:
	go vet $(GO_PACKAGES)

check: test vet
	cd web && npm run check

web-install:
	cd web && npm install

web-dev:
	@set -a; . ./.env; set +a; cd web && npm run dev -- --hostname 127.0.0.1

local-backend:
	./scripts/local-backend.sh start

local-backend-stop:
	./scripts/local-backend.sh stop

radar-dev:
	@set -a; . ./.env; set +a; cd web/radar && npm run dev

web-check:
	cd web && npm run check

radar-check:
	cd web/radar && npm run typecheck && npm run build

configure:
	./scripts/configure.sh

setup:
	./setup.sh

setup-remote:
	./setup.sh --remote

start:
	docker compose up -d
	./scripts/doctor.sh

status: doctor

doctor:
	./scripts/doctor.sh

up:
	docker compose up -d --build

down:
	docker compose down

logs:
	docker compose logs -f api worker

run:
	@set -a; . ./.env; set +a; go run ./cmd/rori

backup:
	./scripts/backup.sh

restore:
	@test -n "$(FILE)" || (echo 'usage: make restore FILE=.backup/paro-....sql.gz' >&2; exit 2)
	./scripts/restore.sh "$(FILE)"

remote-on:
	./scripts/remote-access.sh on

remote-off:
	./scripts/remote-access.sh off

remote-status:
	./scripts/remote-access.sh status
