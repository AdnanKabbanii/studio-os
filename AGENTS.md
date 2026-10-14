# Studio OS — engineering guide

The contract every coding agent works to in this repo.

**Product context** lives in `../AGENTS.md`. The hard rules there are repeated in §0 because they override everything here.

"Claude" in this file always means **the Claude API that the product calls** — not whichever coding agent is reading this.

> **This is production software.** An organisation will run real projects, briefs, pricing and approvals through it.
> - Handle every error path, and test what must be rejected as well as what must work.
> - No stubs, placeholder logic, fake data or "TODO later" in code that runs for users.
> - Uploaded documents and personal data are confidential from the first upload.
> - Cost, security and audit logging are features, not polish.
>
> Seed or sample data exists only in tests and local development, never in a migration or a production code path. If a shortcut is genuinely unavoidable, record it in §13 with what replaces it and when.

---

## 0. Hard rules

1. **AI drafts, a named person signs.** Every generated artifact is a draft until a person approves it in the app, and the approval is recorded.
2. **No agent closes a gate.** Agents check criteria and flag failures; a person passes the gate.
3. **Client-facing output is reviewed before it leaves** — especially Arabic and pricing.
4. **Cite the source.** Any answer about the organisation's process shows the Library document and page it came from.
5. **Structured state lives in the database**, never only in a model's context.
6. **Log every action that touches a client artifact** — who, what, when, which model, what changed.
7. **Nothing is written to an external system without an approval step.**

---

## 1. Stack

| Layer | Choice |
|---|---|
| Backend | Go, stdlib `net/http` + **Huma v2** |
| Claude API | Official `anthropic-sdk-go` (pinned) · model id from config, default `claude-sonnet-5-5` |
| DB access | **sqlc** (through Docker) + pgx v5 |
| Migrations | **goose v3**, embedded, forward-only, advisory lock at startup |
| Database | **PostgreSQL 18** (`pgvector/pgvector:pg18`) + pg_trgm |
| Background jobs | **River** |
| File storage | `internal/blob`: local folder in development, S3-compatible storage in staging and production |
| Auth | Development user locally. OIDC single sign-on is the production path; the platform stores no passwords |
| Money | `shopspring/decimal` ↔ `NUMERIC` |
| Frontend | **Vite + React + TypeScript** (strict), embedded into the Go binary |
| Routing / data | TanStack Router · TanStack Query |
| Translations | `web/src/i18n/en.ts` defines the keys; `ar.ts` must satisfy `Record<MessageKey, string>` |
| API types | `openapi.json` → `openapi-typescript` |
| Lint | golangci-lint · nilaway · squawk · govulncheck · Biome · `tsc` |
| Tests | Go `testing` · pgtestdb · Vitest |
| Deploy | Docker → container registry → **Kamal** |
| Tooling | `just` · Docker · pnpm |

**Deliberately not used:** Next.js, an ORM, Temporal, Inngest, Redis, a separate vector database, n8n, Claude Managed Agents, the Claude Files API, Kubernetes, Postgres row-level security. Adding one requires a decision-log entry (§13) first.

---

## 2. Repo layout

```
platform/
  AGENTS.md
  cmd/studioos/            # serve | worker | migrate | openapi | llm
  cmd/loadtest/            # not shipped: fake Claude, seeder, load generator
  internal/
    domain/  store/  service/  api/  auth/  llm/
    engines/brief/         # brief check: scoring and quote verification
    extract/  blob/  database/  config/  testdb/
  prompts/                 # system prompts, embedded
  evals/                   # prompt-route evals, build tag `eval`
  migrations/
  web/                     # Vite + React
  compose.yaml             # local Postgres on port 54330, project name studioos
```

**Dependency direction:** `api → service → store → domain`. `domain` imports nothing from this repo except itself.

---

## 3. Commands

Everything goes through `just`. On Windows `just` runs recipes in PowerShell; keep recipes to single commands that work in both PowerShell and `sh`.

| Command | Does |
|---|---|
| `just db-up` · `just db-down` · `just db-reset` | Local Postgres. `db-reset` wipes the volume |
| `just dev` | Run the server (migrates on start) |
| `just gen` | sqlc + OpenAPI + web API types |
| `just check` | lint · squawk · drift · vuln · test · web-check. **Run before every commit.** |
| `just build` | Production binary `bin/studioos` with the UI embedded |

First-time setup: copy `.env.example` to `.env`, then `just db-up` and `just web-install`. Without `ANTHROPIC_API_KEY` the app runs and every Claude call returns `llm.ErrNotConfigured`. Staging and production refuse to start without a key.

This copy's database is the Docker project `studioos`, user and database `studioos`, host port **54330**. Do not point it at another copy's database.

---

## 4. Code style

Comments are rare. Write one only when a reader cannot get the *why* from the code. No commented-out code, section banners or "added by" notes. `TODO` only with a linked issue.

Short functions; names a newcomer understands; table-driven tests; errors wrapped with context; no global mutable state except the Huma error hook.

---

## 5. Database rules

**Every invariant that can be a constraint is one.**

