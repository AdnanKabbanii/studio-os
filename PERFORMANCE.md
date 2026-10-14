# Performance and load testing

Measured on 2026-10-03 against the production binary. Re-run these tests when a hot path changes: chat sending and streaming, the chat list and chat view, the Usage page, or the job queue. The commands are at the end.

## Summary

- **A small team was the design point. The platform handled about 1,000 people chatting at once with no errors:**
  - 1,000 simultaneous streamed answers;
  - messages sent in 22 ms (99th percentile);
  - the first text arrived within 42 ms (99th percentile).
- **Everyday reads** (project and chat lists, a 24-message chat, search) served about 7,800 requests a second with no errors.
- **Memory is small.**
  - Idle: 4 MB of heap and 15 MB from the operating system.
  - 1,000 open chats: about 90 KB of live memory each.
  - At full stress: under 0.8 GB, on a production server with 8 GB.
- **The real limits are Postgres and Claude, not the Go server.**
  - Under saturation, requests wait for database connections; the server's own code uses under 10% of its CPU.
  - In real use, a Claude answer takes seconds; everything the platform adds is milliseconds.
- **The tests found and fixed five problems:**
  - the Usage page was slow (1.7 s, now 0.29 s);
  - chat search scanned everyone's messages (220 ms, now 1–8 ms);
  - streaming parsed every event's JSON twice, about 40% of streaming allocations;
  - multi-query pages waited for a connection once per query;
  - the database pool defaulted to 4 connections on the planned server.

## Method

| | |
|---|---|
| Machine | Intel i5-13400F (10 cores, 16 threads), 32 GB RAM, Windows 11. The load generator, the server, Postgres 18 (in Docker) and the fake Claude all shared it, so these are conservative numbers: on Linux, with Postgres on its own CPUs, expect better |
| Server | The production binary (`just build`), Go 1.27, in development mode with a separate database |
| Claude | A local fake (`loadtest fake-claude`) that streams 150 text pieces 30 ms apart, so each answer takes about 4.5 s, like a real one. It also returns valid brief-check output. No test touched Anthropic or cost anything |
| Data | A separate `studioos_load` database: 1,000 people, 2,000 projects, 12,000 chats holding 288,000 messages, 400,000 Claude calls over six months, and 120,000 days of activity. Seeding took 20 seconds |
| Load | `loadtest run`: virtual users, each a different seeded person (via the development-only `X-Dev-User` header, so per-person rate limits behave as in real use), working as fast as the server answers |
| Observed | Latency percentiles per operation; server heap, OS memory, goroutines, GC and database-pool waits sampled every 0.5 s from `DEBUG_ADDR`; CPU profiles with `pprof` |

## Results

### Efficiency at rest

| Measure | Value |
|---|---|
| Binary, with the web app embedded | 43 MB |
| Start to accepting requests (migrations already current) | about 70 ms |
| Idle memory | 4.3 MB heap, 15 MB from the OS, 25 goroutines |

### Everyday reads

A mix of what the app requests while people work: project list, project, project documents, chat list, a chat with 24 messages, chat search by title and by message text, and the signed-in person.

| Concurrent users | Requests per second | Median | 99th percentile (slowest operation) | Errors | Peak memory from the OS |
|---|---:|---:|---:|---:|---:|
| 50 | 7,766 | 3–12 ms | 24 ms (24-message chat) | 0 | 98 MB |
| 200 | 7,870 | 21–31 ms | 48 ms (24-message chat) | 0 | 61 MB |

Both rows are the final code with a 48-connection pool; the 50-user run used the final GC settings and the 200-user run the default ones. At 200 users the database is saturated: nearly every query waits for a connection, and throughput stays flat as users are added. That is a Postgres limit on this shared machine, not the web server's.

### Streamed chat

Each virtual user sends a question, reads the streamed answer to the end, and asks a follow-up in the same chat, as fast as the per-person limit allows. Users arrive over about 2 seconds.

| Simultaneous chats | Messages sent per second | Send p99 | First text p50 / p99 | Answer time, p50 (fake takes 4.5 s) | Errors | Live memory | Peak memory from the OS |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 200 | 45 | 242 ms | 47 / 122 ms | 4.62 s | 0 | about 27 MB | 212 MB |
| 500 | 112 | 15 ms | 35 / 38 ms | 4.60 s | 0 | — | 448 MB |
| 1,000 | 216 | 22 ms | 35 / 42 ms | 4.60 s | 0 | 90 MB (about 90 KB a chat) | 789 MB |

