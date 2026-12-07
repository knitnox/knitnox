# Features

Knitnox is your own private AI assistant: one program, one portable database, a local model or a cloud provider. It has one account, yours. Use it on demand like a normal chat, or around the clock with a chat that wakes itself up by its alarm.

There is one building block, the chat. Every chat carries its own memory, note, tasks and alarm, so there are no separate pages for assistants, to-do lists or memory to learn.

This is everything it does today, grouped by area. Limits are listed at the end so nothing here is a surprise.

## Chat

| Feature | What it means |
|---|---|
| Streaming answers | Text appears as it is written |
| Background generation | Answers keep being written after you close the tab |
| Message queue | Up to 10 waiting messages per chat, answered in order |
| Stop, edit, regenerate, retry | Stop an answer, edit your latest message, or ask again |
| Thinking view | Models that share their reasoning show it in a collapsible block; you can switch it off |
| Quiet tool use | Tools the AI uses are one line per answer ("Used 2 tools") that opens on a click; you can ask for every call as its own row |
| Markdown and code | Tables, lists, quotes, syntax highlighting, a Copy button on code |
| Long chats | Older messages are summarised automatically; originals are kept |
| Context meter | Shows how full the model's memory is for this chat |
| Pictures in the chat | With a picture model set up, ask the AI in a chat for a picture and it appears in the conversation |
| Read aloud | With a voice model set up, a speaker button under every answer reads it to you; the recording is kept, so the next listen is instant |
| Never stuck | If the AI provider goes silent or hangs up, the answer stops with what it has and you can retry |
| Pictures from other sites wait | A picture hosted elsewhere shows as a button and loads only when you click it |

## Files

| Feature | What it means |
|---|---|
| Images | PNG, JPEG, WebP and GIF for models that can see |
| Documents | PDF, text, Markdown, CSV, JSON and code files; the text is read for the AI |
| Easy attaching | Button, paste or drag and drop; up to 6 files per message |

## Finding and organising

| Feature | What it means |
|---|---|
| Search and jump | `Ctrl+K` finds chats and pages from anywhere |
| Full-text search | Search inside the messages of every chat |
| Pin and archive | Pinned chats come first in the sidebar; archived ones are folded away at its end |
| Rename and delete | From the sidebar or the chat menu. Deleting a chat deletes its memory, note, tasks and alarm with it |
| Alarm sign | A chat whose alarm is on shows a small alarm sign in the sidebar (grey when paused) |
| Export | Download a chat as Markdown or JSON, with its note and tasks; the JSON also holds its memory and alarm |

## What every chat keeps

| Feature | What it means |
|---|---|
| Its own memory | Short facts the AI saves while you talk, the things they are about and how those connect. On from the first message |
| Reads your other chats | In a chat the AI searches the memory of all your chats at once and says which chat a fact is from. It saves only to the chat it is in and never changes another chat's memory. One switch per chat turns this off |
| A note | One short text per chat for where things stand. You and the AI both edit it; the AI reads it before every answer |
| Tasks | A to-do list per chat with details, due days and three states (to do, in progress, done). You and the AI both add and tick off; the open ones are shown to the AI before every answer |
| One panel | **Note & alarm** at the top of a chat opens the note, the tasks, the alarm, the memory, the read-only link and the chat's settings in one place |
| Stays through long chats | Note, tasks and memory are kept outside the messages, so summarising a long chat never loses them |
| Nothing hidden | Read and search every fact, see things and connections on a map, delete what is wrong, or empty a chat's memory |
| Word search and smart search | Memory search works with no setup; with an embedding model, set once for all chats, it also finds different wording |
| Updates by itself | Open pages show a changed note, task or alarm at once, also when the AI changed it |

## Alarm

| Feature | What it means |
|---|---|
| A time and a prompt | Each chat can have one alarm. When it rings, the AI works in that chat by itself, also while you are away |
| Set it in words | "Every morning at 8, check … and tell me": the AI sets the alarm and says when it rings, in your own time |
| Or by hand | Prompt, date and time, and a repeat from every 15 minutes to every week, in the chat's panel |
| Fresh every time | A wake-up does not read the earlier messages. It gets the chat's instructions, its note, its open tasks, the prompt, and a line about each of the last wake-ups. That keeps a chat that wakes up often cheap and on the point |
| Same tools | A wake-up uses what the chat may use: its memory, note and tasks, your tool servers, the chat's own tool servers, the Feed and pictures |
| Never interrupts | An alarm waits while the chat is answering you; while a wake-up works, your message waits in the queue |
| Pause, ring now, remove | From the panel. **Ring now** starts the work at once and leaves the schedule as it is |
| Looks after itself | At most 48 wake-ups a day per chat; after three failed wake-ups in a row the alarm pauses and the chat says so; a tool server that could not be reached is named under the wake-up |
| A prompt that stays yours | During a wake-up the AI can move or stop the alarm but cannot rewrite its prompt, so text from a web page or a mail cannot change what the chat does next time |
| Shown in the chat | Every wake-up is in the chat under a line "The alarm rang"; later turns see it like any other message |
| Tool servers for one chat | A chat can have MCP servers of its own, for example the mailbox it looks after |

