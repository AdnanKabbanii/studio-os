# Studio OS

A self-hosted workspace for project-based organisations: projects, client documents, a Library of the organisation's own process, an AI chat that knows project state, and a brief checker that scores incoming briefs against the organisation's templates.

The rule the whole product is built around: **AI drafts, a named person signs.** Every generated artifact stays a draft until someone approves it in the app, every action on a client artifact is logged, and nothing is sent to an outside system without an approval step.

## Features

- **Projects** grouped by unit and phase, with per-year project codes.
- **Documents** with versioning, text extraction and audited downloads.
- **Chat** backed by the Claude API that cites the Library document and page it used, answers in English or Arabic, and never acts on its own.
- **Assistants**: versioned chat configurations (system prompt and reading list).
- **Brief check**: versioned templates, quote verification and a whole-number score; people review every field.
- **Cost controls**: every model call is recorded, with a monthly spending limit.
- **Bilingual UI** (English and Arabic, right-to-left aware).

## Stack

Go (stdlib `net/http` + Huma v2), PostgreSQL 18 with pgvector, sqlc + pgx, goose migrations, River background jobs, the official `anthropic-sdk-go`, and a Vite + React + TypeScript front end embedded in a single binary. See [AGENTS.md](AGENTS.md) for the full engineering guide.

## Getting started

Requirements: Go 1.27+, Docker, Node with pnpm, and [`just`](https://github.com/casey/just).

```sh
cp .env.example .env
just db-up          # Postgres on localhost:54330
just web-install
just dev            # runs migrations, serves on :8080
```

Without `ANTHROPIC_API_KEY` the app runs and every model call returns a "not configured" error. Set the key in `.env` to enable chat and the brief check.

Useful commands:

| Command | Does |
|---|---|
| `just gen` | Regenerate sqlc code, OpenAPI spec and web API types |
| `just check` | Lint, migration lint, drift checks, govulncheck, Go tests, web checks |
| `just build` | Production binary `bin/studioos` with the UI embedded |
| `just eval` | Prompt evals against the real Claude API (costs money) |

## Documentation

- [AGENTS.md](AGENTS.md): architecture, database rules and conventions.
- [DESIGN.md](DESIGN.md): visual spec for the front end.
- [PERFORMANCE.md](PERFORMANCE.md): load-testing notes.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Security issues: see [SECURITY.md](SECURITY.md).

## License

See [LICENSE](LICENSE).
