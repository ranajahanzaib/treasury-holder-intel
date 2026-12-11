.PHONY: bootstrap dev migrate indexer test lint typecheck build

-include .env
export POSTGRES_DB POSTGRES_USER POSTGRES_PASSWORD POSTGRES_PORT DATABASE_URL ETHEREUM_RPC_URL

bootstrap:
	pnpm install
	GOPATH="$(CURDIR)/.go/gopath" GOMODCACHE="$(CURDIR)/.go/pkg/mod" GOCACHE="$(CURDIR)/.go/cache" go mod download

dev:
	pnpm dev

migrate:
	GOPATH="$(CURDIR)/.go/gopath" GOMODCACHE="$(CURDIR)/.go/pkg/mod" GOCACHE="$(CURDIR)/.go/cache" go run ./services/indexer migrate

indexer:
	GOPATH="$(CURDIR)/.go/gopath" GOMODCACHE="$(CURDIR)/.go/pkg/mod" GOCACHE="$(CURDIR)/.go/cache" go build -o bin/treasury-verifier ./services/indexer

test:
	pnpm test
	GOPATH="$(CURDIR)/.go/gopath" GOMODCACHE="$(CURDIR)/.go/pkg/mod" GOCACHE="$(CURDIR)/.go/cache" go test ./...

lint:
	pnpm lint
	GOPATH="$(CURDIR)/.go/gopath" GOMODCACHE="$(CURDIR)/.go/pkg/mod" GOCACHE="$(CURDIR)/.go/cache" go vet ./...

typecheck:
	pnpm typecheck

build:
	pnpm build
	GOPATH="$(CURDIR)/.go/gopath" GOMODCACHE="$(CURDIR)/.go/pkg/mod" GOCACHE="$(CURDIR)/.go/cache" go build ./services/indexer
