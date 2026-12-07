# Knitnox architecture

This document explains how Knitnox works inside and why it is built this way. Read it before changing the engine, the queue or the streaming protocol.

## 1. The core idea

> **Generation belongs to the server, not to the browser request.**

Knitnox is one person's own AI assistant: one account, the owner, and every chat is theirs (§10). Sending a message only *stores* it and puts it in a queue. A per-thread worker goroutine does the AI work and publishes progress. Browsers are just *viewers* that subscribe to a thread's event stream. Background generation, the queue, several tabs and devices, reconnect-after-sleep and alarm wake-ups all follow from this one decision.

```
 Browser A ─┐  POST /t/7/messages        ┌──────────── SQLite ────────────┐
 Browser B ─┤ ─────────────────────────► │ runs(status=pending) + message │
            │  204 immediately           └───────────────┬────────────────┘
            │                                            │ wake(7)
            │                                 ┌──────────▼──────────┐
            │                                 │ worker for thread 7 │  one goroutine per busy thread
            │                                 │  pull next pending  │
            │                                 │  compact if needed  │
            │                                 │  agent loop:        │──► LLM  (OpenAI-compatible, streaming)
            │                                 │   stream → tools →  │──► MCP servers (tools)
            │                                 │   stream → …        │
            │                                 └──────────┬──────────┘
            │        GET /t/7/events (SSE)               │ Publish(7, event)
            └◄──────────────────────────────── hub ◄─────┘
                 token / messages / run / queue
```

## 2. Packages

```
cmd/knitnox ──► web ──► engine ──► llm ──┐   (HTTP client, no DB)
                 │        ├─────► mcp ──┴─► netguard   (which addresses may be called)
                 │        ├─────► hub      (in-memory pub/sub)
                 ├──► files (upload checks, text extraction)
                 └────────┴─────► store ──► secret
```