Peak memory includes garbage that hasn't been collected yet: the server collects less often on purpose (see *Settings*). Live memory is the heap measured right after a forced collection.

The 200-chat run started all users in the same instant. That burst made the database queue, which is where its 242 ms send p99 comes from; the 500 and 1,000 runs ramp users in and don't queue. Starting 500 users in the same instant also overflowed Windows' queue of incoming connections ("connection refused"): an artifact of the test, not of the server. People don't click in the same millisecond, and in production kamal-proxy keeps connections open.

### Everything at once

500 people streaming answers while 50 others browse as fast as the server lets them (about 3,200 reads a second), all on one desktop:
- **Errors:** none.
- **Reads:** stayed at 12–18 ms (median).
- **Streamed answers:** slowed from 4.6 to 6.4 s (median); sends reached 596 ms at the 99th percentile.

That is graceful degradation at the limit of one machine.

### Job queue (brief checks)

100 brief checks queued at once, against 4 workers and a fake check that takes 3 seconds. All 100 completed in 77 seconds: 1.3 a second, which is the ceiling of 4 workers × 3 seconds, so River adds no measurable overhead. Queuing a check took 277 ms (median) with 100 arriving together, including saving each pasted brief as a project document. A real check takes about 20 seconds of Claude time, so the default 4 workers finish about 12 checks a minute. `JOB_CONCURRENCY` raises that; Anthropic's rate limits are the real cap.

### Usage page (admin, six months, 400,000 calls)

| | Before | After |
|---|---:|---:|
| One admin, median | 1,662 ms | 290 ms |
| Ten admins refreshing nonstop | 5 pages/s, 2.4 s median | 8 pages/s, 1.1 s median |

## What the tests found, and the fixes

1. **The Usage page ran its seven breakdowns one after another**, and the median-latency breakdown sorted on disk (`work_mem` 4 MB, a 22 MB spill). The breakdowns now run in parallel on separate connections, and that one query gets 64 MB of sort memory for its transaction (`service/usage.go`). **5.7 times faster.** If `llm_calls` ever reaches tens of millions of rows, add a daily rollup table.
2. **Chat search scanned every message in the company.** Postgres turned the per-chat `EXISTS` into one scan of all messages, so search time grew with the whole company's history: 218 ms for a person with 2,000 chats. A trigram index on `messages.content` (`migrations/00011`, built `CONCURRENTLY`) brings that to **1–8 ms**, for 29 MB of index on a 172 MB table. Search terms of one or two characters can't use trigrams and still scan.
3. **Streaming parsed every event twice.** The stream loop called the SDK's `AsAny()`, which re-reads the event's JSON, on every text piece: about **40% of all streaming allocations**. It now reads the union's fields directly (`llm/exchange.go`). Collections during 200 streams halved, and the first-text p99 improved from 153 to 122 ms.
4. **Multi-query pages waited for a database connection once per query.** The chat view, brief check, check list and document views now take one connection per request (`Service.reads`). With the same 48-connection pool at saturation, the chat view's median fell from 52 to 31 ms and pool acquisitions from 414,000 to 234,000 for the same work. Together with the larger pool (item 5), throughput at 50 users rose 20% and the chat view's median fell from 16 to 12 ms. Rule, now in `AGENTS.md` §8: never ask the pool for a second connection while holding one, or a busy pool can deadlock.
5. **The pool defaulted to one connection per CPU.** On the planned 4-vCPU server that is 4, and River keeps one for job notifications. `DB_MAX_CONNS` now defaults to 20. Going from 16 to 48 connections on this machine gave 17% more throughput at saturation.
6. **Garbage collection ran about 40 times a second** under read load, because the heap is tiny. The binary now defaults to `GOGC=400` with a 1 GiB soft memory limit (`GOMEMLIMIT`); either environment variable overrides it.

   | | Default | `GOGC=400` |
   |---|---:|---:|
   | Collections in 30 s | 1,254 | 188 |
   | Total GC pause | 776 ms | 125 ms |
   | Throughput | — | 4% higher |
   | Memory | — | about 40 MB more |