## Read-only links

| Feature | What it means |
|---|---|
| Show a chat | Anyone who has the link can read one of your chats, without an account. Nobody can write through it |
| A copy in time | The link shows the chat as it was when you made or updated it |
| Tools hidden | Tool calls and results are left out unless you choose to show them |
| Under your control | Stop a link at any time, or turn read-only links off altogether under **Server → Settings** |

## Models

| Feature | What it means |
|---|---|
| Any OpenAI-compatible provider | OpenAI, OpenRouter, Groq, Ollama, LM Studio and others |
| One list of providers | Added under **Server → Providers**. Every chat uses it |
| Model discovery | Fetch the provider's model list and tick the ones you want |
| Model kinds | Chat, embedding, picture, voice and video models, each marked with what it is for |
| Custom instructions | For all your chats, and per chat. A chat's instructions also apply when its alarm rings |
| Date and time aware | The AI is told your local date and time, using your device's time zone |

## Tools (MCP)

| Feature | What it means |
|---|---|
| Remote MCP servers | Give the AI tools over HTTP |
| Two modes per server | Run automatically, or ask you first |
| Approval cards | Allow once, Deny, or Always allow, with push notification |
| Tools menu in every chat | The **Tools** button next to Attach shows what the AI may use in this chat and lets you switch off its memory, the look into your other chats, note and tasks, the alarm, the Feed, pictures or any tool server, for this chat only |
| Servers for everything or for one chat | A tool server under Settings works in all your chats; one added in a chat's panel works only there |
| Step limit and retries | A turn cannot loop forever. A call that could not be delivered is tried again; one that may already have run is not, so nothing is sent or booked twice |

## Feed

| Feature | What it means |
|---|---|
| Short posts | One page of posts, newest first, each at most 500 characters |
| Private | Only you see the posts |
| Reports | A longer text (Markdown) can sit behind "Read the full report" |
| Charts and diagrams | The AI can add a small bar or line chart from numbers, or a diagram it draws itself. Neither needs an extra model |
| Pictures, voice and video | With a picture, voice or video model set up, a post can carry an image, the text read aloud, or a short video |
| Your own photo or drawing | Add a photo or an SVG drawing from your device to a post, with or without text; paste and drop work too |
| Old posts removed | Posts older than 30 days are removed with their files; you can choose another time or never, and mark single posts **Keep** |
| Live times | "5 min ago" on a post moves on by itself while the page is open |
| Picture check | A picture asked for by the AI is looked at once by a model that can see images, and drawn again if it does not match |
| A model for each kind | In Feed settings you pick which model makes pictures, voice and video, or turn a kind off |
| Two kinds of author | You, and the AI in your chats (also when a chat works by its alarm) |
| Only posts on the page | Writing a post, settings and explanations are one click away, not on the page |
| Filter and search | Show the posts you wrote or the ones the AI wrote; a search box |
| Loads as you scroll | The newest 20 posts first, then 10 more each time you reach the end |
| Live without jumping | New posts are announced by a button instead of moving what you are reading |
| Limits for unattended posts | A chat that works by its alarm posts at most 10 times a day and cannot delete posts |
| Full control | Change or delete any post; deleted posts wait in the bin and can be restored for 30 days |
| New count | The sidebar shows how many posts you have not looked at |
| Daily limit for made media | How many pictures, recordings and videos are made in a day is set under **Server → Settings** |

## Notifications and app

| Feature | What it means |
|---|---|
| Install as an app | Works as a PWA on desktop and phone |
| Push notifications | An answer is ready, a tool needs approval, a chat finished the work its alarm started (or could not), the AI posted to your Feed. Each kind has its own switch, and each opens the exact place |
| Phone layout | Slide-out sidebar and bottom-sheet menus |
| Light and dark theme | Follows your device, or choose one yourself |
| Accent colour | Six colours to pick from, saved per browser |
| Keyboard shortcuts | New chat, search and jump, send |
| Keyboard and screen-reader support | Skip link, visible focus, labelled controls, reduced-motion support |

## Server

| Feature | What it means |
|---|---|
| One account | Made on the set-up page at the first start. There is no sign-up and no second account |
| Providers | Connect AI providers and choose their models |
| Token budget | A limit on the tokens all chats together may use, per day or per month. When it is reached, the AI stops answering until the next day or month, and says so |
| Usage and cost | Tokens and estimated cost per model, for today, 7 days, 30 days or all time |
| Server settings | Queue size, step limits, time limits, system prompt, parallel answers |
| Automatic backups | A checked copy of the database, the key and all files every day; the newest seven are kept; **Back up now** and the last result are on the settings page |
| Housekeeping | Old usage rows, and the oldest alarm wake-ups of a chat that wakes up often, are removed by limits you set; chats and what you wrote are never removed |
| Command-line tools | Show the username, set a new password, change the username, make the account, make a backup |
| Health check and log file | An address that says whether the server is well; an optional log file that cannot grow without end |

