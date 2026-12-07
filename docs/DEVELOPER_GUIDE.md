# Developer guide

How to run Knitnox on your machine, find your way around the code, and change it safely. For the deeper "why", read `docs/ARCHITECTURE.md` in the repository.

## Run it in two minutes

You need **Go 1.26 or newer**. Nothing else: no Node, no C compiler, no database server.

```bash
# terminal 1: a fake AI provider and a fake MCP server, so you need no API key
go run ./cmd/mockllm          # http://localhost:9090

# terminal 2: Knitnox
go run ./cmd/knitnox          # http://localhost:8080
```

1. Open `http://localhost:8080`. A new Knitnox shows the set-up page: choose a username and type a password twice. **This is the one account.** After that the set-up page is closed, and you sign in with that account.
2. Go to **Server → Providers → Add a provider**. Base URL `http://localhost:9090/v1`, any key, model `mock`.
3. Go to **Settings → Tools** and add the MCP server `http://localhost:9090/mcp`.
4. Send a message. Try "what time is it?" to see a tool being used: a line "Used 1 tool" appears, which opens on a click. To see every call as its own row, turn on **Settings → Appearance → Show tool details**.
5. To try what a chat keeps: send "note the budget is 500", "todo buy milk" and "tasks", then click **Note & alarm** at the top of the chat. Send "alarm 2 todo water the plants": two minutes later the chat wakes up by itself and adds the task. **Ring now** in the panel does it at once.
   To try the Feed: open **Feed**, the settings button, **Let the AI post**, then send "post the weekly numbers are in" or "draw how a report gets made".
   For pictures, voice and video add the models `mock-image`, `mock-voice` and `mock-video` to the mock provider (their kind is guessed from the name), then send "picture a loaf of bread", "say good morning" or "film a bakery counter". With `mock-image` in place, "paint a red bicycle" makes a picture inside the chat, and with `mock-voice` every answer gets a speaker button.
6. To try memory: send "remember that I like tea" in one chat, then "recall tea" in another chat: the answer names the chat the fact is from. The chat's **⋯** menu → **Memory of this chat** shows what it keeps. For smart search, set the embedding model `mock-embed` under **Server → Settings → Long-term memory: smart search**.

Data lives in `./data` (the database, the secret key, uploads, feed media and automatic backups). Delete that folder to start clean.

## The one idea to understand

> **The server owns the work, not the browser.**

Sending a message only stores it and puts it in a queue. A worker on the server does the AI call and publishes progress. Browsers just watch. Background answers, the queue and alarms all follow from this: an alarm that rings is just one more run put in the chat's queue, by the scheduler instead of by you.

```
browser ──POST message──► store (run = pending) ──► worker for that chat
                                                      │  LLM ⇄ tools loop
browser ◄──── live events (SSE) ◄──── hub ◄───────────┘
```

## Where things live

```
cmd/knitnox/     start-up, configuration, CLI commands
cmd/mockllm/     fake AI + MCP server for development
internal/
  store/         every SQL statement, and migrations/*.sql
  engine/        workers, queue, the LLM ⇄ tool loop, built-in tools, compaction, the alarm scheduler
  llm/           streaming client for /chat/completions
  mcp/           MCP client (HTTP)
  hub/           in-memory live events per chat
  netguard/      which addresses a tool server may have
  files/         upload checks and text extraction
  secret/        encryption for stored keys
  web/           routes, handlers, templates/, static/
docs/            these guides (shown in the app under Help)
```

Dependencies point one way: `web → engine → (llm, mcp, hub, store) → secret`, with `llm` and `mcp` using `netguard`.

## "I want to change…" lookup