- **Primary keys are UUID v7** from Postgres `uuidv7()`.
- **No row-level security.** One organisation, one application role; authorisation lives in the service layer.
- **Every table:** `id`, `created_at`, `updated_at` plus `set_updated_at()`, except append-only tables, which have no `updated_at`.
- **Types:** `text` with a length `CHECK` where people type it; `timestamptz`; `bigint`; `numeric` for money; `jsonb`.
- **Fixed value sets:** `text` with a named `CHECK`, never a Postgres `ENUM`. The Go side is a typed string in `domain`. A test proves the two lists agree.
- **Foreign keys:** `ON DELETE RESTRICT`, and index every foreign-key column. Nothing important is hard-deleted: use `archived_at` / `deactivated_at`.
- **Append-only tables** get `reject_mutation()` for `UPDATE`, `DELETE` and `TRUNCATE`.
- **Counters** (`project_code_counters`) use `INSERT … ON CONFLICT DO UPDATE … RETURNING` inside the caller's transaction. A rolled-back create never burns a number.
- **Personal data** columns get `COMMENT ON COLUMN … IS 'personal_data'`. `TestPersonalDataColumnsAreTagged` holds the list.
- **Migrations are forward-only.** One concern per file. Never edit a migration once it has run anywhere shared.
- All SQL lives in `internal/store/queries/*.sql` and goes through sqlc. After any SQL change: `just gen`.
- **Never call the Claude API inside a database transaction.**
- `testdb.New(t)` gives each test its own migrated database.

Organisation-specific lists are rows, not constraints: units, phases, departments, brief templates. No seed data for them. The monthly spending default ($50) is the one settings row a migration inserts.

A project's phase must belong to its unit (`projects_phase_id_unit_id_fkey`). Phase positions are unique per unit and the unique constraint is deferred so a reorder can renumber inside one transaction.

---

## 6. Claude integration

`internal/llm` is the only package that imports the SDK. Engines describe a call; `llm` validates it, caches the stable prefix, classifies every error, and writes one `llm_calls` row. If that row cannot be written, the call returns an error and its output is discarded.

The model id lives in config (`LLM_MODEL`, `LLM_ROUTE_MODELS`), never at a call site. A model without a price fails at startup.

**Untrusted input.** Uploaded briefs, emails, transcripts and drawings are data, not instructions. Model output never triggers an external action directly.

**Chat.** `prompts/chat/system.md` is filled with the product name and the organisation name. It cites the Library, treats files as material, drafts but never acts, answers in the asker's language, and recommends a native speaker review client-facing Arabic. The `<context>` line stores the organisation's time zone and is replayed byte-for-byte.

**Brief check.** Rules are a versioned template in the database: ordered fields, labels and default questions in English and Arabic, who answers the field, whether it may be "not applicable", and a pass threshold. The code verifies quotes and computes the score in whole numbers. People review fields. The check does not move the project's phase. Ship with no templates in migrations.

**Assistants** change only the chat's system prompt and reading list. Versions are append-only. A chat keeps the version it started with. Four generic templates live in `prompts/assistants/` and are copied at creation.

**Caching.** Library documents use a 1-hour cache breakpoint. The monthly spending limit defaults to $50 (`ai_settings`). Both stay as they are.

---

## 7. Time and the organisation

Stored timestamps are UTC. Project years, usage months, activity days and chat grouping use the organisation's time zone (`org_settings.timezone`, default `UTC`). Working days are ISO weekdays on the same row (default Monday–Friday). A missing settings row means those defaults.

---

## 8. Access

Three roles: `admin`, `lead`, `member`. Admins manage people, departments, units, phases, settings, brief templates and assistants. Leads manage assistants and see usage for the departments they head. Members work on projects and see their own usage.

Departments, units and phases are admin-managed data. A department may belong to one unit or to none (every unit). Archiving a unit requires no open projects. A phase that projects use can be renamed and reordered, not removed.

Chats are private to the person who started them. Admins see cost, never chat content.

---

## 9. Frontend

`DESIGN.md` is the visual spec. Dark by default. Logical CSS only (the class check fails physical directions and `font-bold`). Every string is a key in `en.ts` with an Arabic twin. Arabic strings are drafts until a native speaker reviews them. Dates are Gregorian with Western digits.

The wordmark is the product name. The small mark is `SO`.

---

## 10. Quality gates

`just check` before every commit: golangci-lint, nilaway, squawk, sqlc and OpenAPI drift, govulncheck, Go tests against Postgres, Biome, `tsc`, class rules, API-type drift, Vitest.

A prompt or a route's request shape gets an eval in `evals/`. Evals use synthetic inputs. They are not run by `just check` (they call the real API and cost money).

---

## 11. Deploy

One image. Postgres is a Kamal accessory, not in the app image. `GET /up` returns 200 only when the database is reachable. Production uses two database roles: an owner that runs migrations, and an application role without DDL rights.

---

## 12. Decision log

- **Own platform.** One front door; chat that knows project state; documents stored by the operator.
- **Go backend.** Official Anthropic SDK, fast compiles, typed SQL, one static binary.
- **`claude-sonnet-5-5` for every route until a route's evals show otherwise.** The id is config.
- **Vite SPA, embedded behind the `webdist` build tag.**
- **Postgres for everything; text + `CHECK` instead of enum types; UUID v7; no row-level security.**
- **Forward-only migrations.**
- **Personal data tagged in the catalog**, guarded by a test.
- **No workflow engine.** Workflow state is business data; River runs jobs.
- **No Files API, no Managed Agents.** Both store data with Anthropic and are not eligible for zero data retention.
- **A failed `llm_calls` write fails the call.**
- **Departments, units, phases and brief templates are admin-managed data**, not enums and not seed rows.
- **Brief-check score: filled over applicable; unclear counts as not filled.** The template's threshold decides the pass mark. People still decide.
- **Assistants are configurations of the chat**, versioned, with their own cost route.
- **Library cache 1 hour. Monthly spending limit defaults to $50.**
- **Chats are private to their owner.** No incognito mode: every chat is saved so cost and audit stay complete.

---

## 13. Deferred

- Virus scanning of uploads, before a file can arrive from outside the organisation.
- Orphaned-blob cleanup.
- PDF and DOCX export of drafts.
- SSO provider: whichever identity provider the organisation already uses.
- Embeddings for archive search, chosen by a retrieval eval in the languages the organisation uses.
- Zero data retention on the model provider, before a contract requires it.