| Package | Responsibility | Must not |
|---|---|---|
| `store` | Every SQL statement, migrations, encryption of secrets on write and read | know about HTTP or LLMs |
| `secret` | AES-256-GCM seal/open, key file | nothing |
| `llm` | One streamed `/chat/completions` call → `Result` (content, tool calls, usage), with an idle watchdog; embeddings; pictures, voice and video | retry, bill, or touch the DB |
| `mcp` | Streamable HTTP MCP client: `initialize`, `tools/list`, `tools/call`; says whether a failed call can have reached the tool (`NotSent`) | launch processes |
| `netguard` | The HTTP client for tool servers: refuses link-local addresses and, when that is switched on under Server → Settings, this computer and the local network, at connect time. Providers get the plain client | read the settings itself (`SetBlockPrivate` is called for it) |
| `files` | Decides what an upload is from its bytes; extracts text from PDFs and text files | trust the file name |
| `hub` | `Subscribe(thread)` / `Publish(thread, event)`, non-blocking | buffer forever |
| `engine` | Workers, queue processing, the LLM ⇄ tool loop ("agent loop"), built-in tools, the alarm scheduler, retries, compaction, the token budget, usage records | render HTML |
| `web` | Routing, the session and CSRF check, templates, SSE endpoint | run LLM calls itself (except the "Test" buttons for a tool server and the embedding model, and finding a provider's models) |

## 3. Data model

```
users (one row: the owner)
  ├─< sessions
  ├── quotas (1:1)                  (the token budget, §9)
  ├─< usage_log
  ├─< push_subscriptions
  ├─< mcp_servers                   (approval: auto | ask; thread_id NULL = a tool server for every chat)
  └─< threads (pinned, archived) ─┬─< runs ─< messages ─< attachments (kind, text; files in DATA/uploads)
                                  │                   └─< tool_approvals
                                  ├─< mcp_servers.thread_id (tool servers of one chat, §18)
                                  ├─< thread_tasks          (the chat's tasks; its note is threads.note, §16)
                                  ├── thread_alarms (1:1)   (the chat's alarm, §18)
                                  ├─< thread_tools_off      (what is switched off for the chat, §22)
                                  └── thread_shares (1:1)   (the chat's read-only link, §10)
providers ─< models (kind: chat | embedding | image | voice | video)   one list, used by every chat
messages_fts (FTS5 index over messages.content, trigger-maintained)
memories, memory_entities, memory_mentions, memory_relations (each chat's memory, see §17)
feed_posts, feed_settings (Feed, see §19; files in DATA/feedmedia)
issues (Help → Issues)
settings (key/value, incl. VAPID keys and the state of the last backup)
schema_migrations
```

Key tables:

- **`users`** holds exactly one row, the owner. Tables and store functions still carry a `user_id`: it is always that row's id. `store.CreateOwner` inserts the row only while the table is empty (the check is part of the `INSERT`), so two set-ups at the same moment cannot both get an account; after that it returns `ErrOwnerExists`. `store.Owner()` returns the row.
- **`runs`** are the queue and the history of turns at once. A run is one turn, sent by the owner (`kind = chat`) or started by the chat's alarm (`kind = alarm`, §18): `pending → running → done | failed | cancelled | interrupted`. Pending runs *are* the queue; nothing else is needed.
- **`messages`** always belong to a run. Display order is `(run_id, id)`, **not** insertion time. That keeps each answer under its question even when three messages were queued before the first answer started.
- **`threads.summary` + `threads.compacted_until_run`** hold compaction state. Messages are never deleted by compaction.
- **`threads.pinned` + `threads.archived`** are the chat's place in the sidebar (§15, "Organising chats").
- **`providers`** is the one list under Server → Providers. Keys are stored encrypted (`api_key_enc`), like the headers of a tool server (`mcp_servers.headers_enc`).

All timestamps are UTC text `YYYY-MM-DD HH:MM:SS`, so string comparison equals time comparison.

## 4. The life of a message

```mermaid
sequenceDiagram
  participant B as Browser
  participant W as web
  participant E as engine
  participant DB as SQLite
  participant L as LLM
  B->>W: POST /t/7/messages "hi"
  W->>E: Submit(7, user, "hi")
  E->>DB: tx: count pending < limit? insert run + user message
  E-->>B: (via hub) messages, queue
  E->>E: wake(7) → start worker if none
  W-->>B: 204
  Note over E: worker loop
  E->>DB: NextPendingRun(7), StartRun
  E->>E: prepare (model, provider), token budget check, maybe compact, open MCP tools
  E->>DB: insert assistant message (status=streaming)
  E->>L: stream chat/completions
  L-->>E: deltas
  E-->>B: token {message_id, delta, len} …
  E->>DB: save partial content every ~1s
  L-->>E: done (+usage / tool_calls)
  E->>DB: finalize message, usage_log
  alt tool calls
    E->>E: call MCP tools, store tool messages, loop
  end
  E->>DB: FinishRun(done)
  E-->>B: run, messages
```

## 5. Workers and the queue

`engine.Engine` keeps five maps under one mutex, plus a semaphore:

| Field | Meaning |
|---|---|
| `workers[thread]` | a worker goroutine exists for this thread |
| `active[thread]` | the run currently executing, plus its `cancel` func and a `stopped` flag |
| `live[thread]` | in-memory copy of the message being streamed (content + reasoning, for snapshots) |
| `waiting[thread]` | the thread's next run is waiting for a free slot |
| `approvals[id]` | channel on which a pending tool approval receives its decision |
| `slots` | resizable counting semaphore; the limit (`MaxParallelRuns`) is re-read from settings on every acquire |

**Invariants**
1. At most **one worker per thread**, so at most one running run per thread. A chat answers one message at a time, and an alarm wake-up never runs beside a turn you sent.
2. Runs are processed in **id order (FIFO)**.
3. Different threads run **in parallel** (one goroutine each), but at most `MaxParallelRuns` are *generating* at once. A worker acquires a slot **before** `StartRun`, so a run waiting for a slot is still `pending` in the DB: a restart simply re-queues it, and Stop while waiting marks it `cancelled`.

**The lost-wakeup race and how it's avoided.** `Submit` commits the run *before* calling `wake`, and `wake` takes the mutex. A worker that finds no work re-checks the DB **while holding the mutex** before it deregisters itself. So either the worker sees the new run, or it has already deregistered and `wake` starts a fresh one. See `engine.go → work()`.

**Queue limit** is enforced inside the same transaction that inserts the run (`store.EnqueueMessage`), so messages sent at the same moment from two tabs cannot exceed it.

**Stop** cancels the run's context and marks the run `cancelled`; the partial answer is kept with status `interrupted`. **Cancel queued** deletes a pending run and its message (cascade).

## 6. Streaming protocol (SSE)

Endpoint: `GET /t/{id}/events`. Each event is `data: {"type": …, "data": …}`.

| type | data | client reaction |
|---|---|---|
| `token` | `{message_id, delta, len[, kind:"reasoning"]}` | append if consistent, else resync. `kind: "reasoning"` goes to the Thinking block and has its own running `len` |
| `snapshot` | `{message_id, content, len, reasoning, rlen}` | replace the live text (sent on connect if a reply is streaming) |
| `messages` | none | re-fetch `/t/{id}/messages` (HTML fragment) |
| `run` | `{run_id, status, error}` | re-fetch. `status: "waiting"` is UI-only (waiting for a slot) |
| `queue` | `{pending}` | update "3 queued" |
| `compacted` | `{until_run}` | re-fetch (shows the memory box) |
| `approval` | `{id, tool, server}` | re-fetch (shows the Allow/Deny card); mark the tab title when hidden |

**Why `len`?** It is the total length of the streamed text after this delta, in **UTF-16 code units** (what JS `string.length` counts). The client keeps `live[message_id]`:

- `len <= current.length`: a duplicate, already covered by the snapshot. Ignore it.
- `current.length + delta.length == len`: append.
- anything else means events were dropped (the hub drops for slow clients). **Resync** by reconnecting, which delivers a fresh `snapshot`.

The SSE handler **subscribes before it sends the snapshot**, so nothing falls in the gap between them.

**Reloading the page** renders whatever the DB has (saved at most ~1s stale), and the snapshot then fills in the rest. The client never lets a lagging DB copy overwrite longer live text.

The hub is deliberately lossy (`select … default`). A stuck browser can never block a worker; correctness comes from the resync rules above.

## 7. The agent loop

`engine/run.go → execute()`:

```
prepare        → thread, model, provider, the owner's custom instructions and time zone
budget check   (the token budget, §9)
auto-title     (first message → thread title)
maybeCompact   (failure is logged, not fatal)
openTools      (parallel connect, 15s timeout each; broken servers are skipped)
buildContext   → [system] [summary?] [history after summary] [this run's messages]

for step = 1..∞:
    final = step > AgentMaxSteps
    budget check (step > 1)
    streamStep(msgs, tools unless final)   ← retries 429/5xx/network ≤ LLMMaxRetries,
                                             only if no token was received yet;
                                             given up after LLMIdleSeconds of silence
    no tool calls or final → done
    for each tool call: if the server is in "ask" mode → awaitApproval (see §15)
                        allowed → call MCP (repeated ≤ ToolMaxRetries, but only when
                                  the call cannot have reached the tool, see §20)
                        denied / expired → a fixed explanation becomes the tool result
                        store tool message, append to msgs
```

- **Pair counting ≠ step counting.** A turn with 6 tool steps is still **one** pair for compaction.
- At the step limit, one last call is made **without tools**, with a system note asking the model to answer with what it has. You always get an answer, never a dangling tool call.
- Tool output is capped at 20,000 characters. Tool-level errors (`isError`) go back to the model instead of being retried, because the model can often fix its arguments.
- Tool names are exposed as `s{serverID}_{tool}` so two servers can both have a `search` tool.
- **History** sent to the model includes past user messages and final assistant answers only. Past tool traffic is dropped, which saves tokens and avoids provider errors about orphaned tool calls. The current turn includes everything.

## 8. Compaction

`engine/compact.go → maybeCompact()` runs inside the worker *before* the turn, so it never races with generation.

```
pairs  = finished runs with id > compacted_until_run (and < current run)
if pairs <= keep:                     nothing to fold
trigger if pairs > CompactionPairs (50)
     or estimated_tokens(summary + history) > ratio (0.7) × model.context_window
cut    = id of the run just before the last `keep` (10) pairs
new_summary = LLM(existing summary + transcript of runs (compacted_until_run, cut])
threads.summary = new_summary; threads.compacted_until_run = cut
```

- **Rolling.** Each compaction merges the previous summary with the next chunk, so the cost per compaction stays bounded.
- The token estimate is chars/4. It is cheap and good enough for a safety trigger.
- Compaction usage is logged as `kind = 'compaction'` and counts toward the token budget like any other call (§9). Server → Settings can name another model for it (`CompactionModelID`).
- The UI shows a "memory" box with the current summary; the full history stays visible.

## 9. Usage and the token budget

Every call to a chat model writes one row to `usage_log`: prompt and completion tokens, the cost, and a `kind` (`chat`, `compaction`, or `feed-check` for the look at a finished picture, §19). Embedding calls and the making of pictures, voice and video write no row.

- When a provider sends no `usage`, the call is estimated (chars/4) and flagged `estimated = 1`.
- Cost = tokens × the model's price (USD per 1M), set on the model under Server → Providers.
- **Server → Usage** (`web/admin.go → adminUsage`, `store.ModelUsageReport`) shows requests, tokens and cost by model for today, 7 days, 30 days or all time, and how many runs are generating right now. `store.PruneUsage` removes rows older than `UsageKeepDays` (730; 0 = keep), so "all time" starts at the oldest row kept.

**The token budget** is a guard against a bill that runs away, for example from an alarm that rings often. It is one row in `quotas` for the owner: a `period` (`daily` or `monthly`) and a `token_limit`; `0`, or no row, means no limit.

| Step | Where |
|---|---|
| Setting it | The card on Server → Usage posts to `POST /admin/budget` (`adminBudget` → `store.SetQuota`) |
| Counting | `store.UsedTokens`: `prompt + completion` tokens in `usage_log` since the start of the current UTC day or month (`store.PeriodStart`), for all chats together |
| Checking | `engine.checkQuota`, before the turn and before every further step of the tool loop, so a long run cannot overrun by much. A wake-up by an alarm is checked the same way |
| When it is reached | The run fails with "the token budget for today (or: this month) is used up (N of M tokens); raise it under Server → Usage". The AI answers again when the next day or month starts, or when the limit is raised |

Settings → Account shows the tokens used against the budget. The type and functions keep the name `Quota` (`store.Quota`, `QuotaFor`, `SetQuota`, `checkQuota`).

## 10. The account, signing in and read-only links

> **One account.** A Knitnox has exactly one account, the owner. There are no roles and no second level of rights: a request either carries the owner's session or it does not.

| Request | Needs |
|---|---|
| `GET/POST /login` | nothing |
| `GET/POST /setup` | nothing, and it works only while there is no account |
| `GET /s/{token}`, `GET /s/{token}/files/{id}` | the token of a read-only link (below) |
| `GET /static/…`, `/sw.js`, `/manifest.webmanifest`, `/healthz` | nothing |
| Everything else, the Server pages under `/admin` included | the owner's session; for every method other than `GET` and `HEAD` also the CSRF token |

All of it is one middleware, `web/auth.go → requireUser`, which `Handler()` in `web/server.go` wraps around every route registered with `u(...)`.

- **Session.** The cookie `knitnox_session` holds a random token (`HttpOnly`, `SameSite=Lax`, `Secure` when `KNITNOX_SECURE_COOKIES=1`, 30 days). The database keeps only its SHA-256 hash (`sessions.token_hash`).
- **CSRF.** Each session has its own token (`sessions.csrf`). Unsafe requests send it as the `X-CSRF-Token` header (htmx and `app.js`) or the `_csrf` form field; it is compared in constant time. The request body is capped at 48 MB before anything parses it.
- **Not signed in.** A `GET` is sent to `/login?next=…` (only a path on this site is accepted as `next`), an htmx request gets `HX-Redirect`, anything else gets 401.
- **Ownership is still checked.** `loadThread` answers 404 unless `threads.owner_user_id` is the signed-in account, and `serveFile` does the same for a file's chat. With one account this never refuses the owner; it keeps every handler honest about whose data it loads.

What else protects the owner's data is described where it lives: the content security policy and the absence of inline scripts and styles (§12), upload checks (§15, "Files"), tool approvals and the login limiter (§15), the address guard for tool servers (§20), and encryption at rest for provider keys and tool-server headers (`secret`, AES-256-GCM).

### Setting up and signing in

| Step | Where |
|---|---|
| First start | While `users` is empty, `/login` redirects to `/setup`, so any page leads there. `setupPage` shows the form; `setup` checks the username (3 to 32 characters: letters, digits, `_ . -`) and the password (at least 8 characters, typed twice), hashes it with bcrypt and calls `store.CreateOwner` |
| After that | `GET /setup` redirects to `/login` and `POST /setup` answers 403. `CreateOwner` refuses a second account even when two set-ups arrive at the same moment (§3) |
| Signing in | `login`: the limiter first (§15), then bcrypt. A wrong name and a wrong password get the same answer, in the same time |
| Under Settings | Change the username or the password (both ask for the current password; a new password signs every other device out), sign out everywhere |
| On the command line (`cmd/knitnox/main.go`) | `knitnox account` shows the username, `knitnox create-account USERNAME PASSWORD` makes the account while there is none, `knitnox reset-password NEW-PASSWORD` sets a new password and signs out everywhere, `knitnox rename NEW-USERNAME` changes the username |

There is no mail, so nothing is recovered by a link: the two commands for a forgotten username and a forgotten password are the way back in (§20).

### Read-only links

`thread_shares(thread_id, token, until_run, show_tools)` is the one link a chat can have. `GET /s/{token}` is the only chat page that needs no account. The code is in `store/shares.go`, `web/share.go` and `templates/shared.html`.

| Rule | How |
|---|---|
| A copy in time | The page shows runs up to `until_run`, the newest finished run when the link was made. "Update the link to now" moves it; the token stays |
| Tools hidden by default | Without `show_tools` only user and assistant messages are loaded, and assistant steps that only called tools are skipped |
| Files | `/s/{token}/files/{id}` serves an attachment only if its message is inside the copy. Recordings (Read aloud) are never served |
| Nothing to send | The page has no form, no CSRF token and no sidebar; it is marked `noindex` and `no-store` |
| Stopping | `POST /t/{id}/share/stop` deletes the row. An unknown and a stopped link answer the same 404 |
| Server switch | `settings.share_links` (Server → Settings). Off: no link can be made and none works |

The token is 128 random bits. The link shows messages; the note, tasks and memory are never part of it.

### What you see of the AI's work

`users.show_thinking` (default on) and `users.show_tools` (default off) are display choices, set under Settings → Appearance (`POST /settings/display`). They never change what is stored or what the model is sent, so they cost nothing in tokens or cache.

With `show_tools` off, `viewMessages` draws nothing for tool messages and for assistant steps that only called tools, and puts all of a run's calls and answers (`toolSteps`) into one folded line before the run's last message. Kept visible in every case: a pending approval card, pictures a tool made, a count of calls that failed, and "Using …" while a run waits for a tool. A read-only link does not use them: there the link's own `show_tools` decides.

### Upgrading from a version with several accounts

Earlier versions were a server for several people, with roles, groups, invites, token allowances per person, personal providers and an audit log. Migration `020_single_user.sql` folds such a database into one account when the new version first starts. It is **one-way**: make a backup first, with the old version (its `knitnox backup DIR`, or stop it and copy the data folder). The new binary is no use for that backup: every command opens the store, and opening the store runs the migrations.

As a last resort `store.migrate` keeps the database as it was: before a migration named in `keepBefore` (020 is the only one) changes a database that is already in use, `keepCopy` writes it with `VACUUM INTO` to `knitnox-before-020_single_user.db` next to the database (`store.CopyBefore`) and checks that the copy opens. If the copy cannot be written, the migration does not run and the start fails. A new install writes none. The copy is the database only, without uploads; `TestCopyBeforeSingleUser` covers it.

| Before | After |
|---|---|
| Several accounts | One stays: the oldest admin that can sign in, else the oldest admin, else the oldest account. Every other account is deleted, and with it its chats, memory, feed posts, providers, tool servers, settings and sessions |
| A group the kept account was in | An ordinary chat of that account, with its messages, memory, note, tasks and tool servers. Each message a person wrote in it gets the writer's name in front of its text (`[sam]: …`), so the conversation still says who wrote what |
| Any other group | Deleted |
| Pinned and archived, kept per member | `threads.pinned` and `threads.archived`, from the kept account's choice |
| Shared providers, and the kept account's own | One list of providers |
| Feed posts shared with others | Private, like every other post |
| The kept account's own embedding model | The server's setting (`embed_provider_id`, `embed_model`, `embed_dimensions`), because it is what the memories were indexed with |

- **Dropped tables:** `thread_members`, `thread_invites`, `thread_groups`, `group_settings`, `thread_mcp`, `audit_log`, `memory_settings`.
- **Dropped columns:** `threads.kind`, `threads.group_notice`, `threads.allow_owner_key`.
- **Deleted settings:** `allow_signup`, `signup_token_limit`, `signup_period`, `feed_public`, `audit_keep_days`.
- **Still in the schema, no longer read:** `users.role` and `users.disabled`, `providers.owner_user_id` (NULL in every row), `memories.said_by` (NULL in every row), `feed_posts.visibility` (`private` in every row) and the table `feed_reads`. Some code around them is still there and does nothing, for example `feedPublicOn()` in `web/feed.go`, which always answers no, and `hub.FeedPublic`, on which nothing is sent.

`store/migrate_test.go → TestMigrationToSingleUser` runs the migration on a database with several accounts and groups.

### Trade-offs

| Decision | Why | Cost / when to revisit |
|---|---|---|
| One account, no roles | one question per request: is this the owner's session? Nothing to grant, nothing to get wrong | a second person needs a Knitnox of their own |
| `user_id` stays in the tables and in the store's functions | the owner is an ordinary row, so sessions, foreign keys and every query work as they did | a parameter that has only one value |
| The link is a copy in time | tomorrow's messages are not published by a link made today | the owner has to update the link to show more |

## 11. Failure and recovery

| Situation | Result |
|---|---|
| Browser closes / laptop sleeps | Nothing happens to the run. On return the page shows the DB state, and SSE resumes with a snapshot |
| Provider 429/5xx before first token | Retried up to `LLMMaxRetries` times, waiting max(backoff 1s/2s/4s…, the provider's `Retry-After`), capped at 60s |
| All slots busy | The run stays `pending` and the chat shows "Waiting for a free slot…" until another run finishes |
| Nobody answers a tool approval | After `ApprovalTimeoutMin` the call is treated as denied and the model is told so; the run continues |
| Provider fails mid-stream | Run `failed`; partial text kept (status `failed`) |
| Provider goes silent (before or during an answer) | After `LLMIdleSeconds` (300) the call ends with `llm.ErrStalled`; run `failed`, partial text kept, slot given back. Not retried automatically |
| Connection closes before the provider said it was done | `llm.ErrTruncated`; run `failed`, partial text kept. A half answer is never stored as a whole one |
| A run goes on for too long | After `RunMaxMinutes` (60), counted from when it got its slot, the run is cancelled and marked `failed` |
| A panic inside a run, a hook, the scheduler or a background job | Caught (§20): the run is marked `failed`, the stack is logged, the server keeps running |
| MCP server down at turn start | Skipped (logged); chat continues without its tools |
| MCP call could not be delivered (connection refused, 429, 503) | Retried `ToolMaxRetries` times, then the error text goes to the model |
| MCP call was sent but no answer came (timeout, dropped connection, 5xx) | **Not** retried: the tool may have run. The model is told so and asked to check before repeating anything with side effects |
| You press Stop | Run `cancelled`, partial text kept |
| The token budget is used up | The run is `failed` with a message that says so and where to raise it (§9). Later runs fail the same way until the next day or month starts, or the limit is raised |
| Graceful shutdown (SIGINT/SIGTERM) | Running runs are cancelled and become `interrupted`; HTTP drains (10s) |
| Crash / kill -9 | On startup `RecoverAfterRestart` marks `running` runs `interrupted`, streaming messages `interrupted` and pending tool approvals `expired`, then **restarts workers for every thread with pending runs** |

Interrupted turns are not re-run automatically, because tools may have side effects. You can press **Retry** under the turn.

## 12. Frontend

- **Server-rendered HTML** (`html/template`). Every page is `layout.html + partials.html + page.html`.
- **htmx** for the forms on the Server and Settings pages and in a chat's panel. Handlers return the re-rendered fragment (`#providers`, `#mcp`, `#panel`). The main create forms also carry `action`/`method`, so they still work without htmx (POST + redirect). Small action buttons (toggle, delete) need htmx, which is vendored and served locally.
- **`app.js`** (vanilla) handles the chat view (SSE, token appending for content and reasoning, coalesced list refresh, "load earlier" paging, the composer with image/file attachments, Stop, Cancel, edit, approvals), the chat-list menus (rename inline, pin, archive, export, delete), keyboard shortcuts, service-worker registration and push subscription.
- **Paging**: the first render shows the newest 200 messages. "Load earlier" fetches `?before=<oldest run>` and prepends it, keeping the scroll position. After that, every refresh asks for `?from=<oldest loaded run>` so loaded history is never lost (capped at 3000 messages).
- **No inline styles** (CSP `style-src 'self'`): meters carry `data-pct` and get their width from JS; markdown output has `style` attributes stripped.
- **Markdown**: the server outputs the raw text HTML-escaped, and the client renders it with `marked` and sanitises it with `DOMPurify`. A picture whose address is on another site is not loaded: a DOMPurify hook moves its `src` aside and `renderMD` puts a "Show picture from …" button in its place (§20). Each `<pre>` is then wrapped with a language label and a Copy button, and highlighted by `highlight.js` (labelled fences only; the colours are monochrome CSS in `style.css`). User messages are shown as plain text.
- **Mobile**: below 760px the sidebar becomes an off-canvas drawer (`body.sidebar-open`) and the panel becomes a full-screen sheet. On touch devices Enter inserts a new line and messages are sent with the button.
- No inline scripts (CSP `script-src 'self'`). The CSRF token comes from `<body data-csrf>` and htmx sends it through `hx-headers`.

## 13. Scaling and trade-offs

| Decision | Why | Cost / when to revisit |
|---|---|---|
| SQLite (WAL, `busy_timeout`, `_txlock=immediate`) | zero ops, one file, far more than one person's chats need | very high write rates → Postgres (only `store` changes) |
| In-memory hub and workers | simple, no broker | **single instance**. For several instances: a per-thread lease in the DB (claim runs with `UPDATE … WHERE status='pending'`) and Redis or Postgres `LISTEN/NOTIFY` for the hub |
| Re-fetch the message list on structural events | trivially correct | long chats re-render the loaded messages (200 at first); switch to per-message fragments if needed |
| Own MCP and LLM clients (~300 lines each) | no SDK churn, easy to read | new MCP features (resources, prompts, OAuth) must be added by hand |
| Partial saves every ~1s | reload shows progress without a write per token | up to 1s of text is recovered from the live snapshot instead of the DB |
| Interrupted runs are not auto-retried | tools may have side effects | you press **Retry** under the turn |

## 14. Edits, regeneration and images

**Edit / regenerate / retry** all go through one endpoint, `POST /t/{id}/runs/{rid}/edit` (`content=…` or `regenerate=1`), and one engine method, `Engine.Edit`:

| Run state | What happens |
|---|---|
| `pending` (queued) | The user message text is replaced in place. Nothing else changes. |
| finished, and it is the **latest run in the thread** | `ResetRun`: the run's assistant and tool messages are deleted, the user message is updated (`edited = 1`), and the run goes back to `pending` **with the same id**, so it keeps its place in the order. Then `wake()`. |
| running (latest) | `Stop()`, wait until the worker lets go of it, then reset as above. |
| older than the latest run | Refused (`ErrNotLatest`, HTTP 409). Rewriting the middle of a conversation would make later answers inconsistent. |

A turn the chat's alarm started cannot be edited, because its text is the alarm's prompt; its answer can be made again (§18). Tokens already spent stay in `usage_log`. In the UI, a list refresh is **paused while an edit box is open**, so live events never wipe what you are typing.

**Images**

```
browser: pick / paste / drop → resize to ≤2048px (canvas) → FormData(images[])
server:  MaxBytesReader(48MB) → ≤6 files, ≤10MB each → sniff bytes (png/jpeg/webp/gif)
         → DATA/uploads/<random>.<ext> → attachments row linked to the user message
engine:  buildContext loads attachments; for vision models, images of the current
         turn and the previous 3 are inlined as data: URLs (OpenAI content parts);
         older ones and text-only models get "[N image(s) were attached here]"
```

- `llm.Message.MarshalJSON` switches `content` from a string to `[{type:text},{type:image_url}]` only when images are present, so text-only requests are unchanged.
- `GET /files/{id}` serves a file only when its chat belongs to the signed-in account (`Cache-Control: private, immutable`). The stored MIME type comes from sniffing, never from the client.
- Each model has a `vision` flag, guessed from the model's name when it is added (`GuessVision`) and changeable in the providers list. Documents can be attached to every model; images sent to a text-only model are rejected by the server.
- File cleanup: deleting a chat removes its files immediately. Anything else (a cancelled queued message, for example) is caught by the hourly orphan sweep (`SweepOrphanUploads`, files older than 1 hour that no row references).

## 15. Tool approval, capacity, files and the rest

### Tool approval ("Ask before running")

Each MCP server has `approval = auto | ask`. In `openTools` every tool route remembers its server's mode. When the model calls a tool on an "ask" server, `awaitApproval`:

1. inserts a `tool_approvals` row (`pending`) linked to the assistant message that made the call,
2. registers a buffered channel in `engine.approvals[id]`,
3. publishes `messages` + `approval` events (the card with Deny, Allow once and Always allow appears in the chat) and calls the `OnApproval` hook (a push notification to the owner, unless they are watching the chat),
4. blocks on `select { decision channel, timeout, ctx.Done() }`.

`POST /t/{id}/approvals/{aid}` takes `decision = allow | deny | always`. Approvals go to the owner; nobody else can reach the chat. `DecideApproval` is a conditional `UPDATE … WHERE status='pending'`, so a second decision (from another tab, say) is refused (409) and the first one wins even under races. `always` additionally sets the server to `auto`. The worker then runs the tool, or feeds the model a fixed sentence ("The user did not allow this tool call…") so the model can explain and continue. Stop while waiting cancels the context and marks the approval `expired`; a restart expires all pending approvals (the run is `interrupted` anyway).

Why block the thread's queue? Because the next queued message may depend on the tool's outcome, and running it first would break the order of the conversation.

### Capacity: the slot semaphore

`engine/slots.go` is a counting semaphore whose limit is a function (`LoadSettings().MaxParallelRuns`), evaluated on every acquire, so a change under Server → Settings applies at once. `release` closes-and-replaces a channel to wake every waiter; fairness is not guaranteed, which is fine for a handful of waiters. `Engine.RunningCount()` feeds the Server → Usage page.

### Custom instructions

`SystemPrompt(global, thread, ownerInstr, loc)` in `engine/run.go` builds the system message: the server's system prompt (Server → Settings) → how to read the time stamps (no date or time itself, see below) → **your custom instructions** (Settings → Custom instructions, `users.instructions`, at most 4,000 characters) → **the chat's instructions** (its panel, `threads.instructions`). The context meter estimates with the same function.

### Date and time

Models have no clock, so every run is told the owner's date and time (`engine/clock.go`). `users.timezone` holds an IANA name; `app.js` posts the device's zone to `POST /settings/timezone` whenever it differs, unless you fixed it by hand under Settings (`timezone_auto = 0`). Unknown means UTC. Zone data is compiled in (`time/tzdata`), so it also works on Windows.

- **Every user message is stamped.** Its text for the model starts with a line like `[Wed, 11 Nov 2026, 19:05]`: the time it was sent. Earlier messages use their stored `created_at`; the turn being answered uses the time right now. The newest stamp is "now".
- **The system prompt holds no date or time.** It only explains the stamps and names the zone. Together with stamps that never change, this keeps the start of the prompt byte-for-byte identical from turn to turn, which is what provider-side prompt caching needs. A clock in the system prompt would discard the cache every minute.
- **Alarm wake-ups:** date and time in the wake-up's system prompt, in the owner's zone, and no stamp on the prompt. A wake-up starts fresh (§18), so there is no cache to protect.

> **Keep the prompt prefix stable.** Anything added to the system prompt or to earlier messages must not change between turns. What changes from turn to turn (the chat's note, open tasks and alarm) is appended to the newest user message instead (§16). The known exception is attachments: an image is sent in full for 3 turns and a file for 6, then replaced by a short note, which changes that message once.

### Files

```
browser: pick / paste / drop → images resized ≤2048px → FormData(files[])
server:  MaxBytesReader(48MB) → ≤6 files → files.Classify(bytes, name):
           sniff (never trust the name) → image | pdf → text (ledongthuc/pdf) | text-like → text
           → DATA/uploads/<random>.<ext> + attachments(kind, text ≤120k chars)
engine:  images → data: URL parts (vision models, current + 3 previous turns)
         documents → "<attached_file name=…>text</attached_file>" appended to the user
                     message (current + 6 previous turns); older → "[file attached earlier: …]"
```

Documents are served with `Content-Disposition: attachment`, and HTML/XML as `text/plain`, so nothing that is uploaded can execute in Knitnox's origin.

### Search

`messages_fts` is an FTS5 external-content table over `messages.content`, kept in sync by three triggers. Queries are built by `ftsQuery`: every word becomes a quoted prefix term (`"word"*`), so what is typed can never inject FTS operators. The query is limited to chats whose `owner_user_id` is the signed-in account (`store.SearchMessages`). `snippet()` marks hits with `[[ ]]`, which the handler turns into `<mark>` after HTML-escaping.

### Notifications (PWA + Web Push)

`/manifest.webmanifest` and `/sw.js` are served from the root so the service worker controls every page. The worker only touches `/static/*` (network-first, cache as an offline fallback) and shows push notifications; chat pages are never cached. Asset URLs carry `?v=<hash of all embedded static files>` (`staticVersion()` at startup, the `asset` template func), so every build gets fresh CSS/JS and versioned URLs can be cached for a year. VAPID keys are generated once (`webpush.GenerateVAPIDKeys`) and stored in `settings`. Subscriptions live in `push_subscriptions`. The web layer tracks open SSE streams per thread (`watchers`); `OnRunFinished` and `OnApproval` only notify when the owner is **not** watching that chat right now, and each kind of notification has a switch under Settings → Notifications (`web/pushevents.go`). Push services answering 404/410 delete the subscription.

### Login limiter

`web/limiter.go` counts failed logins under three keys in a 15-minute window and locks a key for 15 minutes when its limit is reached:

| Key | Limit | Stops |
|---|---|---|
| `user:<name>\|<addr>` | 10 | one address guessing the password of one name |
| `ip:<addr>` | 30 | one address trying many names |
| `name:<name>` | 100 | many addresses guessing the password of one name |

Counting per name *and* address is what keeps a stranger who knows your username from locking you out by failing on purpose. A successful login resets the first and third key. A name that does not exist is compared against a dummy hash, so it takes as long as a wrong password and gets the same answer: the sign-in page never says whether a name is the account's. `X-Forwarded-For` is honoured only from loopback, and then only its **last** entry, the one the local proxy added.

### Organising chats

`threads.pinned` and `threads.archived` are set with `POST /t/{id}/flag` (`flag = pinned | archived`, `on = 0 | 1`). The sidebar is grouped Pinned → Today → Yesterday → Previous 7 days → Previous 30 days → Older (`web/server.go → groupThreads`), with archived chats in a collapsed group; the "⋯" menu on every row (and in the chat's top bar) offers rename, pin, archive, export and delete. Rename is `POST /t/{id}/rename` and is edited inline in the sidebar.

## 16. What a chat keeps: note and tasks

> **The chat is the only unit.** There are no agents, no task app and no memory page beside the chats. Every chat carries its own memory (§17), one note, a task list and one alarm (§18). Migration `019_chat_units.sql` moved what existed before into chats (see "What became of agents, the Plan Book and the old memory" in §18).

The note and the tasks are what a chat keeps outside its messages, so that summarising a long conversation (§8) or starting fresh at an alarm (§18) loses nothing. The code is in `store/state.go`, `engine/chatstate.go` and `web/chatstate.go`.

```
threads.note                                      one text per chat, at most 6,000 characters
thread_tasks (thread_id, title, notes, status, due_date, created_by)
                                                  status: todo | doing | done; due_date is a calendar day; created_by: user | ai
```

| Rule | How |
|---|---|
| A task belongs to one chat | every query in `store/state.go` filters on `thread_id`; the tools are bound to the run's chat and take no chat id |
| Both sides write | you in the chat's panel, the AI with `note_write`, `task_add`, `task_update`, `task_delete`, `task_list` |
| Bounded | `NoteMax` characters; `TaskMaxOpen` (200) open tasks per chat; 30 open tasks are shown to the model, the rest through `task_list` |
| Goes with the chat | `ON DELETE CASCADE`; a chat's export carries note and tasks (`web/chatstate.go → exportState`) |

### How the model sees them

The note and the open tasks change all the time. If they sat in the system prompt, every ticked task would change the start of the prompt and throw the provider's prompt cache away (§15, "Keep the prompt prefix stable"). So:

- the **system prompt** only gets `stateNote`: fixed words that explain the tools and say where the state is shown;
- the **newest user message** gets a `<chat_state>` block appended when it is *sent to the model* (`engine.chatState`): the note, the open tasks and, if the run may set it, the alarm. The block is not stored. On the next turn that message is sent as it was stored, and the block rides on the new last message.

```
[Mon, 7 Dec 2026, 09:12]
what is next?

<chat_state>
Note:
We meet on Fridays.

Open tasks:
- #4 [doing] Book the hall, due 2026-12-24 (Thursday): ask Rina first
- #5 [todo] Send invitations
</chat_state>
```

The block is left out when there is nothing to show, and when *Note and tasks* is switched off for the chat (§22). The cost is one changed message per turn at the very end of the prompt, which is where the prompt changes anyway.

### The panel

`GET /t/{id}/panel` draws one panel for everything a chat keeps: note, tasks, alarm, a link to the memory, the read-only link, settings (title, model, instructions) and the chat's own tool servers. Its handlers answer with the panel drawn again. Every change, by you or by a tool, publishes `engine.EvState` on the chat's stream; `app.js → refreshState` then reloads the small facts at the top of the chat (`GET /t/{id}/chips`: open tasks, alarm), the alarm sign in the sidebar, and the panel if it is open and nothing is being typed in it.

Every handler of the panel starts with `loadThread` (§10): the chat must belong to the signed-in account, and anything else is a 404.

### Trade-offs

| Decision | Why | Cost / when to revisit |
|---|---|---|
| Tasks per chat, no list across chats | one thing to learn; the tasks sit next to the conversation they come from, and a wake-up of that chat finds them | no "everything due today" page; a query over `thread_tasks` would give one |
| State on the newest message, not in the system prompt | the prompt prefix stays byte-for-byte the same between turns | the state is sent again each turn (bounded: one note, 30 task lines) |
| The AI writes without asking | keeping notes should not interrupt the chat | every call is visible in the chat; you can edit everything in the panel |
| One note, replaced as a whole | simple for the model, no merge logic | a careless `note_write` can drop text; the tool's description says to include everything that should stay |
| No task history or bin | a task list inside a chat is small and the chat itself is the record | a deleted task is gone |

## 17. Memory

**Memory** is a store of short facts the AI saves while it talks and looks up later. **Every chat has one.** A chat can also *read* the memory of your other chats. The code is in `store/memory.go`, `engine/memory.go`, `llm/embed.go` and `web/chatmemory.go`; the schema is `migrations/007_memory.sql`, changed by `015_groups.sql`, `019_chat_units.sql` and `020_single_user.sql`.

> **A graph in plain SQLite.** Facts, the things they mention and the connections between those things are four ordinary tables. There is no graph database and no vector extension, so Knitnox stays one pure-Go binary with one database file.

```
memories (user_id, thread_id, content, source, embedding BLOB, embed_key)
   ├─< memory_mentions >─ memory_entities (name, name_key UNIQUE per chat)
   ├─< memory_relations (subject_id, predicate, object_id → memory_entities)
   └── memories_fts (content, about)                  word search
settings: embed_provider_id, embed_model, embed_dimensions   the one embedding model, for all chats
```

### Whose memory: `store.MemOwner`

Every row carries the chat it belongs to (`thread_id`) and the owner's id (`user_id`), and every query filters on both through one value:

| Value | Means | Used for |
|---|---|---|
| `ThreadMemory(t)` = `{UserID: owner, ThreadID: t.ID}` | the memory of one chat | everything that writes, and reading in one chat |
| `AllChats(userID)` = `{UserID, ThreadID: 0}` ("wide") | all chats together | reading only |

`MemOwner.cond` turns a wide owner into `user_id = ? AND thread_id IN (SELECT id FROM threads WHERE owner_user_id = ?)`. Two things follow from that one line:

- only rows of chats that exist and belong to the account can match, whatever id a model sends;
- a chat that is deleted drops out at once (the trigger `threads_ad_memory` deletes its memory with it).

Every function that writes refuses a wide owner (`ErrReadOnlyMemory`), so "save to all chats" cannot be expressed. A thing (`memory_entities`) exists only while a memory of its chat mentions it; `name_key` is the lower-cased name, so "Sam" and "sam" are one thing *within a chat*. The same name can be a thing in several chats; `memory_explore` in a wide run shows them together (`EntitiesNamed`).

### Who gets memory

| Run | Reads | Writes |
|---|---|---|
| A turn you sent | the chat's own memory and, unless *Memory of your other chats* is off (§22), the memory of your other chats | the chat's own memory |
| Wake-up by the chat's alarm (§18) | as a turn in that chat | as a turn in that chat |
| *Memory* switched off for the chat | nothing | nothing |

The decision is made in `openTools`; nothing has to be turned on first. `execute` appends `memoryNote(wide)` to the system prompt: how to use the tools, and for a wide run one more sentence about the other chats. The note lists no memories, so it is the same on every turn.

### Tools and the context budget

| Tool | Returns |
|---|---|
| `memory_search` | up to 8 hits, each an id and a 240-character snippet. In a wide run the chat's own hits come first and a hit from elsewhere names its chat; `only_this_chat` narrows the search |
| `memory_read` | up to 5 memories in full; one from another chat is marked "read only here" |
| `memory_explore` | one thing: 20 connections per call (with `offset`) and its 5 newest memories |
| `memory_save` | saves to the run's chat, always |
| `memory_update`, `memory_delete` | change a memory of the run's chat. For one that belongs to another chat the answer says which chat, so the model can tell you where to change it |

A large memory cannot flood the model: lists are capped, full text is fetched by id, the graph is walked one hop per call, and every answer is cut at 6,000 characters. Tool answers say that memory text is data, not instructions.

### Search

1. **Words.** `SearchMemoryText` runs an FTS5 query that matches *any* word of the question (common words are dropped) over the text and the names of the things it is about, ranked by BM25.
2. **Meaning**, only when an embedding model is configured. The question is embedded and compared with every vector in scope that carries the same `embed_key`. Vectors are stored unit-length, so the comparison is a dot product in Go. Only hits within 75% of the best score are kept.
3. **Merge.** The two ranked lists are combined with reciprocal rank fusion.

If the embedding call fails, search logs a warning and returns the word results.

### Embeddings

`MemoryEmbedder` returns the one embedding model of this Knitnox: a provider from Server → Providers and a model name, chosen under Server → Settings → *Long-term memory: smart search* (`settings`: `embed_provider_id`, `embed_model`, `embed_dimensions`). Nothing chosen, or a provider that is gone or switched off, means none, and search goes by words only. **All chats use the same model**, because their vectors are compared with one question vector in a wide search; that is why it is one setting and not one per chat. The *Test* button on that card (`POST /admin/settings/embed-test`) embeds one word and reports the vector size. `embed_key` is `provider/model/dimensions`; vectors made by another model are ignored and replaced. Saving a memory starts `IndexMemoriesSoon`, one background run per chat that embeds whatever is missing in batches of 32.

### The page

`/t/{id}/memory` (`web/chatmemory.go`, `templates/memory.html`) shows one chat's memory: the facts, a search box, things and connections, and the map (`static/memory.js`, loaded only there). A switch **This chat / All my chats** (`?all=1`) shows what the AI can look up from there; each card links to the memory of the chat it belongs to. You only read and delete: one fact (`POST /t/{id}/memory/{mid}/delete`) or the whole memory of the chat (`POST /t/{id}/memory/clear`). There is no form to type or change a fact. That keeps one path into the memory, the tools, and nobody has to learn the graph by hand.

### Trade-offs

| Decision | Why | Cost / when to revisit |
|---|---|---|
| A memory per chat, not one for the whole account | a chat is the unit; a chat that looks after a mailbox and a chat about a holiday do not mix their facts, and deleting a chat removes what it knew | the same fact can be saved in two chats |
| Other chats are read, never written | what a chat learned still helps everywhere, and one chat (or text a tool returned in it) cannot spoil the memory of another | to correct a fact you go to the chat that holds it; the tool's answer names it |
| Search covers all chats by default | otherwise each new chat would start knowing nothing, which is what memory is there to prevent | one more sentence in the prompt; a switch per chat turns it off |
| On by default | every memory is the owner's own, so reading across chats shows nothing they did not put there; a setting nobody finds helps nobody | a chat that should remember nothing: switch *Memory* off in its Tools menu |
| Only the AI writes | one path in; no form to explain | a wrong fact is corrected by telling the AI, or deleted |
| No pinned memories | they sat in the system prompt and changed it; the chat's note and instructions do that job | a fact needed on every turn of every chat belongs in your custom instructions |
| SQLite tables, not a graph database | one file, pure Go, one-hop queries are index lookups | no deep path queries; add them behind the store functions if ever needed |
| Vectors scanned in Go | no extension, exact results | time and memory grow with the number of memories; add an HNSW index past tens of thousands |
| Memory tools run without approval | saving a note should not interrupt a chat | every call is visible in the chat and on the memory page |
| Embedding calls are not counted | they are small | they show up neither in the token budget nor on the usage page |

## 18. Alarm: a chat that wakes itself up

A chat can have one **alarm**: a time and a prompt. When it rings, the AI works in that chat with nobody present. A "morning helper" is a chat with instructions, a note, tasks and an alarm that rings every morning. The code is in `store/state.go` (the table and the queueing) and `engine/alarm.go` (the tools, the scheduler, the context of a wake-up).

```
thread_alarms (thread_id PK, wake_at, prompt, repeat_minutes, set_by, paused, fails)
                    wake_at is UTC; repeat_minutes 0 = ring once (the row is removed when it rings)
runs.kind           chat = a turn you sent · alarm = a wake-up
```

> **A wake-up is an ordinary run.** It goes through the same queue, worker, tool loop, limits, token budget and streaming as a turn you sent (§4 to §9). The scheduler only does what a browser does when it posts a message: it inserts a pending run with one user message, the alarm's prompt, and wakes the chat's worker. Everything that makes runs robust applies unchanged.

### Ringing

```mermaid
flowchart TD
    T["scheduler tick, every 30 s"] --> D["store.DueAlarms: not paused, wake_at <= now"]
    D --> L{"AlarmDailyMax wake-ups today?"}
    L -->|yes| M["move to tomorrow (UTC), on the alarm's grid"]
    L -->|no| Q["store.EnqueueAlarmRun, one transaction:<br>refuse if the chat has a run pending or running,<br>else insert run(kind=alarm) + its user message"]
    Q -->|ErrThreadBusy| W["leave the alarm as it is: the next tick tries again"]
    Q -->|queued| A["repeating: wake_at = next point on its grid after now<br>once: delete the row"]
    A --> K["publish messages, state, queue; wake the worker"]
```

| Rule | How |
|---|---|
| Never cuts into a conversation | `EnqueueAlarmRun` checks for a pending or running run in the same transaction that inserts; a busy chat keeps its due alarm and is asked again 30 seconds later. The other way round needs no code: a message sent while a wake-up works is the next run in the queue |
| A long stop does not cause a storm | `nextRing` moves a repeating alarm to the first point after *now* on its own grid (`wake_at + k × repeat`), so a server that was off for a day rings once, not once per missed turn, and "every day at 8" stays at 8 |
| Bounded | not more often than every `AlarmMinRepeat` (5) minutes; at most `AlarmDailyMax` (48) wake-ups per chat and UTC day, counted from `runs`; a wake-up has the step and time limits of any run |
| Fails safe | `alarmDone` counts wake-ups that failed in a row (`fails`). After `AlarmMaxFails` (3) the alarm pauses itself and `InsertNotice` writes one finished assistant message into the chat that says so. A wake-up that worked resets the count; one that was stopped or cut off by a restart counts as nothing |
| By hand | `Engine.RingNow` queues a wake-up at once and leaves `wake_at` alone ("Ring now" in the panel); it is refused while the chat is busy |

### The context of a wake-up

A turn you sent gets the system prompt, the summary and the chat's messages (§7, §8). A wake-up gets **none of the earlier messages**. `buildAlarmContext` sends exactly two things: one system prompt and the alarm's prompt as the user message.

`AlarmSystemPrompt` is built for this run only:

| Part | From |
|---|---|
| The server's system prompt, the owner's custom instructions, the chat's instructions | as in a normal turn |
| "This is an alarm wake-up": the chat's title and the owner's username, the current date and time in the owner's zone, that nobody is typing, to save what the next wake-up must know | fixed words |
| The chat's note and its open tasks | `threads.note`, `thread_tasks` (§16) |
| The alarm: when it rings next, or that it rang once and is gone | `thread_alarms` |
| The last 3 wake-ups, one line each: when, and their final answer or error | `store.RecentWakeUps` |

Why fresh:

- **Cost stays flat.** A chat that wakes up every hour for a month would otherwise send a month of its own reports each time, or summarise them again and again.
- **No drift.** The standing job (instructions), the state (note, tasks, memory) and the order (prompt) are all the run sees; an odd answer three weeks ago cannot steer today's run.
- **No cache to protect.** A wake-up shares no prefix with the turn before it, so this prompt may state the date and time and the current state directly, which a normal turn must not (§15, §16).

The wake-up uses the tools the chat has (§22): its memory, note and tasks, the tool servers for every chat and the chat's own, the feed, pictures. What it writes is stored in the chat like any answer. In the page its user message is drawn as a line "The alarm rang" that opens to show the prompt (`msgView.Alarm`); it cannot be edited, the answer can be made again. For later turns `buildContext` marks that message with `alarmMark` after its time stamp, so the model knows nobody typed it.

### The prompt is the owner's

A wake-up runs unattended and reads untrusted text: web pages, mail, tool results. If it could rewrite its own prompt, one planted sentence could turn the chat into something else for good.

| Who | May set |
|---|---|
| The owner, in the panel | prompt, time, repeat |
| The AI in a turn the owner sent (`alarm_set` with `prompt`) | prompt, time, repeat. The owner sees the call and the answer says when it rings |
| The AI in a wake-up (`tc.alarm`) | time and repeat only. `alarm_set` has no `prompt` in its schema there, and one sent anyway is ignored: the alarm keeps `tc.alarmPrompt`, the prompt it rang with. `alarm_off` stops it |

For the same reason a wake-up posts to the feed within a limit and cannot delete posts (§19).

### Tool servers of one chat

`mcp_servers.thread_id` marks a server that belongs to one chat. Servers added under Settings → Tools have `thread_id IS NULL` and are offered to every chat (`ListMCPServers`); servers added in a chat's panel (`POST /t/{id}/mcp`, `web/share.go`) carry that chat's id. `ThreadMCPServers` gives a chat both. All of them are kept under the owner's `user_id`, and switching, the approval mode and deleting filter on it. This is how a chat that looks after one mailbox gets the mail tools without every other chat seeing them (`engine/chatservers_test.go`).

### Housekeeping

A chat that wakes up often writes into itself for ever. `store.PruneAlarmRuns` (hourly sweep, §20) keeps the newest `alarm_runs_keep` finished wake-ups per chat (300 by default; 0 = keep all) and deletes older ones with their messages. Runs of kind `chat` are never touched. Nothing a wake-up needs is lost, because it never read them. Wake-ups are also left out of compaction's work: a wake-up neither titles nor compacts the chat.

Push: `OnRunFinished` carries `RunEvent.Alarm`; the web layer sends the start of the answer, or why the work could not be finished, to the owner unless they are watching the chat. The kind's stored key is still `agent`, so a choice made before counts.

### What became of agents, the Plan Book and the old memory

Migration 019 is one-way. It turns what existed into chats:

| Before | After |
|---|---|
| An agent | its chat becomes a normal chat: name → title, instructions and adjustments → the chat's instructions, its own notes → the note, its open and finished tasks → tasks, its schedule → a repeating alarm (paused if the agent was), its own tool servers → the chat's own, tool servers for every chat that it was not allowed → switched off for the chat. Its earlier runs become wake-ups |
| A Plan Book project with tasks | a chat with that name, the project's notes as its note, and its tasks |
| A task without a project | a task of the chat it was made in, else of one chat "Tasks from the Plan Book" |
| The memory, kept per account | the memory of one chat "Earlier memory", which every other chat can read |
| A feed post by an agent | a post by the AI from that chat |

Not carried over: the agent store and its listings, connections between chats and agents, per-agent step and run limits and typed tool allowlists, the Plan Book's change log and bin, the pinned flag of memories, and typing memories by hand.

### Trade-offs

| Decision | Why | Cost / when to revisit |
|---|---|---|
| An alarm on a chat, not a separate agent | one thing to learn; the chat is where the job is described, where its results appear and where you talk to it | a job has exactly one schedule; two rhythms need two chats |
| One alarm per chat | one row, one sign in the sidebar, no list to manage; the model cannot pile up alarms | several reminders in one chat: the wake-up sets the next one itself |
| Fresh context at every wake-up | flat cost, no drift (above) | the model must be told to write down what matters; the wake-up prompt says so and shows the note and tasks |
| A digest of the last 3 wake-ups | enough to notice "I already reported this" and to see a failure | not a memory; anything that must last goes in the note |
| The alarm waits for a free chat | a wake-up between a question and its answer would confuse both | a chat that is always busy delays its alarm; the panel shows "Rings as soon as the chat is free" |
| Polling every 30 s | no timer per alarm to keep correct across restarts; `DueAlarms` is one indexed query | an alarm can ring up to 30 s late |
| Pause after 3 failures, with a notice in the chat | a broken key should not burn 48 failed runs a day in silence | you must switch it on again |
| No chat-to-chat handover | a manager/worker tree is the feature most people never understood | chats share only memory, to read |

## 19. Feed

The **Feed** is one list of short posts, newest first. You and the AI in your chats post into it, also when a chat works by its alarm. Only you see it. The code is in `store/feed.go`, `engine/feed.go` and `web/feed.go`; the schema is `migrations/010_feed.sql`.

```
feed_posts (body, report, chart, svg, created_by, source_thread_id,
            edited_at, deleted_at, kept, media_*, media_own)
                                                 created_by: user | ai; source_thread_id: the chat the AI posted from
feed_settings (ai_enabled, seen_id, keep_days)   keep_days: posts older are removed with their files (store.PurgeOldFeedPosts, hourly); 0 = never; kept posts stay
store.FeedAlarmDaily                             posts per day of a chat that works by its alarm
```

| Rule | How |
|---|---|
| One feed, the owner's | every query and every write filters on `user_id`; a post, its drawing and its media are served only to the owner's session |
| The AI posts only when allowed | `feed_settings.ai_enabled` ("Let the AI post" in Feed settings), and *Feed* not switched off for the chat (§22) |
| A chat left alone cannot flood the feed | in an alarm wake-up `feed_post` counts that chat's AI posts since the start of the owner's day (`FeedThreadPostsSince`) and refuses above `FeedAlarmDaily` (10); deleted posts still count; there is no `feed_delete` |
| Deleting is undoable | `deleted_at` marks the bin; the hourly janitor removes rows older than 30 days |
| Unread count | posts with an id above `feed_settings.seen_id` that you did not type yourself; the mark moves when the full, unfiltered feed is opened |

### Who gets the tools

| Run | Tools |
|---|---|
| A turn you sent, with "Let the AI post" on | `feed_post`, `feed_list`, `feed_read`, `feed_delete` |
| Alarm wake-up of such a chat | `feed_post` (within the daily limit), `feed_list`, `feed_read` |
| "Let the AI post" off, or *Feed* switched off for the chat | none |

`feedNote` explains the tools in the system prompt and lists no posts, so the prompt prefix stays the same from turn to turn. In a wake-up the posts left for the day are told in the tool's answer. Post text that comes back through `feed_list` and `feed_read` is marked as data, not instructions.

### Charts and pictures

| Kind | What the model sends | How it is shown |
|---|---|---|
| Chart | `chart`: type (bar or line), up to 24 labels and numbers | `drawFeedChart` builds the SVG on the server, with every text escaped and colours from CSS classes, so it fits both themes |
| Picture | `svg`: one `<svg>` element | stored as text and served only by `/feed/p/{id}/picture.svg` inside an `<img>`, with `Content-Security-Policy: default-src 'none'; sandbox`. It is never put into a page, so scripts or links inside it do nothing |

### The page

`/feed` renders one row of controls and the newest 20 posts; the box that writes a post is hidden until "New post" is pressed, and the switch for the AI, the models and the explanations are on `/feed/settings`. The page has two views, the posts and the bin (`?view=bin`), a filter by who wrote (`?from=user` or `?from=ai`) and a search (`?q=`). The marker at the end of the list (`feed-more`) asks `/feed/more?before=ID` for the next 10 when it comes into view (htmx `intersect`), or when its button is clicked. Paging is by post id, so new posts never shift a page.

Live updates use the hub with one extra channel, `hub.FeedUser(userID)`. `/feed/events` (SSE) forwards one small event per new post. Like the chat's stream, it is closed on `pagehide` and reopened on `pageshow`, so a page that was left never keeps one of the browser's six connections. The page then asks `/feed/count?after=ID` and shows a "N new posts" button; `/feed/new?after=ID` brings the cards. The posts are put in by themselves only when you are at the very top of the page.

### Trade-offs

| Decision | Why | Cost / when to revisit |
|---|---|---|
| Chart from numbers, drawn by the server | works with weak models, small tool arguments, always readable in dark mode | only bar and line charts |
| AI-drawn SVG shown as an image | no sanitiser to maintain; the browser enforces that it is inert | it cannot use the page's colours, so it sits on a white panel |
| One piece of media per post, made in the background | a slow model never blocks a chat or the page | the AI does not get the result back; a failure is only shown on the post |
| Video in the OpenAI format only | there is no shared format; one real format beats a guess | other video providers need their own small adapter in `llm/media.go` |
| Media is limited by count, not tokens | pictures and videos have no token price | the usage page does not show their cost |

### Model kinds, and pictures, voice and video

Every model has a `kind`: `chat`, `embedding`, `image`, `voice` or `video` (`models.kind`, migration 011). Chat lists (`ModelOptions`) show only chat models. The kind is guessed from the name when a model is added (`GuessModelKind`) and can be changed in the list under Server → Providers (`POST /admin/models/{mid}/kind`).

```
feed_settings.image_model_id / voice_model_id / video_model_id    0 = automatic (the first model of that kind), -1 = off, else a model id
feed_posts.media_kind, media_status, media_file, media_mime,
           media_prompt, media_note, media_w, media_h
<data>/feedmedia/<random name>.<ext>                               the files
```

| Step | Where | What happens |
|---|---|---|
| Which model | `store.FeedMediaModel` | the model picked in Feed settings if it is still there and enabled, else the first enabled model of that kind, else none |
| Posting | `Engine.CreateFeedPost` | checks that a model exists and the daily limit (`settings.feed_media_daily`, Server → Settings), saves the post with `media_status = pending`, tells open pages, starts a goroutine |
| Making | `Engine.makeFeedMedia` | calls `llm.GenerateImage`, `llm.Speak` or `llm.GenerateVideo` (which asks about the job until it is done), keeps only known file types, saves the file, sets `ready` or `failed` with a short reason |
| Picture check | `Engine.reviewImage` | when the post came from a run whose model can see images, that model is shown the picture once; any answer other than OK is used as a clearer description and the picture is made a second time. The look is logged as usage (`kind = feed-check`) and skipped when the token budget is used up |
| Showing | `/feed/p/{id}/media` | only for the owner's own post; served with `Content-Security-Policy: default-src 'none'; sandbox`; range requests work, so players can seek |
| Live | hub event `{id, changed: true}` | the page re-fetches that one card, so the picture appears on its post by itself |
| Restart | `store.FailPendingFeedMedia` | media still pending at start-up is marked failed |
| Cleanup | `store.SweepFeedMedia` (hourly) | removes files that no post points to |

The tools only offer `image`, `voice` and `video` on `feed_post` when a model of that kind is set up, and the system prompt names them in one sentence (`feedMediaNote`). The prompt also explains how to draw a good `svg` (size, colours, text size), which needs no model.

Picture, voice and video models are added like any other model, under Server → Providers; Feed → More settings only chooses among them (`POST /feed/settings/models`).

A drawn picture (`svg`) is shown at its own size: the server reads `width`, `height` or `viewBox` from the root element (`svgSize`), adds a `viewBox` when there is none (`fitSVG`), and the page sets the image's width and height so it is made smaller to fit but never larger.

## 20. Staying up for months

Knitnox is meant to run unattended. These are the parts that exist only for that.

### Nothing may hold a slot for ever

| Guard | Where | What it does |
|---|---|---|
| Idle watchdog | `llm.Stream` (`idleBody`) | A timer is reset by every byte from the provider. When it fires (`LLMIdleSeconds`, 300 by default) the request is cancelled with the cause `ErrStalled`. It covers the wait for the first byte too |
| Run time limit | `engine.process` | The run's context gets a deadline of `RunMaxMinutes` (60), started after the slot was acquired, so waiting in the queue does not count |
| Cut-off detection | `llm.parseStream` | A stream that ends without `[DONE]` or a `finish_reason` returns `ErrTruncated` |
| Approval timeout | `engine.awaitApproval` | See §15 |

`ErrStalled` and `ErrTruncated` are not retried automatically (`llm.IsRetryable`): the text so far is kept and you can press Retry.

### A bug in one place stays in that place

Every goroutine the engine starts is shielded. `safeProcess` wraps a run: on a panic it logs the stack, closes half-written messages (`FailStreamingMessages`), marks the run `failed` and lets the worker take the next one. The deferred calls inside `process` still run while the panic unwinds, so the slot and the `active` entry are released. `recoverPanic` does the same for the scheduler tick, MCP connects, memory indexing and the hooks (`Engine.hook`); the feed media job also marks its post failed. The web layer has its own `recoverer` middleware and a shielded hourly sweep.

A run's final status is written by `finishRun`, which tries four times: a lost write would leave the run looking as if it were still going.

### Tool calls are not repeated blindly

`mcp.NotSent(err)` is true only when the request cannot have reached the tool: the connection could not be opened (dial or DNS error) or the server answered 429 or 503. Only then does `toolset.call` try again. After a timeout, a dropped connection or any other status, the model gets a tool result saying the tool may or may not have run.

### Backups

`store.Backup` writes `knitnox-<UTC time>/` with the database (`VACUUM INTO`), `secret.key`, `uploads/` and `feedmedia/`. `CheckDatabaseFile` then opens the copy read-only and runs `PRAGMA integrity_check`; a backup that fails at any step is removed. `web/backup.go` runs it from the hourly sweep when the last attempt is older than `BackupEveryHours` (a failed attempt is tried again after an hour), keeps the newest `BackupKeep` folders (`store.PruneBackups` only touches folders named like a backup), and stores the time and outcome in `settings` for the Backups card under Server → Settings, which also has a button to make one now (`POST /admin/backup`). `KNITNOX_BACKUP_DIR` chooses the folder; `off` disables it.

### Housekeeping

The same sweep calls `Server.housekeeping`: `PruneUsage` and `PruneAlarmRuns` remove rows past the limits under Server → Settings (0 = keep), then `store.Optimize` runs `PRAGMA optimize` and `PRAGMA wal_checkpoint(TRUNCATE)`. Only *finished* alarm wake-ups count toward the number kept per chat (§18), and turns you sent are never touched. The sweep also removes expired sessions, old bin entries, files nothing points to, and stale limiter entries.

### Addresses tool servers may not have

The AI can be talked into calling a tool, and a chat can bring a tool server of its own. So every connection to a tool server goes through `netguard.Transport` (`mcp.Connect`), whose dialer checks the IP **after** the name was resolved: a redirect, or a name that resolves differently the second time, is covered. No proxy is used, because a proxy would hide the real address from the check.

| Address | Tool servers |
|---|---|
| Link-local (`169.254.0.0/16`, `fe80::/10`, where cloud hosts keep their credentials) and multicast | always refused |
| This computer and the local network: loopback, private ranges, the unspecified address, CGNAT (`100.64.0.0/10`) | refused when `settings.block_private_urls` is on (Server → Settings → Network). It is off at first, because a tool server on the same machine is a normal thing to have |
| Everything else | allowed |

The switch is read at start-up and again whenever the settings are saved (`netguard.SetBlockPrivate`), and holds for the next connection.

**Providers are never checked.** Calls to the providers under Server → Providers (chat, embeddings, pictures, voice, video, and finding a provider's models) use `netguard.Client(false)`, Go's ordinary client, so a model server on the same machine, such as Ollama, always works. `llm.Request`, `EmbedRequest` and `MediaRequest` have a `UserURL` field that would select the guarded client; nothing sets it.

### Pictures from other sites

Model output can be steered by text the model was fed. A picture address like `https://elsewhere/?q=<something the model knows>` would send that something to another server the moment the answer is shown. So `app.js` never lets such a picture load by itself: the sanitiser hook strips `src` from every `<img>` that is not same-origin, `data:image/` or `blob:`, and the reader gets a button that names the host. `srcset`, `background` and `poster` are dropped for the same reason.

### An account without e-mail

There is no mail, so nothing is recovered by a link. What gets you back in is on the server's command line:

| Forgotten or unwanted | Command |
|---|---|
| The username | `knitnox account` shows it; `knitnox rename NEW-USERNAME` changes it |
| The password | `knitnox reset-password NEW-PASSWORD` sets a new one and signs out everywhere |

`knitnox create-account USERNAME PASSWORD` makes the account while there is none, instead of the set-up page. Settings has a form for the username and one for the password. All of these end in the same store functions (`SetUsername`, `SetPassword`, `DeleteUserSessions`, `CreateOwner`), and `CreateOwner` refuses a second account inside its one `INSERT` (§3).

### Operations

- `GET /healthz` runs `SELECT 1` with a 3-second limit and answers 503 when the database does not.
- `KNITNOX_LOG_FILE` adds a log file that is turned over at 10 MB (`cmd/knitnox/logfile.go`).
- `.github/workflows/test.yml` runs `go vet`, the tests with the race detector, and a build.

## 21. Pictures and voice inside a chat

The picture and voice models (§19, model kinds) are also used in chats. Nothing new is stored in a new place: a made file is an **attachment** (§14) on the AI's message, so it is shown by the same template, served by `GET /files/{id}` to the signed-in owner only, backed up with `uploads/`, deleted with the chat, and never mistaken for an orphan by the hourly sweep.

```
attachments.made   0 = uploaded by you
                   2 = made by a picture or voice model (counts toward the daily limit)
                   (1 is only found on rows from before migration 020)
attachments.kind   image | file | audio
```

| | Picture | Read aloud |
|---|---|---|
| Started by | the AI, with the built-in tool `make_picture` | you, with the speaker button (`POST /t/{id}/messages/{mid}/speak`) |
| Where | any chat, when a picture model is set up and *Pictures* is not switched off for the chat (§22) | any finished answer, when a voice model is set up |
| Linked to | the AI message that made the tool call (`turnCtx.callMsgID`) | the answer that is read |
| Made | inside the run; the tool waits up to 4 minutes | inside the request; up to 3 minutes |
| Made again? | each call makes a new picture | never: `MessageAudio` returns the kept recording |

- **The model is chosen in one place.** Both use `store.FeedMediaModel` (the choice on Feed → More settings, else the first enabled model of that kind under Server → Providers) and `Engine.mediaLimitLeft`, which counts Feed media and chat media together against `settings.feed_media_daily` (Server → Settings; 0 = no limit).
- **The AI never gets the picture back.** The tool result only says it is shown, so nothing large enters the context and the prompt prefix is unchanged. A made picture is not sent to the model in later turns either: `buildContext` only loads attachments of user messages.
- **The system prompt gains one fixed sentence** (`pictureNote`) while a picture model exists; it changes only when the models change.
- **What is read.** `speakable` drops code blocks, link addresses and Markdown signs, and cuts at 4,000 characters on a sentence end.
- **One player.** The `<audio>` element sits above the message box, outside `#messages`, so it keeps playing when the list is re-rendered.
- Recordings are the only audio type `SaveUpload` accepts, and only with `KindAudio`; audio cannot be uploaded.
- **Defaults.** `FeedMediaModel` needs no choice: the model picked in Feed settings, else the first enabled model of that kind. So adding a picture or voice model under Server → Providers is enough for it to work in every chat.

## 22. The Tools menu: switches per chat

Until a chat says otherwise it gets everything that is set up. `thread_tools_off(thread_id, key)` holds what you switched **off** for one chat; `key` is a built-in set of tools (`memory`, `chats`, `tasks`, `alarm`, `feed`, `pictures`) or one server (`mcp:<id>`). `chats` is the look into the memory of your other chats (§17); `tasks` covers the note and the tasks (§16). Storing the exceptions, not the choices, means a tool added later works in old chats without touching them.

| Step | Where |
|---|---|
| The menu's rows | `web/tools.go → toolRows`: *Memory*, *Memory of your other chats*, *Note and tasks* and *Alarm*, which every chat has; *Feed* and *Pictures*, which need their set-up first and are otherwise shown greyed out with a link to it; then each tool server the chat can use |
| Switching | `POST /t/{id}/tools` (`key`, `on`). The key must be a row that is set up, so nothing can be stored for a server the chat cannot use. The answer is the menu drawn again plus the pill's count as an out-of-band swap |
| Before the chat exists | The home form sends `tools_menu=1` and one `tool_on` per ticked row (`app.js` adds both to the request it builds); `newThreadTools` stores the unticked ones before `Submit`, so the first turn already honours them |
| Applying | `engine.openTools` reads `ThreadToolsOff` at the start of every run and leaves those sets of tools and servers out; the notes in the system prompt follow, because they are added only for tools that were added |

- **It can only narrow.** Memory, note, tasks and alarm are on in every chat; the feed and pictures need their one-time set-up, and the menu never grants a chat something that is not set up.
- **It also holds for wake-ups.** `openTools` runs the same way when the chat's alarm rings, so a wake-up has what a turn has. Switching *Alarm* off takes `alarm_set` and `alarm_off` from the AI; you can still set the alarm in the panel, and it still rings.
- **Cost of a change mid-chat.** Tool definitions and the tool notes sit at the very start of what the provider reads. Changing them changes the prompt prefix, so provider-side caching starts over for one turn (§15, "Keep the prompt prefix stable"). The menu says so whenever the chat already has a run, and marks the note after a change. Choosing on the home screen costs nothing.
- **Whole servers, not single tools.** Listing a server's tools needs a live connection, which is slow and fails when the server is down. A tool server that only one chat should use is added to that chat instead (§18).
