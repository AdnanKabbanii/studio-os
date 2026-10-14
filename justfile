set dotenv-load := true
set windows-shell := ["powershell.exe", "-NoLogo", "-NoProfile", "-Command"]

race := if os() == "windows" { "" } else { "-race" }
exe := if os() == "windows" { ".exe" } else { "" }
sqlc := "docker run --rm -v " + justfile_directory() + ":/src -w /src sqlc/sqlc:1.31.1"

default:
    @just --list

db-up:
    docker compose up -d --wait db

db-down:
    docker compose down

db-reset:
    docker compose down -v
    docker compose up -d --wait db

db-new name:
    go tool goose -s -dir migrations create {{name}} sql

migrate:
    go run ./cmd/studioos migrate

dev:
    go run ./cmd/studioos serve

web-install:
    pnpm --dir web install --frozen-lockfile

web-dev:
    pnpm --dir web dev

web-check:
    pnpm --dir web run check

llm-ping:
    go run ./cmd/studioos llm ping

# Runs every prompt route's eval set against the real Claude API (costs about US$0.20 a run).
eval:
    go test -tags eval -count=1 -v -timeout 20m ./evals/...

llm-usage:
    go run ./cmd/studioos llm usage

build:
    pnpm --dir web run build
    go build -tags webdist -o bin/studioos{{exe}} ./cmd/studioos

gen:
    {{sqlc}} generate
    go run ./cmd/studioos openapi write
    pnpm --dir web run gen:api

lint:
    golangci-lint run ./...
    go tool nilaway -include-pkgs=studioos/platform ./...

squawk:
    npx --yes squawk-cli@2 --config .squawk.toml migrations/*.sql

drift:
    {{sqlc}} diff
    go run ./cmd/studioos openapi check

vuln:
    go tool govulncheck ./...

test:
    go test {{race}} ./...

check: lint squawk drift vuln test web-check
