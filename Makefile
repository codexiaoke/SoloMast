SHELL := /bin/zsh
export PATH := $(shell go env GOPATH)/bin:$(PATH)
.PHONY: dev-db dev-db-down gen gen-api gen-sql migrate migrate-test test-unit test lint lint-api lint-go lint-web typecheck check build build-go build-web

DEV_DB_URL  ?= postgres://solomast:solomast@127.0.0.1:5439/solomast_dev?sslmode=disable
TEST_DB_URL ?= postgres://solomast:solomast@127.0.0.1:5440/solomast_test?sslmode=disable

dev-db:
	docker compose -f compose.dev.yaml up -d

dev-db-down:
	docker compose -f compose.dev.yaml down

gen: gen-api gen-sql

gen-api:
	pnpm api:bundle
	mkdir -p internal/httpapi/generated
	go tool oapi-codegen -config contracts/openapi/v1/oapi-codegen.yaml contracts/openapi/v1/openapi.yaml
	pnpm gen:api

gen-sql:
	@if grep -q "queries:" sqlc.yaml; then sqlc generate; else echo "sqlc: no query packages configured yet (M0)"; fi

migrate:
	SOLOMAST_DATABASE_URL="$(DEV_DB_URL)" go run ./cmd/solomast migrate up

migrate-test:
	SOLOMAST_DATABASE_URL="$(TEST_DB_URL)" go run ./cmd/solomast migrate up

test-unit:
	go test -short -race ./...
	pnpm test

test:
	SOLOMAST_TEST_DATABASE_URL="$(TEST_DB_URL)" go test -race ./...
	pnpm test

lint-api:
	pnpm api:lint

lint-go:
	go vet ./...
	golangci-lint run ./...

lint-web:
	pnpm lint
	pnpm typecheck

lint: lint-api lint-go lint-web

check: gen lint test

build-go:
	mkdir -p bin
	go build -o bin/panel ./cmd/panel
	go build -o bin/device ./cmd/device
	go build -o bin/mesh-relay ./cmd/mesh-relay
	go build -o bin/helper ./cmd/helper
	go build -o bin/solomast ./cmd/solomast

build-web:
	pnpm build

build: build-go build-web

.PHONY: package-linux package-linux-client package-desktop test-installer
test-installer:
	bash deploy/linux/test/platform.sh
	bash deploy/linux/test/minimal.sh
	bash deploy/linux/test/installer.sh

package-linux:
	bash deploy/linux/package.sh

package-linux-client:
	bash deploy/linux-client/build.sh

package-desktop:
	pnpm --filter @solomast/desktop dist