## Go or Node?

A small team was the design point, and Claude takes seconds per answer. Either stack would be fast enough for that load. What matters is headroom, predictability and how the work behaves under pressure. To compare the runtimes rather than the frameworks, I built two identical minimal servers: same query, same pool size (16), same stream shape. One used Node 22 with `node-postgres`, the other Go 1.27 with `pgx`. Both got the same load.

| Test | Node 22 (one process) | Go 1.27 |
|---|---|---|
| JSON list of 50 projects from Postgres, 50 concurrent | 1,221 req/s · p50 40 ms · p99 58 ms | **2,695 req/s** · p50 17 ms · p99 45 ms |
| CPU used in 20 s | 19.7 s (one core, flat out) | 46.7 s (about 2.3 cores) |
| 1,000 open streams, each due to last 4.5 s | **8.2 s per stream** (82% late) · first event 61 ms | **4.54 s** (on time) · first event 32 ms |
| Streams completed in 30 s | 3,000 | 5,591 |
| Peak memory, list / streams | **83 / 93 MB** | 116 / 131 MB |

What this shows:
- **Per CPU core, they are about equal** (about 1,200 requests per CPU-second each). Go doesn't run JavaScript-equivalent code faster here; the difference is that one Go process uses every core. Node needs cluster mode (several processes, each with its own memory and database pool) to do the same.
- **Real-time streaming is where Go is clearly better.** With 1,000 chats streaming, Node's single event loop fell behind, and every answer took almost twice as long to arrive. Go kept every stream on schedule.
- **CPU-heavy work stays out of the way in Go.** Reading a 50-page PDF or building a 30-page Claude request runs on its own goroutine, while other requests carry on. In Node, that work blocks the event loop for everyone unless it's moved to worker threads.
- **Node used less memory** in these small servers, by 30–40 MB. Neither number matters on an 8 GB server.
- **The bigger wins of Go here aren't throughput.** One static binary with the web app inside, compiles in seconds, typed SQL (sqlc), and no dependency tree to keep patched.

So yes, Go was the right call for this platform, chiefly because of streaming and multi-core work. Neither stack is the bottleneck at a small team's size; Postgres and Claude are.

## Settings this produced

| Setting | Default | Why |
|---|---|---|
| `DB_MAX_CONNS` | 20 | pgx's default is one per CPU, which is 4 on a 4-vCPU server, and River keeps one for job notifications |
| `GOGC` / `GOMEMLIMIT` | 400 / 1 GiB, set by the binary when not in the environment | 85% fewer collections and 4% more throughput, for about 40 MB more memory; the limit keeps the heap from growing past 1 GiB |
| `JOB_CONCURRENCY` | 4 | Brief checks in parallel; raise it with Anthropic's rate limits in mind |
| `DEBUG_ADDR` | off | Loopback only (config refuses anything else): `/debug/vars` (memory, GC, goroutines, pool waits) and `/debug/pprof` |
| `LLM_BASE_URL` | Anthropic | Sends Claude calls to a gateway, or to the load-test fake |

## Running the tests again

```bash
docker compose exec -T db psql -U studioos -d studioos -c "CREATE DATABASE studioos_load"
go build -o bin/loadtest.exe ./cmd/loadtest
./bin/loadtest.exe fake-claude                     # leave running
./bin/loadtest.exe seed -db "postgres://studioos:studioos@localhost:54330/studioos_load?sslmode=disable" -users 1000
```

Start the server under test without `.env`, so it can never reach Anthropic:

```bash
APP_ENV=development DATABASE_URL="postgres://studioos:studioos@localhost:54330/studioos_load?sslmode=disable" \
HTTP_ADDR=127.0.0.1:8082 DEBUG_ADDR=127.0.0.1:6061 LLM_BASE_URL=http://127.0.0.1:9099 \
ANTHROPIC_API_KEY=load-test-not-a-key STORAGE_DIR=data/load-blobs DEV_USER_EMAIL=load-0000@loadtest.local \
./bin/studioos serve
```

Then run any scenario: `reads`, `usage`, `chat`, `brief` or `mixed` against the platform, or `get` and `sse` against any server:

```bash
./bin/loadtest.exe run -scenario chat -c 500 -d 40s -users 1000
```

Finally, drop the `studioos_load` database and delete `data/load-blobs`.