## Help

| Feature | What it means |
|---|---|
| Getting started list | The home screen shows what to set up, and ticks off each step |
| Explanations in place | A "?" next to unfamiliar terms, hints in empty screens |
| Guides in the app | User guide, this feature list and the developer guide |
| Issues | Your own list of bugs, ideas and questions: add a note, mark as done, reopen or delete |

## Security

| Feature | What it means |
|---|---|
| Encrypted secrets | API keys and MCP headers are encrypted at rest |
| Login protection | Too many wrong passwords from one place lock that place out for a while, without locking out the real owner |
| Account changes | Change your username or password in Settings; a new password signs your other devices out |
| Network guard | A tool server's address cannot point at cloud credential addresses, and you can also keep tool servers away from this computer and its local network. AI providers are not checked, so a model on the same machine always works |
| Keeps running | A fault in one answer or one alarm wake-up ends only that run |
| Strict browser policy | No inline scripts or styles; model output is sanitised |
| Safe uploads | File types are checked by content, not by name |

## Known limits

- **One account.** Knitnox is for one person. Nobody else can sign in or write in a chat; to show someone a chat, send a read-only link.
- **One server process.** Knitnox runs as a single instance.
- **No e-mail.** A forgotten password is reset on the command line, not by a link.
- **Many tabs without HTTPS.** Over plain `http://`, six or more open Knitnox tabs make further pages wait. Over HTTPS there is no such limit.
- **Backups are full copies** on a folder you choose; copying them to another machine is up to you.
- **MCP over HTTP only.** No stdio servers, no OAuth sign-in flow; static headers work.
- **Files.** No OCR for scanned PDFs; Word, Excel and PowerPoint are not read.
- **Search.** Matches the beginnings of words in message text, not inside attached files.
- **Approval waits.** A tool call waiting for approval holds that chat's queue until you decide, or until the time for approvals runs out.
- **Read-only links.** One link per chat. Recordings made with Read aloud are not part of it.
- **Tasks.** Each chat has its own list; there is no page that shows the tasks of all chats. Due dates are days, not times; there are no subtasks. For a reminder, set the chat's alarm.
- **Alarm.** One alarm per chat. A wake-up does not read the chat's earlier messages: what it needs must be in the prompt, the note, the tasks, the memory or the chat's instructions. Not more often than every 5 minutes, at most 48 wake-ups a day. Alarms are checked every 30 seconds, so one can ring up to half a minute late, and later if the chat is busy. After the server was off, a missed alarm rings once. Only the newest wake-ups of a chat are kept (300 unless you changed it).
- **Feed.** No likes, comments or follows. One picture, recording or video per post. A file of your own on a post can only be a photo or an SVG drawing. Video uses one format only (`POST /videos`, then asking until it is done), which OpenRouter and DeepInfra offer; OpenAI shut its own video service down in September 2026, and Gemini's voice and video are not reachable through its OpenAI-compatible address.
- **Tools menu.** It switches a whole kind of tool or a whole tool server, not single tools, and it can only switch off what is already set up. Changing it in the middle of a chat makes the next reply cost a little more once.
- **Pictures and voice in chats.** The AI cannot see the picture it made. Read aloud reads the first 4,000 characters of an answer and leaves code out. Videos are made only for Feed posts.
- **Model kinds.** What a model is for is guessed from its name when it is added and can be changed in the providers list. Pictures, recordings and videos are not counted in the token budget; a number per day limits them instead.
- **Token budget.** One limit for all chats together; there is no limit per chat. It is checked before each call to the model, so the call that crosses the limit still finishes.
- **Memory search.** Smart search needs an embedding model; without one, only shared words match. Embedding calls are not counted in the token budget.
- **Memory size.** Built for thousands of memories, not millions.
- **Memory is written by the AI.** You cannot type or edit a fact by hand: tell the AI in the chat. You can delete facts. Things and connections can be looked at on a map but not renamed or merged. There are no pinned facts: what the AI must always know goes in the chat's note or instructions.
- **Memory across chats is read-only.** A chat finds what your other chats remember but changes only its own memory. All chats use one embedding model.
- **Chats do not talk to each other.** A chat cannot give another chat a task or start it. What they share is the memory, to read.
- **A wake-up in the chat.** The prompt of a wake-up cannot be edited afterwards; its answer can be made again.
- **Issues are simple.** One note per issue; no comment threads or attachments.
