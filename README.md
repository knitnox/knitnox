<div align="center">

<img src="favicon.svg" width="88" height="88" alt="Knitnox logo">

# Knitnox

### A personal AI assistant for one person. One Go binary. One SQLite file.

One account, yours: no multi-user, no groups.<br>
Every chat has its own graph memory, note, tasks and alarm. Plus MCP tools.<br>
Self-hosted, any OpenAI-compatible model, local or cloud.

[![test](https://github.com/knitnox/knitnox/actions/workflows/test.yml/badge.svg)](https://github.com/knitnox/knitnox/actions/workflows/test.yml)
![Go 1.26+](https://img.shields.io/badge/Go-1.26%2B-black?logo=go&logoColor=white)
![SQLite](https://img.shields.io/badge/SQLite-one%20file-black?logo=sqlite&logoColor=white)
![Self-hosted](https://img.shields.io/badge/self--hosted-Linux%20·%20macOS%20·%20Windows-black)

[**Website**](https://knitnox.github.io/knitnox/) · [**Download**](#download) · [Quick start](#quick-start-from-source-no-api-key-needed) · [Architecture](docs/ARCHITECTURE.md) · [Features](docs/FEATURES.md) · [User guide](docs/USER_GUIDE.md) · [Developer guide](docs/DEVELOPER_GUIDE.md)

</div>

<br>

Knitnox is **your own AI assistant on your own machine**. It has exactly one account, the one you make on the set-up page at the first start. There is no sign-up, there are no other accounts and no groups: every chat, every provider and every setting is yours.

It has **one building block, the chat**. There are no separate agents, task apps or memory pages to learn: a chat remembers, keeps a note and a to-do list, and can wake itself up by an alarm to work while you are away. Each of these is a set of tools the model can call, and the server decides on every run which of them it gets.

| | |
|---|---|
| **Runtime** | Pure Go, no CGO. One binary with the UI, migrations and docs embedded. |
| **Storage** | One SQLite file. Copy the data folder and it runs on another machine. |
| **Models** | Any OpenAI-compatible endpoint: Ollama, LM Studio, OpenAI, OpenRouter, Groq. One list of providers for all your chats, and a token budget if you want one. |
| **Tools** | 14 built-in tools, plus any MCP server over Streamable HTTP. |

## The map: one unit

Everything lives in a chat, and every chat is yours. A chat reads what your other chats remember and writes only to its own memory.

```text
  YOU: one account, in a browser or as an installed app on your phone
            │
            ▼
  ┌────────────────────┐  reads   ┌──────────────────────────────┐
  │ A chat             │ ───────▶ │ the memory of your other     │   writes only to its own
  │ you and the AI     │          │ chats                        │
  └────────────────────┘          └──────────────────────────────┘

  EVERY CHAT carries its own
  ┌──────────────┐ ┌──────────────┐ ┌──────────────┐ ┌──────────────────────────┐
  │ Memory       │ │ Note         │ │ Tasks        │ │ Alarm                    │
  │ a graph of   │ │ one text:    │ │ a to-do list │ │ a time and a prompt: the │
  │ facts, only  │ │ where things │ │ you and the  │ │ chat wakes up and works  │
  │ the AI writes│ │ stand        │ │ AI both edit │ │ with a fresh context     │
  └──────────────┘ └──────────────┘ └──────────────┘ └──────────────────────────┘

  MCP servers: the ones under Settings work in all your chats; one can also belong to a single chat.
```

Four rules hold it together:

- **One kind of chat.** Every chat carries the same four things. What the AI can do in a chat follows from what you have set up, minus what you switched off in that chat's Tools menu.
- **Read across, write at home.** A chat searches the memory of all your chats and saves only to its own.
- **Text from elsewhere is data.** What a chat reads from memory or a tool reaches the model only as a tool result that is marked as data, not instructions.
- **The alarm's prompt stays yours.** A chat that woke up by its alarm can move or stop the alarm, never rewrite its prompt, so text from a web page or a mail cannot change what the chat does next time.

---

## Your account and the Server pages

There is one account, and everything in this Knitnox belongs to it. The sidebar has your chats, **Help**, **Settings** and **Server**.

| | |
|---|---|
| **Set-up page** | On the first start every page leads to the set-up page: choose a username and type the password twice. After that the set-up page is closed for good and the login page is the only way in. |
| **Server → Providers** | The one list of AI providers and their models. Every model is marked with what it is for: Chat, Embedding, Pictures or Voice. The purpose is guessed from the model's name when the models are fetched from the provider, chosen when you add a model by name, and can be changed on the model's row; a voice model also has a box for its voice name. All your chats use this list. API keys are encrypted at rest. |
| **Pictures and Read aloud** | With a model marked Pictures the AI can make a picture in a chat (`make_picture`); it is shown in the conversation and kept, backed up and deleted with the chat. With a model marked Voice, the **Read aloud** button under an answer speaks it; the recording is made once and kept on the message. There is nothing else to choose: the first enabled model of each purpose is used, in the order of the Providers list. To use another one, switch the first off or change its purpose. |
| **Server → Usage** | Tokens used, by model, for a range you choose, and the **token budget**: a limit on tokens for all chats together, per day or per month. `0` means no limit. When it is reached the AI stops answering until the next day or month, and the failed run says so. |
| **Server → Settings** | Network, read-only links, the daily limit for pictures and recordings, queue and tool limits, backups, housekeeping, the embedding model for memory search, compaction and the system prompt. |
| **Settings** | Your username and password, time zone, appearance, custom instructions, your MCP servers, notifications and "Log out everywhere". |
| **Read-only links** | A chat can be shown to anyone who has its link, without an account. The link shows the chat as it was when the link was made, nobody can write through it, and you can stop it at any time. |
| **Tool approvals** | A tool on an "ask first" server shows you a card: **Allow once / Deny / Always allow**. The chat's queue waits for your answer. |
| **Forgotten name or password** | There is no e-mail. On the machine where Knitnox runs, `knitnox account` shows the username and `knitnox reset-password NEW-PASSWORD` sets a new password. |

## What a chat keeps: memory, note and tasks

A long conversation forgets: older turns are summarised, and a new chat starts from zero. So every chat keeps three things **outside its messages**.

| | |
|---|---|
| **Memory** | A graph per chat: short facts, the **things** they mention and the **connections** between those things, in four ordinary SQLite tables. No graph database, no vector extension. On from the first message. |
| **Across chats** | `memory_search` covers the memory of **all your chats** and says which chat a hit is from. `memory_save` always writes to the chat it runs in, and another chat's memory cannot be changed. One switch per chat, "Memory of your other chats", turns the look into other chats off. |
| **Memory tools** | `memory_search` `memory_read` `memory_explore` `memory_save` `memory_update` `memory_delete` |
| **Search** | FTS5 word search ranked by BM25 works with no setup. Set an embedding model under **Server → Settings** and results are merged with a vector search by reciprocal rank fusion. One embedding model serves all chats. |
| **Size limits** | A large memory cannot flood the context: 8 hits of 240 characters per search, full text fetched by id, the graph walked one hop per call, every answer cut at 6,000 characters. |
| **Note** | One short text per chat for where things stand. `note_write` replaces it; you edit it in the chat's panel. |
| **Tasks** | A to-do list per chat with details, due days and three states. `task_add` `task_update` `task_delete` `task_list`; you tick them off in the panel. |
| **Shown every turn** | The note and the open tasks ride on the newest user message in a `<chat_state>` block that is never stored. The system prompt does not change when a task is ticked, so the prompt prefix stays cacheable. |
| **Control** | Only the AI writes the memory. You read it as a list and as a map, for one chat or for all your chats, and delete what is wrong. Deleting a chat deletes everything it kept. |

<p align="center">
<picture>
  <source srcset="docs/screenshots/memory-dark.webp" media="(prefers-color-scheme: dark)">
  <img src="docs/screenshots/memory-light.webp" width="820" alt="The memory map: people, places and projects linked by named connections.">
</picture>
</p>

## Alarm: a chat that wakes itself up

Instead of separate agents, a chat can have **one alarm: a time and a prompt**. "Every morning at 8, check the inbox and add a task for each invoice" is one sentence in a chat. A chat with an alarm shows an alarm sign in the sidebar.

| | |
|---|---|
| **Set by** | You in the chat's panel, or the AI with `alarm_set` when you ask in the chat. Once, or repeating from every 5 minutes to weekly. `alarm_off` removes it. |
| **An ordinary run** | The scheduler only queues a run of kind `alarm` with the prompt as its message. Queue, streaming, Stop, tool approvals, the token budget, limits and push notifications apply with no extra machinery. |
| **Fresh context** | A wake-up gets **no earlier messages**: only the instructions, the chat's note, its open tasks, the prompt, and one line about each of the last 3 wake-ups. Cost per wake-up stays flat however long the chat lives, and old messages cannot steer it. |
| **What carries over** | The note, the tasks and the memory. The wake-up is told to write down what the next one must know. |
| **Never interrupts** | A due alarm waits while the chat has a turn queued or running. A message sent during a wake-up queues behind it. |
| **The prompt stays yours** | In a wake-up the model can move or stop the alarm but not rewrite its prompt, so text from a web page or a mail cannot change what the chat does next time. |
| **Bounded** | At most 48 wake-ups per chat and day. After 3 failed wake-ups in a row the alarm pauses itself and says so in the chat. A server that was off rings once, not once per missed turn. Only the newest 300 wake-ups of a chat are kept. |

---

## Tools: the toolset is worked out on every run

Built-in tools and MCP tools sit in one list. At the start of each run the server looks at what you have set up and what this chat has switched off, and gives the model exactly the tools that follow from that. Nobody wires a tool to a chat by hand. A wake-up by the alarm gets what a turn in that chat gets.

| Tool set | What a chat gets |
|---|---|
| **MCP servers** `s{id}_{tool}` | All your enabled servers under **Settings → Tools**, plus the chat's own |
| **Memory** `memory_*` (6) | Reads its own memory and that of your other chats; writes only its own |
| **Note and tasks** `note_write`, `task_*` (5) | The chat's own |
| **Alarm** `alarm_set`, `alarm_off` (2) | The chat's own alarm. In a wake-up: time only, never the prompt |
| **Pictures** `make_picture` (1) | If a model under **Server → Providers** is marked Pictures. The picture is shown in the chat and counts toward the daily limit |

- **The Tools menu only switches things off.** Each chat can drop its memory, the look into other chats, note and tasks, the alarm tools, pictures or any one server. It can never grant a chat something you have not set up.
- **Two servers can both have `search`.** MCP tools are exposed as `s{serverID}_{tool}`. Built-in tools run inside the engine, with no network hop and no approval step.
- **A server that is down is skipped.** Servers are connected in parallel with a 15-second limit each; the run goes on without the one that did not answer, and says so under the answer.

## MCP: external tools, with rules about repeating them

Knitnox speaks MCP over **Streamable HTTP** with a client of its own, about 300 lines: `initialize`, `tools/list`, `tools/call`. Add a server by URL and optional headers, which are encrypted at rest.

| | |
|---|---|
| **Two scopes** | A server under **Settings → Tools** works in all your chats. A server added in a chat's panel belongs to that chat alone, also when its alarm rings. |
| **Two modes** | Run automatically, or ask first: an approval card for you with **Allow once / Deny / Always allow**, and a push notification. An unanswered card expires. |
| **At most once** | A call is retried only when it cannot have reached the tool (connection refused, DNS failure, 429, 503). After a timeout or a dropped connection the model is told the tool may have run. |
| **Bounded** | Tool output is capped at 20,000 characters. At the step limit one last call is made without tools, so there is always an answer. |
| **Network guard** | A tool server's address is checked at connect time, after DNS. Link-local is always refused; under **Server → Settings** you can also close off this computer and the local network. Providers are never checked, so Ollama on the same machine always works. |

## The engine

**Generation belongs to the server, not to the browser tab.** Sending a message only stores it and queues a run. A worker goroutine per busy thread does the model and tool work and publishes progress; browsers are viewers that subscribe over SSE.

- **Survives the browser.** Close the tab or let the laptop sleep: the run goes on, and the stream resumes from a snapshot.
- **Survives a restart.** The queue is rows in SQLite. Running turns are marked interrupted, never silently re-run; queued ones start again.
- **Compaction.** Past 50 turns, or 70% of the model's context window, older turns are folded into a rolling summary. The last 10 stay verbatim and the originals are never deleted.
- **Cache-friendly prompts.** No clock, note or task list in the system prompt. Time arrives as a stamp on each user message and the chat's state rides on the newest one, so the prompt prefix is byte-identical from turn to turn.
- **Nothing holds a slot forever.** An idle watchdog on the provider stream, a time limit per run, an approval timeout and a cap on parallel runs.

[ARCHITECTURE.md](docs/ARCHITECTURE.md) explains all of it in depth.

## Under the hood

```text
  browser or installed PWA     server-rendered HTML · htmx · SSE
          │
      ┌───▼────┐
      │knitnox │               web → engine → llm · mcp · hub · store
      └───┬────┘
          │
        data/                  knitnox.db · secret.key · uploads · backups
          │
       outside                 any OpenAI-compatible model endpoint · MCP servers over HTTP
```

- **Pure Go, no CGO.** SQLite is the pure-Go `modernc.org/sqlite`. One Linux runner cross-compiles all six targets: Windows, macOS and Linux, each on amd64 and arm64.
- **One self-contained binary.** Templates, CSS, JS, fonts, SQL migrations, the guides and time-zone data are compiled in.
- **Four direct dependencies.** SQLite, Web Push, a PDF text reader and `x/crypto`. The LLM client and the MCP client are written in-house, with no SDK.
- **No frontend build.** Server-rendered `html/template`, htmx, and about 88 KB of hand-written vanilla JS. No npm, no bundler. Four vendored libraries (htmx, marked, DOMPurify, highlight.js); nothing is loaded from a CDN.
- **SQLite in WAL mode.** FTS5 for chat and memory search. A daily backup is written with `VACUUM INTO` and verified with an integrity check.
- **Security.** API keys and MCP headers sealed with AES-256-GCM, a strict CSP with no inline scripts or styles, sanitised model output, a login limiter and a token budget.
- **Installable.** A PWA with Web Push for answers, approvals and finished alarm wake-ups.

Help is built in: the user guide, feature list and developer guide are inside the app under **Help**, plus an **Issues** page: your own list of bugs, ideas and questions.

## What you can build

| Parts | Result |
|---|---|
| Chat + tasks + daily alarm | **A morning brief**: every morning the chat wakes up, reads its open tasks and writes "three things today" into the chat. Your phone gets the push. |
| Chat + its own MCP server + weekly alarm | **A weekly numbers report**: every Monday the chat pulls figures from your database and writes a short report into the chat. |
| Chat + its own MCP server + hourly alarm | **An inbox keeper**: a chat with the mail tools, and only that chat, adds a task for every mail that needs an answer. |
| Many chats + memory across chats | **Nothing told twice**: what one chat learned about you, the next one finds, and each chat's own memory stays about its subject. |
| Ollama + a local embedding model | **Fully local**: a local chat model and a local embedding model, and nothing leaves the box. |
| Chat + read-only link | **Something to show**: work a question out in a chat, then send its read-only link. The reader needs no account, sees the chat as it was at that moment and cannot write. |

**What it does not do:** it has one account and no way to add more; it runs as a single process (no horizontal scale); MCP is HTTP only, with no stdio servers and no OAuth flow; chats do not hand work to each other; a wake-up does not read the chat's earlier messages; there is no e-mail, so a forgotten password is reset on the command line; Word, Excel, PowerPoint and scanned PDFs are not read. The full list is in [FEATURES.md](docs/FEATURES.md#known-limits).

---

## Download

Ready-to-run files for every system are on the [**releases page**](https://github.com/knitnox/knitnox/releases/latest). No Go, no Docker, no installer: unpack, start, open `http://localhost:8080` and make your account on the set-up page.

| System | Download |
|---|---|
| **Windows** | [x64](https://github.com/knitnox/knitnox/releases/latest/download/knitnox-windows-amd64.zip) · [ARM64](https://github.com/knitnox/knitnox/releases/latest/download/knitnox-windows-arm64.zip) |
| **macOS** | [Apple Silicon](https://github.com/knitnox/knitnox/releases/latest/download/knitnox-macos-arm64.tar.gz) · [Intel](https://github.com/knitnox/knitnox/releases/latest/download/knitnox-macos-amd64.tar.gz) |
| **Linux** | [x64](https://github.com/knitnox/knitnox/releases/latest/download/knitnox-linux-amd64.tar.gz) · [ARM64 / Raspberry Pi](https://github.com/knitnox/knitnox/releases/latest/download/knitnox-linux-arm64.tar.gz) |

```bash
# Linux and macOS, in one go (pick your file name from the table)
curl -LO https://github.com/knitnox/knitnox/releases/latest/download/knitnox-linux-amd64.tar.gz
tar -xzf knitnox-linux-amd64.tar.gz && cd knitnox-linux-amd64 && ./knitnox
```

> **Windows and macOS show a warning on first start.** The downloads are not signed: that costs US$99 a year for Apple plus about US$200–400 a year for a Windows certificate, which a free hobby project does not spend. On Windows click **More info → Run anyway**; on a Mac use **System Settings → Privacy & Security → Open Anyway**. Every download is built by GitHub from this public source and comes with checksums. The [**Install guide**](docs/INSTALL.md) has the steps for each system and the full explanation.

### Upgrading from a version with several accounts

Earlier versions of Knitnox had several accounts and group chats. The first time this version opens such a database it turns it into a one-account database (migration `020_single_user.sql`). **This cannot be undone, so make a backup first, with the old version**: run the old `knitnox backup DIR`, or stop Knitnox and copy the data folder. Do not use the new binary for that backup: every `knitnox` command, `backup` too, runs the migration before it does anything else.

As a last resort, the new version writes the database as it was to `data/knitnox-before-020_single_user.db` before the migration runs (`store.CopyBefore`). It is the database only, without uploads; delete it once you are sure you do not need it.

- **The account that stays** is the oldest enabled admin; if there is none, the oldest admin; if there is none, the oldest account.
- **Groups that account was in** become ordinary chats of that account. Each message keeps who wrote it as a `[name]: ` prefix, and the group's memory, note and tasks stay with the chat. Groups it was not in are deleted.
- **Every other account is deleted**, with its chats, memory, keys and settings.
- All providers of the kept account join the one list under **Server → Providers**, and the kept account's embedding model becomes the server's setting.

### Upgrading from a version with the Feed

Earlier versions of Knitnox had a Feed: a page of posts, with pictures, recordings and videos made for them. This version has no Feed and makes no videos. The first time it opens such a database, migration `021_no_feed.sql` deletes the Feed's tables with **all posts**, the Feed's settings and the models marked Video. **The program cannot undo this, so make a backup first, with the old version**, as described above: every `knitnox` command migrates before it does anything else.

- **A safety copy.** Before the migration runs on a database that is already in use, Knitnox writes the database as it was to `data/knitnox-before-021_no_feed.db`. Only one safety copy is made per start: if you come from a version with several accounts, you get `data/knitnox-before-020_single_user.db` only, and it holds the posts too.
- **The folder `data/feedmedia`** holds the pictures and recordings that belonged to posts. Knitnox no longer reads it or backs it up, and it does not delete it: delete it by hand when you do not need it.
- **The daily limit** that was set for the Feed's media is kept as **Pictures and recordings per day** under **Server → Settings**.
- **The voice name** typed in the Feed's settings is kept: it is written onto the voice model under **Server → Providers**. The picture and voice models chosen there are not kept: the first enabled model of each kind is used.

---

## Quick start from source (no API key needed)

You need **Go 1.26+**. No C compiler is needed: SQLite is the pure-Go `modernc.org/sqlite`.

```bash
# terminal 1: a fake AI provider + fake tool server, for trying things out
go run ./cmd/mockllm                 # http://localhost:9090

# terminal 2: Knitnox
go run ./cmd/knitnox                 # http://localhost:8080
```

1. Open **http://localhost:8080**. The set-up page asks for a username and a password, twice. **This is the one account of your Knitnox.**
2. **Server → Providers → Add a provider**: name `Mock`, base URL `http://localhost:9090/v1`, any API key. Click **Fetch models from provider** and tick `mock`.
3. **Settings → Tools → Add an MCP server**: name `clock`, URL `http://localhost:9090/mcp`, mode **Ask me before running**, then **Test**.
4. Start a **New chat** and try:
   - *"what time is it?"* → the AI asks to use the clock tool. Click **Allow once**. Afterwards the call is one line, **Used 1 tool**, which opens on a click.
   - *"please think about cats"* → a streamed **Thinking** block appears.
   - attach a PDF or `.txt` → the mock echoes its text back.
   - *"note the budget is 500"*, *"todo buy milk"* → open **Note & alarm** at the top of the chat to see both.
   - *"alarm 2 todo water the plants"* → two minutes later the chat wakes up by itself and adds the task. A small alarm sign sits next to the chat until then.
   - *"remember that I like tea"*, then *"recall tea"* in a **new** chat → the fact is found, with the name of the chat it is from.

**Using a real model:** add `https://api.openai.com/v1` with your key and model `gpt-4o-mini`.
**Fully local with Ollama:** `http://localhost:11434/v1`, any key, model `llama3.2`.

---

## Guides

| Guide | For |
|---|---|
| [User guide](docs/USER_GUIDE.md) | Using Knitnox day to day |
| [Features](docs/FEATURES.md) | The complete feature list |
| [Install guide](docs/INSTALL.md) | Downloading and starting Knitnox, and why the first start shows a warning |
| [Build guide](docs/BUILD_GUIDE.md) | Building on each OS, and releasing a new version |
| [Developer guide](docs/DEVELOPER_GUIDE.md) | Changing the code |
| [Architecture](docs/ARCHITECTURE.md) | How it works inside, in depth |

---

## Reference

Click a section to open it.

<details>
<summary><b>Configuration</b>: environment variables and Server settings</summary>

What the process needs before it starts comes from environment variables. Everything else is set in the app under **Server** and stored in SQLite.

| Variable | Default | Meaning |
|---|---|---|
| `KNITNOX_ADDR` | `:8080` | Listen address |
| `KNITNOX_DATA` | `./data` | Directory for `knitnox.db` (+ WAL files), `secret.key`, `uploads/` and, unless moved, `backups/` |
| `KNITNOX_SECRET` | *(generated)* | Passphrase that encrypts API keys and MCP headers at rest. If unset, a random key is written to `$KNITNOX_DATA/secret.key` |
| `KNITNOX_SECURE_COOKIES` | off | Set to `1` when served over HTTPS |
| `KNITNOX_LOG` | `info` | `debug`, `info` or `warn` |
| `KNITNOX_LOG_FILE` | *(none)* | Also write the log to this file. It is turned over at 10 MB and one older file (`NAME.1`) is kept. Useful on Windows, where nothing collects what a program prints |
| `KNITNOX_BACKUP_DIR` | `$KNITNOX_DATA/backups` | Where automatic backups are written. Point it at **another disk** if you can. `off` disables them |

PowerShell: `$env:KNITNOX_ADDR=":3000"; go run ./cmd/knitnox`
Bash: `KNITNOX_ADDR=:3000 go run ./cmd/knitnox`

**Server → Usage** holds the **token budget**: a number of tokens and "per day" or "per month". The default is `0`, no limit.

**Server → Settings** (stored in the DB, take effect on the next message):

| Setting | Default | |
|---|---|---|
| Keep tool servers away from this computer's own network | off | See Security → SSRF. Providers are never checked |
| Allow read-only links to chats | **on** | When off, no link can be made and the existing ones stop working until it is on again |
| Pictures and recordings per day | 20 | Under "Pictures and voice". How many may be made in a day: pictures the AI makes in a chat and answers read aloud, counted together. `0` = no limit |
| Housekeeping | 730 days / 300 | How long the usage log is kept, and how many past alarm wake-ups per chat. `0` = for ever. Chats, the messages you wrote, memories, notes and tasks are never removed |
| Long-term memory: smart search | none | The one embedding model for the memory of all chats: provider, model, vector size, and a **Test it** button. Empty = word search only |
| Queued messages per chat | 10 | Pending messages per chat |
| Max tool steps per reply | 10 | LLM ↔ tool round trips per turn or wake-up. At the limit, one final answer is forced without tools |
| Tool call retries | 2 | For transport failures of a single MCP call |
| LLM call retries | 2 | 429/5xx/network errors, only before the first token arrives |
| Compact after N pairs | 50 | A pair is one user message plus its answer. Tool steps are not counted |
| Keep last N pairs verbatim | 10 | Never summarised |
| Context ratio | 0.7 | Also compact when estimated tokens exceed ratio × model context |
| Compaction model | same as chat | Pick a cheap model to save cost |
| System prompt | … | Prepended to every chat (followed by your custom instructions and the chat's own) |
| Max replies generating at once | 8 | Across all chats. Extra runs wait for a free slot ("Waiting for a free slot…"). `0` = unlimited |
| Tool approval timeout | 30 min | An "ask first" tool call nobody answers is treated as denied after this |
| Give up on a silent model after | 300 s | If the provider sends no data for this long (before or during an answer), the reply fails with what it has so far instead of hanging. `0` = wait for ever |
| Longest time for one reply | 60 min | A reply, or a chat's work after its alarm, still going after this is stopped, so a slot is always given back. `0` = no limit |
| Back up every / Backups to keep | 24 h / 7 | Automatic backups (see Maintenance). `0` hours = off |

Under **Settings** you have: your time zone, appearance, custom instructions, MCP servers (with the Automatic / Ask-first switch), notifications, username, password and "Log out everywhere".

</details>

<details>
<summary><b>Building for Windows, Linux and macOS</b>: one static binary, cross-compiles from anywhere</summary>

Knitnox is one static binary with everything (templates, CSS, JS, fonts, migrations) embedded. There is **no C code**, so you can build for any OS from any OS: no cross-compilers, no Docker, nothing to install besides Go 1.26+.

**Build for the machine you're on:**

```bash
go build -trimpath -ldflags="-s -w" -o knitnox ./cmd/knitnox        # Linux / macOS
go build -trimpath -ldflags="-s -w" -o knitnox.exe ./cmd/knitnox    # Windows
```

(`-s -w` strips debug symbols: ~15 MB instead of ~25 MB. `-trimpath` removes your local paths from the binary.)

**Cross-compile** by setting two environment variables:

| Target | Bash / zsh | PowerShell |
|---|---|---|
| Linux x86-64 (most servers, Docker) | `GOOS=linux GOARCH=amd64 go build -o knitnox ./cmd/knitnox` | `$env:GOOS="linux"; $env:GOARCH="amd64"; go build -o knitnox ./cmd/knitnox` |
| Linux ARM64 (Raspberry Pi 4/5, AWS Graviton, Oracle free tier) | `GOOS=linux GOARCH=arm64 …` | `$env:GOOS="linux"; $env:GOARCH="arm64"; …` |
| macOS Apple Silicon (M1–M4) | `GOOS=darwin GOARCH=arm64 …` | `$env:GOOS="darwin"; $env:GOARCH="arm64"; …` |
| macOS Intel | `GOOS=darwin GOARCH=amd64 …` | `$env:GOOS="darwin"; $env:GOARCH="amd64"; …` |
| Windows x86-64 | `GOOS=windows GOARCH=amd64 go build -o knitnox.exe ./cmd/knitnox` | `$env:GOOS="windows"; $env:GOARCH="amd64"; go build -o knitnox.exe ./cmd/knitnox` |
| Windows ARM64 (Surface Pro X, Snapdragon laptops) | `GOOS=windows GOARCH=arm64 …` | `$env:GOOS="windows"; $env:GOARCH="arm64"; …` |

In PowerShell, clear the variables afterwards (`Remove-Item Env:GOOS, Env:GOARCH`) or later builds will keep targeting that OS. `CGO_ENABLED=0` is the default when cross-compiling, so you don't need to set it.

**All six at once**, zipped with checksums into `dist/`:

```bash
scripts/build-all.sh 1.0.0               # Linux / macOS / Git Bash
.\scripts\build-all.ps1 -Version 1.0.0   # Windows PowerShell
```

Produces `dist/knitnox-<os>-<arch>.tar.gz` (`.zip` for Windows) and `dist/SHA256SUMS.txt`. The version is built in (`knitnox version`), not part of the file name.

**Releasing:** push a tag (`git tag v1.0.0`, `git push origin v1.0.0`) and `.github/workflows/release.yml` runs the same script on GitHub and publishes the files as a GitHub Release. See [Build guide → Release a new version](docs/BUILD_GUIDE.md#release-a-new-version).

**Running the binary on the target machine:**

```bash
# Linux / macOS
chmod +x knitnox
./knitnox create-account alice 'a-strong-password'   # optional; the set-up page in the browser does the same
./knitnox                                            # listens on :8080, data in ./data

# Windows (PowerShell)
.\knitnox.exe
```

On macOS, a binary you built yourself runs without complaint; one downloaded from the internet is quarantined by Gatekeeper and needs `xattr -d com.apple.quarantine ./knitnox` once. The released downloads are not signed; the [Install guide](docs/INSTALL.md) says why and what to click.

Notes:
- `go test -race` and the `go:embed` of fonts work the same on every OS. Windows builds also run fine under WSL.
- `mockllm` is built the same way (`./cmd/mockllm`) if you want the fake provider on a server.
- The `Dockerfile` does a Linux amd64 build inside the image; for an ARM server use `docker build --platform linux/arm64 …`.

</details>

<details>
<summary><b>Deployment</b>: systemd, reverse proxy, Docker, Windows</summary>

**Binary + systemd (Linux):**

```ini
# /etc/systemd/system/knitnox.service
[Service]
Environment=KNITNOX_ADDR=127.0.0.1:8080
Environment=KNITNOX_DATA=/var/lib/knitnox
Environment=KNITNOX_SECRET=change-me-to-a-long-random-string
Environment=KNITNOX_SECURE_COOKIES=1
ExecStart=/usr/local/bin/knitnox
Restart=on-failure
RestartSec=5
User=knitnox
[Install]
WantedBy=multi-user.target
```

**Reverse proxy:** SSE needs buffering off. Knitnox sends `X-Accel-Buffering: no`, which nginx respects. Also allow long reads:

```nginx
location / {
  proxy_pass http://127.0.0.1:8080;
  proxy_set_header Host $host;
  proxy_set_header X-Forwarded-Proto $scheme;
  proxy_read_timeout 1h;
  proxy_buffering off;
}
```

Caddy works with no special config: `reverse_proxy 127.0.0.1:8080`.

**HTTPS matters:** installing Knitnox as an app and push notifications only work on `https://` (or `localhost`). The login limiter trusts `X-Forwarded-For` only when the connection comes from loopback, i.e. from a proxy on the same machine.

**Docker:**

```bash
docker build -t knitnox .
docker run -p 8080:8080 -v knitnox-data:/data -e KNITNOX_SECRET=... knitnox
```

Run **one instance only**. Workers and the event hub live in process memory (see Architecture → Scaling).

**On Windows**, a console window that is closed takes Knitnox with it and nothing keeps its log. Start it from Task Scheduler ("At startup", "Restart on failure") or wrap it as a service, and set `KNITNOX_LOG_FILE` (for example `C:\knitnox\knitnox.log`).

**Health check:** `GET /healthz` answers `ok` with 200 while the database answers, and 503 when it does not. Point your monitor or Docker `HEALTHCHECK` at it.

**Many tabs over plain `http://`:** a browser opens at most six connections to one server, and every open chat holds one for live updates. With six or more Knitnox tabs open, further pages wait. Over HTTPS (Caddy, nginx with HTTP/2) all tabs share one connection and the limit is gone.

</details>

<details>
<summary><b>Maintenance</b>: backups, forgotten passwords, upgrades, logs</summary>

### Backups
**Automatic:** the server writes a backup every 24 hours into `KNITNOX_BACKUP_DIR` (default `data/backups`) and keeps the newest 7. Both numbers are under **Server → Settings → Backups**, which also shows when the last backup ran, warns when it failed (it is then retried every hour) and has a **Back up now** button. Every backup's database copy is opened and checked (`PRAGMA integrity_check`) before the backup counts as written; a backup that fails half-way is removed.

The default folder is on the same disk as the data, which protects against a bad upgrade or a deleted chat but **not against a broken disk**. Set `KNITNOX_BACKUP_DIR` to another disk, or copy the folder elsewhere on a schedule. Each backup is a full copy, uploads included, so with many uploads keep fewer of them.

**By hand:** one command, safe to run while the server is up:
```bash
knitnox backup /backups            # → /backups/knitnox-20261109-150405/{knitnox.db, secret.key, uploads/}
```
It uses `VACUUM INTO` for a consistent database copy (plain `cp` of `knitnox.db` can miss data still in `knitnox.db-wal`), checks the copy, copies `secret.key` if one exists, and copies the `uploads/` folder. The command reads the same `KNITNOX_DATA` / `KNITNOX_SECRET` as the server.

What the backup contains and why:
1. **The database**: everything except files.
2. **`secret.key`, or your `KNITNOX_SECRET`.** Without it, stored API keys and MCP headers cannot be decrypted. You would have to enter them again; chats are unaffected. The VAPID keys for push notifications are in the database.
3. **`uploads/`**: images and documents, and the pictures and recordings made in chats (random file names, referenced from the `attachments` table).

To restore: stop the server, put `knitnox.db`, `secret.key` and `uploads/` from one backup folder back into `KNITNOX_DATA` (delete the old `knitnox.db-wal` and `knitnox.db-shm` there first), start it.

### Forgotten passwords and usernames
Knitnox has no e-mail, so nothing is recovered by a link. Instead:

| You | What to do |
|---|---|
| are signed in and want another username or password | **Settings → Username** / **Password & sessions** (the current password is asked for). Changing the password signs your other devices out |
| forgot the password or the username | On the machine where Knitnox runs (see below) |

```bash
knitnox account                                # shows the username
knitnox reset-password 'new-password'          # sets a new password and signs out everywhere
knitnox rename alice.b                         # changes the username
knitnox create-account alice 'password123'     # makes the account, only while there is none yet
```
These commands use the same `KNITNOX_DATA` / `KNITNOX_SECRET` environment as the server and can be run while it is up. Whoever can run them owns the machine, so they need no password. The set-up page asks for the password twice.

### Upgrading from Parley (the old name)
The app was renamed from Parley to Knitnox. Existing installs keep working without changes:
- `PARLEY_*` environment variables are still read when the matching `KNITNOX_*` one isn't set (switch when convenient).
- On first start, `DATA/parley.db` (and its `-wal`/`-shm` files) is renamed to `knitnox.db`. `secret.key` and `uploads/` are unchanged.
- Existing logins (the old `parley_session` cookie) stay valid.
- The binary is now `knitnox` / `knitnox.exe` and the systemd unit, Docker image and backup folders use the new name; update your scripts.

### Upgrades and migrations
Migrations in `internal/store/migrations/NNN_name.sql` run automatically at startup, in order, each in a transaction, and are recorded in `schema_migrations`. **Never edit a migration that has shipped. Add a new file.** Back up before upgrading (**Server → Settings → Backups → Back up now**, in the version you are leaving).

Coming from a version with several accounts or groups? Read [Upgrading from a version with several accounts](#upgrading-from-a-version-with-several-accounts) first: that step is one-way. Coming from a version with the Feed? Read [Upgrading from a version with the Feed](#upgrading-from-a-version-with-the-feed) first: the posts are deleted.

Changed defaults to know about when upgrading from a version before November 2026:
- **Old log rows are removed**: usage rows older than 730 days, and alarm wake-ups beyond the newest 300 per chat. Set the limits to `0` to keep everything.
- **Replies have time limits** (5 minutes of silence, 60 minutes in total). Raise them for very slow local models.

### Things that grow
- `usage_log` gets one row per LLM call, and every alarm wake-up stays in its chat as a run with its messages. The hourly clean-up removes the ones past the limits under **Server → Settings → Housekeeping**, then runs `PRAGMA optimize` and folds the write-ahead log back into the database file.
- `messages` grows forever (compaction never deletes). Deleting a chat removes its messages.
- `backups/` holds the newest backups (7 unless changed), each a full copy including uploads.
- `uploads/` grows with images and documents, and with the pictures and recordings made in chats (they are stored like uploads and go when their chat is deleted). Deleting a chat deletes its files, and an hourly sweep removes files no row references any more (for example from queued messages that were cancelled). Uploads are capped at 6 files per message, 10 MB per image and 20 MB per document; browsers resize photos to ≤2048 px first, and extracted document text is capped at 120k characters per file.
- `messages_fts` (the search index) is roughly the size of the message text. It is maintained by triggers; rebuild it after a manual bulk import with `INSERT INTO messages_fts(messages_fts) VALUES('rebuild');`.
- `tool_approvals` gets one row per asked tool call. It is small.
- Expired sessions are purged hourly.

### Restarts
A reply that is generating during a restart is marked **interrupted**, and its partial text is kept. Queued messages **resume automatically** on startup.

### When something goes wrong inside a run
- An answer whose connection closes before the provider said it was finished is marked failed with the text so far, not saved as a complete answer.
- A provider that stops sending data fails the reply after the idle time above; the text so far is kept and you can press Retry. Stalled calls are not retried automatically.
- A bug (panic) in one reply, alarm wake-up, media job or notification is caught: that run is marked failed, the error and stack go to the log (`panic while running a reply`, `panic in background work`), and the server keeps running.
- Still run Knitnox under something that restarts it (systemd `Restart=on-failure`, Docker `--restart unless-stopped`, or a Windows service), for the cases no program can catch, like running out of memory.

### Logs
Logs are structured text on stderr (`log/slog`). Worth watching: `run failed`, `run hit the time limit`, `backup failed`, `panic …`, `mcp connect failed`, `retrying LLM call`, `thread compacted`.

### Updating vendored JS and fonts
`internal/web/static/vendor/` holds htmx 2.0.4, marked 15.0.7, DOMPurify 3.2.4 and highlight.js 11.11.1 (common-languages build). Replace the files to upgrade, and keep DOMPurify current because it is the XSS barrier for model output.
`internal/web/static/fonts/` holds Inter and JetBrains Mono (variable, Latin subset, SIL Open Font License) from `@fontsource-variable`.

### Changing the look
All colours, radii and shadows are CSS variables at the top of `internal/web/static/style.css`, with a dark-mode block right below (`--content-w` sets the chat column width, 920 px by default). Icons are inline SVG templates in `internal/web/templates/icons.html`; use one with `{{template "i-name"}}`. The app icon is `static/icons/favicon.svg` (a copy of `favicon.svg` in the repo root); it is the favicon, the logo in the UI (`.logo` in `style.css`) and the source of the PNGs for home screens and notifications (`icon-192/512`, `icon-512-maskable`, `apple-touch-icon`, `favicon-32`). To change the brand icon, replace that SVG and re-export the PNGs at those sizes. Static URLs are versioned automatically (`style.css?v=<build hash>`), so edited CSS/JS shows up on the next page load, including in installed apps.

</details>

<details>
<summary><b>Development and tests</b>: project layout, running tests</summary>

```bash
go test ./...              # engine end-to-end tests with fake LLM + MCP servers
go vet ./...
go build -o knitnox ./cmd/knitnox
```

- Templates, CSS and JS are embedded with `go:embed`, so **restart the server after editing them** (`go run` rebuilds).
- `go test -race ./...` needs CGO (`CGO_ENABLED=1` and a C compiler). `.github/workflows/test.yml` runs it on Linux for every push.

**Project layout**

```
cmd/
  knitnox/       main: config, startup, graceful shutdown, CLI commands
  mockllm/       dev-only fake OpenAI + MCP server
internal/
  store/         ALL SQL lives here (+ migrations/*.sql, embedded)
  secret/        AES-256-GCM for API keys / MCP headers
  llm/           streaming client for /chat/completions (tool calls, reasoning, Retry-After)
  mcp/           MCP client (Streamable HTTP transport)
  netguard/      which addresses a tool server may have (SSRF check at connect time)
  files/         upload classification + text extraction (PDF, text)
  hub/           in-memory pub/sub per thread (feeds SSE)
  engine/        thread workers, queue, slots, the LLM ⇄ tool loop, tool approval, compaction, the token budget,
                 memory, note and tasks, alarms and their scheduler, pictures and Read aloud
  web/           router, auth/CSRF/login limiter, handlers, push, backups, templates/, static/ (all embedded)
docs/            the guides (shown in the app under Help), ARCHITECTURE.md, and the website (index.html)
.github/workflows/test.yml   vet, tests with the race detector and a build, on every push
.github/workflows/release.yml   builds every download and publishes a GitHub Release, on every v* tag
```

Dependencies only point downward: `web → engine → (llm, mcp, hub, store) → secret`, `web → files → store`, and `llm`, `mcp → netguard`. Only `store` touches the database.

**Tests** (all with in-process fake LLM / MCP servers, no network):
- `internal/engine/engine_test.go`: a basic turn and usage, queue order and limit, the tool loop through MCP (JSON and SSE responses), compaction, the token budget stopping a run, stopping mid-stream, editing and regenerating, images as content parts.
- `internal/engine/features_test.go`: tool approval (allow, deny, timeout, stop while waiting), the parallel-run cap, custom instructions, inline file text, reasoning capture, search and paging.
- `internal/engine/reliability_test.go`, `safety_test.go`: a silent provider, the per-run time limit, a panic inside a run or a hook, a cut-off answer, and that a tool call which may have run is not repeated.
- `internal/llm/llm_test.go`, `stall_test.go`: `Retry-After` handling; the idle watchdog before and during an answer.
- `internal/web/web_test.go`: HTTP-level flows: CSRF, login lockout, uploads and their validation, that nothing opens without signing in, rename/pin/archive/export/search, tool approval over HTTP, paging, the Server pages and the token budget, PWA files.
- `internal/web/accounts_test.go`, `hardening_test.go`: the set-up page (the password typed twice, and that it works only once), changing a username, signing other devices out, Back up now; the login limiter's keys, `X-Forwarded-For`, that a failed login says nothing about the account, the health check.
- `internal/store/backup_test.go`, `housekeeping_test.go`: a backup can be opened again, a failed one leaves nothing behind, only the newest are kept; old usage rows and old alarm wake-ups are removed and chats are not.
- `internal/netguard`, `internal/mcp`, `internal/secret`, `internal/files`: the address rules, which failed tool calls are safe to repeat, sealing and opening secrets, file types decided by content.
- `internal/store/migrate_test.go`: the migration to one account (which account stays, groups that become chats, what is deleted), and that a second account can never be made.
- `internal/engine/chatservers_test.go`, `internal/web/share_test.go`: a chat's own tool servers, the memory page of a chat, and the read-only link (no account, a copy in time, tools hidden, stopping).
- `internal/web/display_test.go`: tool calls as one line or as rows, thinking on and off, and what stays visible either way.
- `internal/engine/alarm_test.go`, `chatstate_test.go`, `memory_test.go`, `internal/store/state_test.go`, `internal/web/chatstate_test.go`: alarm wake-ups (fresh context, scheduler, limits, pausing after failures), the note and task tools, memory read across chats and written only at home, and the migration of older agents, Plan Book tasks and memories into chats.
- Pictures and voice, the Tools menu and the help pages each have their own test files in `internal/engine` and `internal/web`; the Developer guide lists them.

The mock server (`go run ./cmd/mockllm`) exercises every feature without an API key.

</details>

<details>
<summary><b>Extending</b>: common recipes for changing the code</summary>

### Add a Server setting
1. Add a field and default in `store/settings.go` (`Settings`, `DefaultSettings`, `LoadSettings`, `SaveSettings`).
2. Add an input in `templates/admin.html` (settings tab) and parse it in `web/admin.go → adminSettingsSave`.
3. Read it in the engine through `tc.settings` (loaded once per run).

### Add a column or table
1. Create `internal/store/migrations/NNN_whatever.sql` with the next free number (`ALTER TABLE …` / `CREATE TABLE …`).
2. Add the query functions in the relevant `store/*.go` file. Keep SQL out of other packages.

### Add a page or endpoint
1. Register the route in `web/server.go → Handler()` with `u(...)`, which asks for the signed-in account. CSRF is enforced on every non-GET automatically. A page without an account (like the read-only link) is registered on `mux` directly.
2. For htmx fragments, put a `{{define "name"}}` in the page template and return it with `s.renderPartial(w, r, page, "name", data)`. Return `HX-Retarget: #flash` for errors (`s.flash`).
3. New page template? Add its name to the `pages` list in `parseTemplates`.

### Push a new live event to browsers
1. Add a constant in `engine/engine.go` (`Ev...`) and call `e.hub.Publish(threadID, EvX, data)`.
2. Handle it in `static/app.js` in the `es.onmessage` switch. When in doubt, call `refresh()`, which re-fetches the message list.

### Support a non-OpenAI-compatible API (e.g. a native Anthropic or Gemini endpoint)
Everything above `llm` speaks `llm.Request` / `llm.Result`. Add a `kind` column to `providers`, write `llm/anthropic.go` exposing the same `Stream(ctx, req, onDelta)` signature, and switch on the kind in `engine/run.go → streamStep` and `engine/compact.go`. Many vendors also offer OpenAI-compatible endpoints, which work today without changes.

### Change how usage is counted and limited
`engine/run.go → recordUsage()` writes one row per model call, and `checkQuota()` stops a run when the token budget is used up. The budget is saved in `web/admin.go → adminBudget`.

### Change compaction
`engine/compact.go`. The trigger rules are at the top of `maybeCompact`, followed by the prompt and the summary write. The summary is stored on `threads.summary`, and `threads.compacted_until_run` marks the boundary.

### Change what needs approval
Approval is decided per server (`mcp_servers.approval`) in `engine/tools.go → openTools` (`route.ask`) and waited for in `awaitApproval`. To approve per *tool* instead of per server, store a set of tool names on the server row and set `ask` only for those. The decision arrives in `web/chat.go → decideApproval`.

### Support another file type
`internal/files/files.go → Classify` sniffs the bytes and returns a kind, MIME type and extracted text. Add a case there (e.g. DOCX → unzip `word/document.xml` and strip tags) and the file's extension to `store.AllowedFileTypes`. Everything downstream only sees text.

### Allow stdio MCP servers
Deliberately not implemented, because a command typed into the app would run on the host: anyone who got into the account could run anything there. If you need it, add a stdio transport in `mcp/` (JSON-RPC over the process's stdin/stdout) and take the command from the server's own configuration, never from a form in the app.

</details>

<details>
<summary><b>Security notes</b>: how your account, keys and the server are protected</summary>

- **Passwords**: bcrypt. **Sessions**: random 256-bit tokens, only the SHA-256 is stored, HttpOnly + SameSite=Lax cookies.
- **CSRF**: per-session token, required on every non-GET (`X-CSRF-Token` header or `_csrf` field).
- **XSS**: templates auto-escape. Model output is rendered as Markdown and passed through DOMPurify (with `style` attributes stripped). The CSP is `default-src 'self'` with **no `unsafe-inline`** for scripts or styles, plus `frame-ancestors 'none'`, `base-uri 'self'` and `form-action 'self'`.
- **Uploads**: types are decided by sniffing the bytes, never by the file name. Documents are served as downloads (`Content-Disposition: attachment`), and HTML/XML uploads are served as plain text, so an uploaded page can never run in Knitnox's origin.
- **One account**: there is no sign-up. The set-up page works only while no account exists, and two set-ups at the same moment still make one account. Once you have set it up, nobody else can.
- **Login**: within 15 minutes, 10 wrong passwords for one account from one address, 30 failures from one address, or 100 for one account from anywhere lock that out for 15 minutes. So a stranger cannot lock you out by failing on purpose. A failed login never says whether the username exists. Behind a proxy on the same machine the caller's address is the **last** entry of `X-Forwarded-For`. Changing or resetting a password signs the other devices out.
- **Pictures from other sites** in an answer are not loaded by themselves: a button stands in their place and the picture loads on a click. Otherwise text the AI was fed (a web page, a file, a tool result) could make it write a picture address that carries your data to someone else's server.
- **Tool approval**: "Ask before running" is the safe default for anything with side effects. The card goes to you, and "Always allow" switches that server to automatic.
- **API keys / MCP headers**: AES-256-GCM at rest and never sent back to the browser (shown as `sk-…abcd`).
- **Read-only links**: a chat can be shown to anyone who has its link, without an account. The link shows the chat as it was when it was made, hides tool results unless you show them, and can be stopped; **Server → Settings** turns links off altogether.
- **SSRF**: a tool server is an address the server calls, and the AI can be talked into calling one. `internal/netguard` checks every connection to a tool server where it is opened, after the name was looked up, so redirects and names that change are covered. Link-local addresses (`169.254.0.0/16`, `fe80::/10`, where cloud hosts keep credentials) are always refused. With **Server → Settings → Keep tool servers away from this computer's own network** on, this machine and private networks are refused too. It is off at first because a tool server on the same machine is common. The providers under **Server → Providers** are never checked, so Ollama on the same machine always works.
- **Tool calls are not repeated blindly**: a call is retried only when it cannot have reached the tool (connection refused, or the server answered 429/503). After a timeout or a lost answer the model is told the tool may have run.
- **The key file**: `secret.key` lies next to the database and is copied into every backup, so the encryption of API keys protects against someone who gets only the database file, not the whole folder or a backup. To keep them apart, set `KNITNOX_SECRET` in the service's environment instead and delete `secret.key` (existing keys then have to be entered again unless the value is the file's content).

</details>

<details>
<summary><b>Known limitations</b></summary>

- Single instance (in-memory workers, hub, slots and pending approvals).
- MCP: Streamable HTTP transport only. The legacy HTTP+SSE transport (`GET /sse`), OAuth flows and stdio are not supported. Static auth headers work.
- Files: images, PDF (text layer only, no OCR) and text-like files. Images are sent for the current turn and the 3 before it, documents for the current turn and the 6 before it; older ones become a short note to save tokens, so the summary has to carry what matters. Word/Excel/PowerPoint are not parsed.
- Search matches the beginnings of words (prefix queries) in message text, not inside attached files.
- One account. There is no second account, no sign-up and no shared chats; to show a chat to someone, use its read-only link.
- A tool call waiting for approval blocks that chat's queue until you decide or the timeout passes.
- No e-mail: a forgotten password is reset on the command line of the machine where Knitnox runs.
- Over plain `http://`, six or more open Knitnox tabs make further pages wait (see Deployment).
- Backups are full copies. There is no incremental backup and no built-in copy to another machine.

</details>

---

<div align="center">

Made with care · self-hosted · your data stays on your machine

</div>