| I want to change… | Look here |
|---|---|
| A page's HTML | `internal/web/templates/` |
| Colours, spacing, dark mode | The variables at the top of `internal/web/static/style.css`. Use the tokens (`--accent`, `--bg`, `--danger-soft`…), never a raw colour. The dark values exist twice; change both |
| An accent colour choice | `style.css` (`data-accent` rules and `.sw-…` swatch), `accents` in `web/server.go`, the list in `templates/settings.html` |
| What `Ctrl+K` offers | `templates/partials.html → palette` |
| Browser behaviour | `internal/web/static/app.js` |
| A URL | `internal/web/server.go → Handler()`. Routes registered with `u(...)` need the signed-in account; there is no other level |
| The set-up page of a new Knitnox, signing in, the session and CSRF check | `web/auth.go` (`setupPage`, `setup`, `login`, `requireUser`), `templates/auth.html`, `store/housekeeping.go → CreateOwner` |
| What the AI is told | `engine/run.go → SystemPrompt` (a turn you sent), `engine/alarm.go → AlarmSystemPrompt` (a wake-up by the chat's alarm) |
| The date and time the AI is told | `engine/clock.go` (a time stamp on each user message; nothing in the system prompt, to keep prompt caching working) |
| The LLM ⇄ tool loop | `engine/run.go → execute` |
| Which tools a run gets | `engine/tools.go → openTools` |
| What you see of tool calls and thinking (Settings → Appearance) | `web/chat.go → viewMessages` and `toolSteps`, the `message` template, `web/auth.go → saveDisplay`, `users.show_thinking / show_tools` (`migrations/016_display.sql`) |
| A chat's panel (note, tasks, alarm, read-only link, settings, its own tool servers) | `web/chatstate.go`, `web/chat.go → panelData`, the `panel` template in `templates/chat.html`; `web/share.go` for the chat's own tool servers |
| The chat list in the sidebar (Pinned, by date, Archived) | `store/threads.go` (`threads.pinned`, `threads.archived`, `SetThreadFlag`), `web/server.go → groupThreads`, `templates/partials.html` |
| Whose memory is meant (one chat's, or all chats together for reading) | `store/memory.go → MemOwner`, `ThreadMemory`, `AllChats` |
| A chat's note and tasks: tables, the AI's tools, what the AI is shown each turn | `store/state.go`, `engine/chatstate.go` (`addStateTools`, `chatState`: the `<chat_state>` block on the newest user message), `migrations/019_chat_units.sql` |
| A chat's alarm: the table, the AI's tools, ringing, the context of a wake-up | `store/state.go` (`Alarm`, `DueAlarms`, `EnqueueAlarmRun`), `engine/alarm.go` (`addAlarmTools`, `RunDueAlarms`, `RingNow`, `buildAlarmContext`) |
| What the pages do when a note, task or alarm changes | `engine.EvState`, `refreshState` in `static/app.js`, `GET /t/{id}/chips` |
| The read-only link of a chat and the page it opens | `web/share.go → shareSave`, `sharedPage`; `store/shares.go`; `templates/shared.html` |
| The Tools menu next to Attach (per-chat switches) | `web/tools.go`, `store/threadtools.go`, the `tools-body` template in `templates/chat.html`, `migrations/013_thread_tools.sql` |
| Which picture, voice or video model is used when none was chosen | `store/feedmedia.go → FeedMediaModel` |
| Providers and their models (Server → Providers) | `web/settings.go`, `store/providers.go`, the `providers` template in `templates/partials.html` |
| What is counted as usage, and the token budget (Server → Usage) | `engine/run.go → recordUsage`, `checkQuota`; `store/usage.go`; `web/admin.go → adminUsage`, `adminBudget` |
| Summarising long chats | `engine/compact.go` |
| Feed: tables and queries | `store/feed.go`, `migrations/010_feed.sql` |
| Feed: the tools for the AI, and the daily limit of a chat that works by its alarm | `engine/feed.go` |
| The Feed page, charts, live updates | `web/feed.go`, `templates/feed.html`, the Feed part of `static/app.js` |
| Feed settings, model choices, serving media | `web/feedmedia.go` |
| Making pictures, voice and video; the picture check | `engine/feedmedia.go`, `llm/media.go`, `store/feedmedia.go`, `migrations/011_media.sql` |
| Pictures made in a chat (`make_picture`) and Read aloud | `engine/chatmedia.go`, `store/chatmedia.go`, `web/chat.go → speakMessage`, the `reader` part of `static/app.js`, `migrations/012_chat_media.sql` |
| What a model is for (chat, embedding, image, voice, video) | `store/providers.go` (`models.kind`, `GuessModelKind`, `KindModelOptions`) |
| Memory: tools, search across chats, indexing | `engine/memory.go` |
| Memory: tables and queries | `store/memory.go`, `migrations/007_memory.sql`, `019_chat_units.sql` (a memory for every chat) |
| A chat's memory page and its map | `web/chatmemory.go`, `templates/memory.html`, `static/memory.js` |
| The embeddings call, and which embedding model is used | `llm/embed.go`, `engine/memory.go → MemoryEmbedder` (one model for all chats, chosen under Server → Settings) |
| A setting under Server → Settings | `store/settings.go`, then `templates/admin.html` and `web/admin.go` |
| How long a silent provider or a whole run may take | `llm/llm.go` (`idleBody`, `ErrStalled`), `engine/engine.go → process` (run limit) |
| What happens when code inside a run panics | `engine/engine.go → safeProcess`, `recoverPanic`, `hook` |
| Which failed tool calls are repeated | `mcp/mcp.go → NotSent`, `engine/tools.go → toolset.call` |
| Automatic backups | `store/backup.go`, `web/backup.go` |
| What the hourly clean-up removes | `web/server.go → StartJanitor`, `housekeeping`; `store/housekeeping.go` |
| Which addresses tool servers may have (providers are never checked) | `internal/netguard` |
| The limit on failed sign-ins | `web/limiter.go`, `web/auth.go` |
| Changing the username or the password; the command-line account commands | `web/auth.go`, `store/users.go`, `cmd/knitnox/main.go` |
| Help → Issues, your own list | `web/help.go`, `store/issues.go` |
| Pictures from other sites in answers | `static/app.js` (the DOMPurify hook and `renderMD`) |
| A table or column | A new file in `internal/store/migrations/`, then `store/*.go` |
| The guides | The Markdown files in `docs/` |

## Five rules that keep the code healthy

1. **SQL lives only in `store`.** Other packages call store functions.
2. **Never edit a migration that has shipped.** Add a new numbered file. Migrations run by themselves at start-up. The newest, `020_single_user.sql`, is one-way: it turns a database that had several accounts into one with a single account. What it keeps and what it deletes is in `docs/ARCHITECTURE.md`, section 10.
3. **No inline scripts or styles.** The browser policy forbids them. Put CSS in `style.css` and JS in `app.js`.
4. **Every page needs the account, and every handler says whose data it loads.** Register routes with `u(...)`, so they go through `requireUser`: the session, and the CSRF token for anything that is not a GET. Only the sign-in page, the set-up page, read-only links (`/s/{token}`), static files and the health check are open. In a handler, load a chat with `loadThread`, which answers "not found" unless the chat belongs to the signed-in account, and pass `currentUser(r).ID` to store functions that take a user id.
5. **Restart after editing templates, CSS or JS.** They are embedded in the binary; `go run` rebuilds it.

## Recipes

### Add a page

1. Create `internal/web/templates/mypage.html` with `{{define "title"}}` and `{{define "content"}}`.
2. Add `"mypage"` to the `pages` list in `web/server.go → parseTemplates`.
3. Write a handler that ends with `s.render(w, r, "mypage", data)`.
4. Register it in `Handler()` with `u("GET /mypage", s.myPage)`.

Every request that is not a GET must carry the CSRF token. Forms rendered by htmx send it by themselves; plain forms need `<input type="hidden" name="_csrf" value="{{.CSRF}}">`.

### Update part of a page without a reload

1. Put the fragment in a `{{define "name"}}` block.
2. In the form or button, set `hx-post="/url"` and `hx-target="#id"`.
3. In the handler, return the fragment with `s.renderPartial(w, r, page, "name", data)`.
4. For an error message, call `s.flash(w, r, "text")`.

### Add a table

1. Create `internal/store/migrations/00N_name.sql`.
2. Add a Go file in `internal/store/` with a struct and the query functions.
3. Call those functions from `engine` or `web`.

### Add a built-in tool

Built-in tools run inside the engine and need no MCP server.

```go
ts.addLocal("tool_name", "What it does, for the model.",
    `{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}`,
    func(ctx context.Context, raw json.RawMessage) string {
        var in struct{ Text string }
        if msg := parseArgs(raw, &in); msg != "" {
            return msg
        }
        return "result as text"
    })
```

Add it where it belongs in `engine/`: `addMemoryTools` (memory), `addStateTools` (note and tasks), `addAlarmTools` (alarm), `addFeedTools` (feed), or a new `add…Tools` function called from `openTools`. A new set of tools also needs a key in `store/threadtools.go` and a row in `web/tools.go`, so it can be switched off per chat. Keep answers small: return snippets and ids, and let the model ask for more. Always return text; on failure return a sentence starting with `Error:` so the model can react.

Three things to keep in mind:

- **Do not put changing text in the system prompt.** The start of the prompt must be the same from turn to turn, or the provider's prompt cache is lost. Explain the tool there in words that never change, and show its current state in the `<chat_state>` block (`engine/chatstate.go`), which is added to the newest user message when it is sent and never stored.
- **A wake-up gets the same tools as a turn** (`tc.alarm` is true). Nobody is watching then: limit what cannot be undone, as the feed does (posts per day, no delete), and never let a wake-up change the alarm's prompt.
- **Text from tools and from memory is data.** Say so in the tool's answer where it carries text that web pages, mail or other tools wrote.

### Send a new live event to browsers

1. Add an `Ev…` constant in `engine/engine.go` and call `e.hub.Publish(threadID, EvX, data)`.
2. Handle it in `app.js`, in the `es.onmessage` switch. When unsure, call `refresh()`.

### Add or edit a help guide

Guides are plain Markdown in `docs/`. To add one, list the file in `docs/docs.go` and add a line to `helpDocs` in `internal/web/help.go`. Each `##` heading becomes an entry in the page's "On this page" list.

## Tests

```bash
go test ./...        # everything; uses in-process fake AI and MCP servers, no network
go vet ./...
gofmt -l .           # should print nothing
```

| File | What it covers |
|---|---|
| `internal/engine/engine_test.go` | Turns, queue, tools, compaction, the token budget, editing |
| `internal/engine/features_test.go` | Tool approval, parallel cap, instructions, files, search |
| `internal/engine/alarm_test.go`, `health_test.go` | Alarm wake-ups: the fresh context and the digest of earlier wake-ups, the scheduler (once, repeating, busy chat, paused, daily limit), the alarm tools in a turn and in a wake-up, a tool server that is down, pausing after failed wake-ups |
| `internal/engine/chatstate_test.go` | The note and task tools, the `<chat_state>` block, and that it never changes the system prompt or the stored messages |
| `internal/engine/feed_test.go` | Feed tools, the daily limit of a chat that works by its alarm, when the feed tools are offered |
| `internal/engine/clock_test.go` | Time stamps on messages, and that the prompt prefix stays the same between turns |
| `internal/engine/memory_test.go` | Memory tools, reading across chats and writing only to the chat's own memory, smart search, when memory is offered |
| `internal/engine/chatservers_test.go` | A tool server that belongs to one chat is used there and in no other chat |
| `internal/web/share_test.go` | A chat's memory page (this chat / all my chats, things, map, deleting), the read-only link (no account, a copy in time, tools hidden, stopping) |
| `internal/web/display_test.go` | Tool calls as one line or as rows, thinking on and off, and what is shown either way (approvals, failures, a running tool) |
| `internal/store/migrate_test.go` | Old databases brought up to date: one from before migration 015 keeps its chats, tool servers and memory; migration 020 folds a database with several accounts and groups into one account. Set-up makes exactly one account, however many browsers try at once |
| `internal/store/state_test.go` | Migration 019 on an old database: agents become chats with an alarm, Plan Book projects become chats with tasks, the earlier memory becomes the memory of one chat; tasks and alarms in the store |
| `internal/web/web_test.go` | Signing in, CSRF and the lockout, a chat with files, tool approval, paging, Server settings, the token budget |
| `internal/web/chatstate_test.go` | The panel: note, tasks and alarm, ring now, pause, the alarm sign in the sidebar |
| `internal/web/feed_test.go` | Feed page, paging and new posts, bin, charts and pictures, the switch for the AI |
| `internal/web/feedmedia_test.go`, `feedown_test.go` | The first screen of the Feed, Feed settings and model kinds; a photo or drawing of your own on a post, removal of old posts |
| `internal/engine/feedmedia_test.go` | Pictures, voice and video against a fake provider: the redraw after a check, failures, the daily limit |
| `internal/engine/chatmedia_test.go`, `internal/web/chatmedia_test.go` | Pictures made in a chat, Read aloud (made once, then played again), the daily limit |
| `internal/engine/threadtools_test.go`, `internal/web/tools_test.go` | The Tools menu: what is switched off is not offered, the choice before the first message; default media models |
| `internal/web/pushevents_test.go` | Which push notifications are sent for feed posts and alarm wake-ups, and the switch for each kind |
| `internal/web/help_test.go` | The guides and the Issues page |
| `internal/web/ui_test.go` | Theme and accent cookies, the getting-started list and other page details |
| `internal/engine/reliability_test.go` | A silent provider, the run time limit, panics in a run and in a hook |
| `internal/engine/safety_test.go` | Cut-off answers; tool calls that may have run are not repeated |
| `internal/llm/llm_test.go`, `stall_test.go` | `Retry-After`; the idle watchdog |
| `internal/mcp/mcp_test.go` | Which failed calls count as "not sent" |
| `internal/netguard/netguard_test.go` | The address rules, applied at connect time |
| `internal/store/backup_test.go` | Backups open again, failed ones leave nothing, old ones are removed; changing the username |
| `internal/store/housekeeping_test.go` | Old usage rows and old alarm wake-ups go, chats and what you wrote stay |
| `internal/secret/secret_test.go`, `internal/files/files_test.go` | Sealing secrets; file types decided by content |
| `internal/web/accounts_test.go` | The set-up page (password typed twice, works only once), that nothing can be read or changed without signing in, changing the username, a new password signs other devices out, "Back up now" |
| `internal/web/hardening_test.go` | Login limiter keys, `X-Forwarded-For`, that the sign-in page says nothing about the account, health check |

When you add a route, add its address to `TestNothingWithoutSigningIn` in `accounts_test.go`: without the session it must answer nothing.

In the web tests, `a.owner()` does the first-start set-up and returns a signed-in browser, `a.visitor()` is a browser that is not signed in, and `a.secondBrowser()` signs the owner in on another device. `c.post` sends a form like `app.js` does and `c.hx` like htmx does (the answer is a fragment instead of a redirect).

`go test -race ./...` needs a C compiler. `.github/workflows/test.yml` runs it on Linux for every push once the project is on GitHub.

## Checking how a page looks

Templates fail quietly: a mistake is logged, not shown. After changing a template:

1. Run the server and open the page.
2. Watch the terminal for a line containing `render`.

## Build and deploy

```bash
go build -trimpath -ldflags="-s -w" -o knitnox ./cmd/knitnox
```

The result is one file with everything inside. Configuration is seven environment variables:

| Variable | Default | Meaning |
|---|---|---|
| `KNITNOX_ADDR` | `:8080` | Address to listen on |
| `KNITNOX_DATA` | `./data` | Folder for the database, key and uploads |
| `KNITNOX_SECRET` | generated | Passphrase that encrypts stored keys |
| `KNITNOX_SECURE_COOKIES` | off | Set to `1` behind HTTPS |
| `KNITNOX_LOG` | `info` | `debug`, `info` or `warn` |
| `KNITNOX_LOG_FILE` | none | Also write the log to this file (10 MB, one older file kept) |
| `KNITNOX_BACKUP_DIR` | `DATA/backups` | Where automatic backups go; `off` disables them |

Commands besides starting the server: `knitnox version`, `knitnox account` (shows the username), `create-account USERNAME PASSWORD` (makes the account while there is none), `reset-password NEW-PASSWORD` (also signs out everywhere), `rename NEW-USERNAME`, `backup DIR`.

Run **one instance only**. The [Build guide](/help/build) has step-by-step builds for Windows, Linux and macOS, and cross-compilation.

**Releasing:** push a tag like `v1.0.0` and GitHub builds every download and publishes the release (`.github/workflows/release.yml`). The steps are in the Build guide under "Release a new version". What to do with a download is in the [Install guide](/help/install). The README covers systemd, the reverse proxy, backups, a forgotten password and what to watch in the log.

## Keeping track of issues

**Help → Issues** is your own list of bugs, ideas and questions about this Knitnox: write one down, add a note to it, mark it done, reopen it or delete it. When you fix something, mark the issue done and say in the note which change fixed it.
