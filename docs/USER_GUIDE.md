# User guide

Knitnox is your own private AI assistant. It is one program with one portable database, and it works with a local model or a cloud provider.

It has one account, yours, and everything in it is yours alone. Every chat is a small assistant of its own: it remembers, it keeps a note and a to-do list, and it can wake itself up to work while you are away.

This guide has two parts. The first part starts from what you need and is all most people read. The rest is a reference: every section stands on its own, so jump to the one you want.

> **In a hurry?** Read "Start in three steps" and "What do you need?".

## What do you need?

| The problem | What to use | Read |
|---|---|---|
| A long chat loses the thread: where do things stand, what is still to do? | The chat's **note and tasks**: one short text and a to-do list the AI reads before every answer | [Keep a project in one chat](#1-keep-a-project-in-one-chat) |
| You repeat the same facts in every chat | Every chat has a **memory**, and your other chats can look into it | [Memory](#memory-what-a-chat-remembers) |
| Something should happen every morning without you | An **alarm** in a chat: a time and a prompt. The chat then works by itself | [Alarm](#alarm-a-chat-that-works-by-itself) |
| You are busy and miss what happened | The **Feed**: short updates from your chats, also from the ones that work by their alarm | [Stay up to date without looking everywhere](#3-stay-up-to-date-without-looking-everywhere) |
| The AI should do things, not only talk: search the web, read a calendar, use a service of yours | A **tool server (MCP)**: gives the AI tools. Add one for all your chats or for one chat | [Give the AI tools](#give-the-ai-tools-mcp-servers) |
| You want to show someone a chat, but not let them write | A **read-only link** | [Show a chat to others](#show-a-chat-to-others-a-read-only-link) |
| The bill from your AI provider should not run away | The **token budget**: a limit for all chats together, per day or per month | [Usage and the token budget](#usage-and-the-token-budget) |

## How the parts fit together

Knitnox has one building block: **the chat**. There is nothing else to set up. No separate assistants, no separate to-do app, no separate memory page.

Every chat carries four things of its own:

| A chat has | What it is | Who writes it |
|---|---|---|
| **Memory** | Short facts, the people, places and projects they are about, and how those connect | Only the AI. You read it and delete what is wrong |
| **Note** | One short text: where things stand, what was agreed | You and the AI |
| **Tasks** | A to-do list | You and the AI |
| **Alarm** | A time and a prompt. When it rings, the AI works in the chat by itself | You, or the AI when you ask it to |

A chat can also **read the memory of your other chats**, so a fact you told one chat is found in the next. It never changes another chat's memory.

Two more things sit beside the chats:

- The **Feed** is one page of short posts. Your chats write there when you ask, and so does a chat that works by its alarm.
- **Server** in the sidebar is where you connect the AI models, set the token budget, and find the limits and the backups.

A short example. You plan a move in a chat called "Move house". Its memory keeps what you settled: the van is booked for June 21. You type "add a task to cancel the old internet contract, and remind me tomorrow at 9". The chat now has the task, and an alarm. The next morning the chat wakes up, sees the open task and writes you a reminder.

## Three short walk-throughs

Each one takes a few minutes. The example is a move, but a trip, a course or a project at work goes the same way.

### 1. Keep a project in one chat

1. Click **New chat** in the sidebar and send a first message, for example "I am moving house in June. Help me keep track of it."
2. Give the chat a name you will find again: click the **⋯** next to it in the sidebar, choose **Rename**, and type "Move house".
3. Tell it what is settled: "Note that the van is booked for June 21 and the budget is 800 euros." The AI writes that into the chat's **note**.
4. Tell it what is to do: "Add tasks: cancel the internet contract by Friday, and order boxes."
5. Click **Note & alarm** at the top of the chat. The note and the tasks are there. Change the note yourself if you like, and click the circle in front of a task when it is done.
6. Days later, ask in the same chat: "Where do things stand?" The AI reads the note and the open tasks before every answer, so it knows, however long the chat has become.

### 2. Find again what you told it

1. In the chat, open the **⋯** menu at the top and choose **Memory of this chat**. You see every fact the AI kept.
2. Weeks later, ask in this chat or in another one: "Which day is the van booked for?" The AI looks it up, and says which chat the fact is from.
3. When something changes, tell the AI in the chat: "The van is now booked for June 28." It corrects the fact.
4. A fact that is simply wrong can be deleted on the Memory page: click the bin on its card.
5. To look around instead of searching, open **Things & connections** on the Memory page. It lists the people, places and projects the facts name, and draws them as a **map**: click a circle to bring in everything it is linked to. This part is for reading only; nothing can be renamed or changed there.

Only the AI writes to a chat's memory. You tell it in the chat what to keep, and you can delete what is wrong.

### 3. Stay up to date without looking everywhere

Your **Feed** is a private timeline. A chat can report to it while you are away.

1. Open **Feed**, click the settings button, then **AI access**, and click **Let the AI post**. You do this once.
2. Start a chat for the matter, for example "Project news".
3. Type what you want and when: "Every morning at 8, look for news about my project and post a short summary to my feed."
4. The AI sets the chat's **alarm** and tells you when it rings. A small alarm sign appears next to the chat in the sidebar.
5. Read the result in your Feed, or open the chat: every wake-up is there, under a line that says **The alarm rang**.

You can also ask in any chat, at any time: "post this to my feed".

The rest of this guide explains each part in detail.

## Start in three steps

1. **Sign in.** Open Knitnox in your browser and log in with your username and password. The very first time there is no account yet, and Knitnox shows **Set up Knitnox** instead: choose a username, type a password twice, and click **Start using Knitnox**. That is the one account of this Knitnox.
2. **Type a message** in the box on the home screen and press **Enter**.
3. **Read the answer.** It appears word by word. You can close the tab; the answer keeps being written and is there when you return.

If the home screen says "No models are available yet", click **Add an AI provider** and connect one. It takes about a minute; see [Providers](#providers).

Until you have done its four steps, the home screen shows a **Getting started** list. It ticks off each step as you do it. Click **Hide** when you no longer need it.

## Find your way around

| Where | What is there |
|---|---|
| **Sidebar, top** | **New chat** and **Search or jump to…** (`Ctrl+K`) |
| **Sidebar, middle** | **Feed**, **Settings**, **Help & guides** and **Server**, then your chats: pinned ones first, the others by date, archived ones folded away at the end. A small alarm sign next to a chat means its alarm is on (grey: paused) |
| **Top of a chat** | The model, the number of open tasks, when the alarm rings, and **Note & alarm**, which opens everything the chat keeps |
| **Sidebar, bottom** | Your name: switch between light and dark, open Settings, report an issue, log out |
| **A small "?"** | Click it for a plain-words explanation of the thing next to it |

To change how Knitnox looks, open **Settings → Appearance**: choose **Auto**, **Light** or **Dark**, and pick an accent colour. The choice is saved in the browser you are using.

## Chat basics

| I want to… | Do this |
|---|---|
| Start a new chat | Click **New chat** in the sidebar, or press `Ctrl+Shift+O` |
| Choose the AI model | Use the model picker under the message box on the home screen. Change it later by clicking the model name at the top of the chat |
| Write several lines | Press `Shift+Enter` for a new line. `Enter` sends |
| Send while the AI is still answering | Just send. Your message waits in a queue (up to 10) and is answered in order |
| Stop an answer | Click the square **Stop** button. What was written so far is kept |
| Fix my last message | Hover it and click the pencil. The old answer is replaced |
| Get a different answer | Click the circular arrow under the latest answer |
| Copy an answer or a code block | Click the copy icon under the message, or **Copy** on the code block |
| Get a picture | Ask for one in the chat: "paint a red bicycle by the sea". It appears in the conversation; click it to see it large. Needs a picture model (see below) |
| Have an answer read to me | Click the speaker button under the answer. The first time takes a moment; after that it plays at once. Needs a voice model (see below) |
| See a picture from another website | Click the **Show picture from …** button. Pictures from other sites are not loaded by themselves, so an answer cannot quietly send anything to another site |

On a phone, **Enter** adds a new line and the arrow button sends.

**Pictures and voice need a model.** Add a picture model or a voice model under **Server → Providers**; after that both work with nothing more to set up. If you have several, or want to turn one off, open **Feed → More settings → Pictures, voice and video**. If the speaker button is missing, or the AI says it cannot make pictures, no such model exists yet. There is a limit on how many pictures and recordings are made in a day, counted together with the Feed; you set it under **Server → Settings → Feed**.

## Attach images and files

Click **Attach**, paste from the clipboard, or drag files onto the page. You can attach up to 6 files per message.

- **Images** (PNG, JPEG, WebP, GIF) need a model that can see images. If the model can't, the app tells you.
- **Documents** work with every model: PDF, text, Markdown, CSV, JSON and code files. The text inside is read and given to the AI.

Scanned PDFs without a text layer, and Word, Excel or PowerPoint files, are not read.

## Find and organise chats

- **Find anything:** press `Ctrl+K`, or click **Search or jump to…** in the sidebar. Type a few letters to find a chat or a page. Move with the arrow keys and press **Enter** to open.
- **Search inside messages:** type your words in the same box and choose **Search inside messages** at the bottom of the list.
- **Pin, archive, rename, export or delete:** click the **⋯** next to a chat. Deleting a chat also deletes its memory, note, tasks and alarm. An export contains the note and the tasks; the JSON export (in the **⋯** menu at the top of an open chat) also the memory and the alarm.
- **Long chats:** click **Load earlier messages** at the top.

When a chat gets very long, older messages are summarised so the AI can keep going. Nothing is deleted; you can still scroll back and read everything.

## Tell the AI how to behave

- **In all your chats:** **Settings → Custom instructions**. Example: "Answer in Bengali" or "Keep answers short".
- **In one chat only:** open the chat, click **Note & alarm**, and fill in **Instructions for this chat** under **Chat settings**. Say what the chat is for: the AI also reads these when the chat's alarm rings.

## Choose what you see of the AI's work

Under **Settings → Appearance** two switches decide how much of the AI's work a chat shows you. They follow your account to every device, and they change only what the page shows, not what the AI does.

| Switch | At first | On | Off |
|---|---|---|---|
| **Show thinking** | on | Models that share their reasoning show it in a fold-away block | No such block |
| **Show tool details** | off | Every tool the AI uses, and its answer, is a row of its own | One line under your message, like **Used 2 tools**; click it to see what they did |

Some things are always shown: a tool that waits for your permission, a tool that did not work (the line says so), a note while a tool is running, and a picture the AI made.

## Show a chat to others: a read-only link

1. Open the chat and click **Note & alarm**.
2. Under **Share a link**, click **Create a read-only link** and send it.

Anyone who has the link can **read** the chat's messages. They need no account and cannot write. The note, the tasks and the memory are not shown.

- The link shows the chat **as it was when you made it**. What you write later stays private until you click **Update the link to now**.
- Tool calls and their results are left out unless you tick **Also show what tools did**. Leave it off if your tools answer with private things.
- **Stop sharing** makes the link stop working for whoever has it.
- To have no read-only links at all, switch them off under **Server → Settings → Read-only links**. The links you already made then stop working until you switch them on again.

## Give the AI tools (MCP servers)

Tools let the AI do things outside the chat, such as search your mail or read a calendar. Tools come from **MCP servers**.

1. Go to **Settings → Tools → Add an MCP server**.
2. Enter a name and the server's URL. Add headers if the server needs a key.
3. Choose what happens when the AI wants to use a tool:
   - **Run it automatically**: fine for tools that only read.
   - **Ask me before running**: best for tools that change things. The chat shows a card with **Allow once**, **Deny** and **Always allow**.
4. Click **Test** to see the server's tools.

Your chats use all of your enabled servers, unless you switch one off for a chat (next section).

**A tool server for one chat only.** Some tools belong to one job, for example the mailbox one chat looks after. Open that chat, click **Note & alarm**, and add the server under **Tool servers only for this chat**. It is used in that chat and nowhere else, also when the chat's alarm rings.

## Choose the tools for one chat

Click **Tools** next to **Attach**, on the home screen before you start or in any chat. On a phone the menu opens as a sheet at the bottom of the screen; the cross at its top closes it.

| Row | What it switches |
|---|---|
| **Memory** | Saving facts in this chat and looking them up |
| **Memory of your other chats** | Reading what your other chats remember. Off: this chat keeps to its own memory |
| **Note and tasks** | Reading and changing the chat's note and its to-do list |
| **Alarm** | Letting the AI set, move and remove the chat's alarm. You can always set it yourself |
| **Feed** | Posting to your feed and reading your posts |
| **Pictures** | Making a picture in the chat |
| Each tool server | Every tool of that server |

- Everything a chat keeps is **on** in a new chat. There is nothing to turn on first.
- A switch changes **this chat only**. Other chats stay as they are.
- A greyed-out row is something you have not set up yet (the Feed, a picture model); **Open** takes you to where that is done.
- The button shows how many things are off, for example **Tools · 2 off**.
- Fewer tools make answers cheaper and keep the AI on the point. Switching **Memory** off is the way to have a chat the AI remembers nothing from.
- **In the middle of a chat** the menu shows a note: after a change, the next reply is a little slower and costs a little more, once, because the AI provider has to read the conversation again from the start. Choosing before the first message costs nothing.
- The switches also count when the chat's alarm rings: a wake-up has the same tools as a turn you send.

## What a chat keeps: memory, note and tasks

A long conversation forgets. Older messages are summarised, and a new chat starts from zero. So every chat keeps three things outside its messages. They stay as they are however long the chat gets.

Click **Note & alarm** at the top of a chat to see them.

### The note

The note is one short text that belongs to the chat: where things stand, what was agreed, what to remember next time.

- **The AI reads it before every answer**, and can rewrite it. Say "note that the budget is 500 euros".
- **You can edit it too:** type in the box and click **Save note**.
- Keep it short. It is for what is true *now*; lasting facts belong in the memory, things to do in the tasks.

### Tasks

A chat's to-do list.

| I want to… | Do this |
|---|---|
| Add a task | Type it in **Add a task…** and press **Enter**. Pick a due day next to it if you like. Or say it in the chat: "add a task to call Sam on Friday" |
| Finish a task | Click the circle in front of it. Or tell the AI it is done |
| Change a task, add details or a due day | Click the task: it opens |
| Show that it is being worked on | Open the task and click **Mark as in progress** |
| Delete a task | Open the task and click **Delete** |
| See what was finished | Open **Done** under the list. **Remove finished tasks** clears it |

The AI sees the open tasks before every answer and ticks them off when they are done. The number of open tasks is shown at the top of the chat. A task the AI added carries a small sparkle.

Each chat has its own list. That is on purpose: the tasks of "Move house" stay with the chat about the move. There is no page that lists the tasks of all chats.

### Memory: what a chat remembers

While you talk, the AI saves short facts: what you prefer, who does what, what was decided. Later it looks them up, so you do not repeat yourself.

- **Save something:** just tell the AI, or say "remember that I am vegetarian". It saves a short fact and says so.
- **Use it later:** ask as usual. The AI searches before it answers.
- **Fix it:** say "that is wrong, I moved to Lisbon" and it corrects the fact.

**Every chat has its own memory**, and it is there from the first message. Nothing has to be turned on.

**Your other chats can read it.** When the AI searches in a chat, it looks in the memory of *all* your chats and says which chat a fact is from. It **saves** only to the chat you are in, and it can never change another chat's memory. So a fact you told one chat is found in the next, and each chat's memory still stays tidy.

| In a chat | What the AI can read | Where it saves |
|---|---|---|
| As it starts out | Its own memory and the memory of your other chats | Its own memory |
| With **Memory of your other chats** switched off | Only its own memory | Its own memory |

**Look at a memory.** Open the **⋯** menu at the top of the chat and choose **Memory of this chat**, or click **Open the memory** under **Note & alarm**.

| I want to… | Do this |
|---|---|
| See what this chat remembers | The page opens on **Memories**, newest first |
| See what all my chats remember | Switch from **This chat** to **All my chats** above the list |
| Find a fact | Type in the search box |
| Delete a fact that is wrong | Click the bin on its card |
| Delete everything this chat remembers | **Start with an empty memory** at the bottom of the page |
| Look around instead of searching | Open **Things & connections** |

Only the AI adds and changes facts; you tell it in the chat. You can delete any fact.

**Things and connections.** A **thing** is a person, place or project the facts name. A **connection** says how two things belong together, for example "Sam works at Acme Bakery". **Things & connections** lists every thing; open one to see all that is known about it. The **map** shows things as circles: click one to bring in everything it is linked to.

**Smart search.** The memory always finds facts that share words with your question. With an **embedding model** it also finds facts that mean the same in other words: "what do I eat?" finds "I am vegetarian".

- Set it under **Server → Settings → Long-term memory: smart search**: pick one of your providers and type the model name, for example `text-embedding-3-small`. Click **Test it** before you save.
- One model is used for all your chats, because they are searched together.
- The memory page says under **How memories are found** whether smart search is on.

A chat's memory is deleted with the chat.

## Alarm: a chat that works by itself

An **alarm** is a time and a prompt. When it rings, the AI starts working in that chat by itself, also while you are away. This is how you get a morning summary, a reminder, or a job that is done every hour.

### Set an alarm

**Ask in the chat.** This is the easy way:

- "Tomorrow at 9, remind me to call the bank."
- "Every morning at 8, look at the open tasks and tell me what is due."
- "Every hour, check the status page and post to my feed if something is down."

The AI sets the alarm, writes the prompt for it, and tells you when it rings, in your own time.

**Or set it yourself.** Click **Note & alarm**, and under **Alarm**:

1. Write **what the AI should do when it rings**.
2. Choose **when** (your own date and time).
3. Choose **Repeat**: once, or every 15 minutes up to every week.
4. Click **Set the alarm**.

A chat has **one** alarm. Setting a new one replaces it. A chat with an alarm shows an alarm sign next to its name in the sidebar, and the time at the top of the chat.

### What happens when it rings

The AI starts **fresh**. It does **not** read the chat's earlier messages. It is given:

- the chat's instructions (**Chat settings**) and your custom instructions,
- the chat's **note**,
- its **open tasks**,
- the alarm's **prompt**,
- and one line each about how the last few wake-ups ended.

It can use the chat's memory and tools as usual. That is why the prompt must say everything that is to be done, and why the note, the tasks and the memory matter: they are what the chat carries from one wake-up to the next. A good prompt names the job and the result: "Check the inbox for invoices. List the new ones with amount and due day. Add a task for each one that is due this week."

Starting fresh has two reasons. A chat that wakes up every hour would otherwise drag along a longer and longer conversation, which costs more each time. And old messages cannot lead it astray.

What the AI writes appears in the chat under a line that says **The alarm rang**; click the line to see the prompt. When you write in the chat afterwards, the AI sees those wake-ups like any other message.

### Look after an alarm

| I want to… | Do this |
|---|---|
| See when it rings | The top of the chat, or **Note & alarm → Alarm** |
| Change the time, the prompt or how often | **Change the alarm**, or ask in the chat |
| Stop it for a while | **Pause**. **Switch on** lets it ring again |
| Start the work right now | **Ring now**. When it rings by itself stays as it is |
| Remove it | **Remove**, or ask in the chat: "switch the alarm off" |

Good to know:

- **The chat is yours while you use it.** An alarm never cuts into an answer that is being written: it waits until the chat is free. And while a wake-up is working, a message you send waits in the queue behind it.
- **Limits.** An alarm rings at most 48 times a day, and not more often than every 5 minutes. A wake-up has the same step and time limits as a normal answer.
- **When it keeps failing.** After three wake-ups in a row that could not finish, the alarm pauses itself and says so in the chat. Solve the problem (often a model or a key), then click **Switch on**.
- **When a tool server cannot be reached,** the wake-up works without its tools and a note under it says which server was missing.
- **A tool that asks first** waits for your answer when the alarm rings (you are notified), and is denied when none comes in time. For tools a chat should use by itself, choose **Run it automatically**.
- **During a wake-up the AI can move the alarm** ("come back in 20 minutes") or stop it, but it cannot give it a new prompt. Only you can, or the AI in a turn you sent. So nothing a website or a mail says can change what the chat does next time.
- **After the server was off,** an alarm that missed its time rings once, shortly after the server starts, then continues on its own rhythm. Missed turns are not made up.
- **The Feed.** A wake-up can post to your Feed if you let the AI post (see below), at most 10 posts a day per chat, and it cannot delete posts.
- **The token budget.** Wake-ups use tokens like any answer. A chat that wakes up often is the main reason to set a budget; see [Usage and the token budget](#usage-and-the-token-budget).
- **Old wake-ups are removed.** A chat that wakes up often would grow for ever, so only the newest wake-ups are kept: 300 per chat, a number you can change under **Server → Settings → Housekeeping**. Your own messages are never removed this way.

### Ideas for chats that work by themselves

| A chat called… | Its instructions | Its alarm |
|---|---|---|
| **Morning** | "You prepare my day. Be brief." | Every day at 7:30: "List the open tasks of this chat and what is due today." |
| **Inbox** (with a mail tool server only for this chat) | "You look after my inbox. Never send anything without asking." | Every 2 hours: "Check for new mail that needs an answer. Add a task for each, with the sender and the subject." |
| **Project news** | "You follow news about my project." | Every Monday at 9: "Search for news from the last week and post a summary with sources to my feed." |

## Feed: short posts in one place

The **Feed** is one page of short posts, newest first. It is where you see at a glance what happened and what was found, without opening every chat. Only you see it. Open **Feed** in the sidebar. The number next to it is how many posts you have not looked at yet.

The page shows only posts. Everything else is one click away in the row at the top.

| At the top | What it does |
|---|---|
| **Posts** | Your posts and the AI's, newest first. **Bin** appears next to it while you look at the bin |
| **All posts ▾** | Show only posts written by you, or only posts written by the AI in your chats |
| **Find a post…** | Search the text of posts and reports |
| **Settings** (the sliders button) | **AI access** (may the AI post), **More settings** (how long posts are kept, the models for pictures, voice and video), how the Feed works, and the bin |
| **New post** | Opens the box to write a post |

### Write and read posts

- **Post:** click **New post**, type, and click **Post**. A post is at most 500 characters.
- **Add a photo or drawing:** click **Add a photo or drawing** and choose a photo (PNG, JPEG, WebP or GIF, up to 10 MB) or an SVG drawing. You can also paste a picture or drop it on the box. A post with a picture needs no text. A photo takes the place of what AI would add.
- **Add a longer report:** open **Add a longer report** and write the details. They open behind **Read the full report**.
- **Let AI add:** when a picture, voice or video model is set up, you can ask for **A picture**, **Read it aloud** or **A video** with your post. The post appears at once; the picture, recording or video shows up on it by itself when it is ready.
- **Older posts:** the page shows the newest 20. Scroll down and 10 more load each time you reach the end.
- **New posts:** when a post arrives while you are reading, a button such as **3 new posts** appears at the top. Click it to see them. Nothing moves until you do.
- **Times:** the time on each post ("5 min ago", "Today 14:05") moves on by itself while the page is open.
- **Where it came from:** a post the AI wrote names the chat it came from; click the name to open that chat.

### Change, keep and delete

Open the **⋯** menu on a post.

- **Change the text:** edit the post and its report in place.
- **Keep / Stop keeping:** a kept post is never removed for being old (see below). It shows **Kept**.
- **Delete:** the post goes to the bin. Click **Undo** right away, or restore it later from the **Bin**.

The **Bin** holds deleted posts for 30 days. Open it from the settings button. There you restore a post, delete it for good, or click **Empty the bin**.

### Old posts are removed by themselves

Posts older than 30 days are removed for good, together with their pictures, recordings and videos. They do not go to the bin. This keeps the feed about what is happening now and stops old files from filling the disk.

- **Change the time:** open the settings button, then **More settings** → **How long posts are kept**. Choose 7 days up to 1 year, or **Never**.
- **Hold on to one post:** choose **Keep** in its **⋯** menu.
- A shorter time takes effect within the hour, also for posts already on your feed.

There are no likes, comments or follows.

### Let the AI post

Open the settings button, then **AI access**. The AI cannot post until you click **Let the AI post**. After that, in your chats:

- "Post a short summary of this to my feed."
- "Post this with a diagram of the steps."
- "What is on my feed about the invoice?"

A chat that works by its alarm posts the same way: say so in the alarm's prompt ("… and post the result to my feed"). Such a chat may add at most 10 posts a day and cannot delete posts. To keep one chat away from the Feed, switch **Feed** off in its **Tools** menu.

### What a post can carry

| Extra | Needs a model? | What it is |
|---|---|---|
| Report | No | A longer text behind **Read the full report** |
| Chart | No | Bars or a line, drawn from a few numbers the AI gives |
| Diagram | No | A picture the AI draws itself, for steps, timelines and how things connect |
| Your own photo or drawing | No | A file from your device, added when you write the post |
| Picture | A picture model | An image made from a description |
| Voice | A voice model | The text read aloud |
| Video | A video model | A short film made from a description. It takes minutes |

When the AI asks for a picture and its own model can see images, it looks at the finished picture once. If the picture does not show what was asked for, it is drawn a second time and the post says so.

### Pictures, voice and video: choosing the models

Each of the three needs its own kind of model. Add it under **Server → Providers** and set what it is for: **Pictures**, **Voice** or **Video**.

Then open the Feed's settings button, **More settings**, and look under **Pictures, voice and video**.

- **Pick a model for each kind.** **Automatic** uses the model of that kind you set up, and names it. If you have several, choose one. **Off** means no pictures, recordings or videos of that kind are made.
- **Voice name:** which voice the voice model speaks with. Leave it empty for the model's usual voice.
- **Limit:** up to 20 pictures, recordings and videos are made in a day, in the Feed and in chats together. Change the number under **Server → Settings → Feed**; 0 means no limit.

## Notifications and installing as an app

- **Notifications:** **Settings → Notifications → Enable on this device**. You are notified when:
  - an answer in one of your chats is ready or failed after you left the chat;
  - a tool needs your approval;
  - a chat woke up by its alarm and finished its work, or could not finish it;
  - the AI posted to your feed.

  Tapping a notification opens the exact place: the answer in its chat, the post in the Feed. Under **What to notify me about** you switch each kind on or off. You are never notified about the page you are looking at.
- **Install as an app:** use your browser's "Install" or "Add to Home Screen" option. On iPhone, add it to the Home Screen first, then enable notifications.

Both need the site to be served over `https://`.

## Your account

Knitnox has one account: the one you made on the set-up page. Under **Settings** you can change your username and your password (the current password is asked for, and a new password is typed twice), see how many tokens were used against the token budget, and **Log out everywhere**. Changing your password signs you out on your other devices.

**Forgot your password or username?** There is no e-mail reset. Open a terminal on the computer where Knitnox runs:

| Command | What it does |
|---|---|
| `knitnox account` | Shows your username |
| `knitnox reset-password NEW-PASSWORD` | Sets a new password and signs you out everywhere |
| `knitnox rename NEW-USERNAME` | Changes your username |

**Time zone.** The AI is told your local date and time, so "tomorrow" and "this evening" mean what you expect. Knitnox reads the time zone from your device. To fix it yourself, type it under **Settings → Account** (for example `Europe/Lisbon`) and untick **Set it from my device**.

## The Server pages

**Server** in the sidebar opens three pages. They hold what all your chats run on.

| Page | What you do there |
|---|---|
| **Providers** | Connect AI providers and choose their models |
| **Usage** | See the tokens and the estimated cost per model, and set the token budget |
| **Settings** | Limits, read-only links, backups, housekeeping, smart search for the memory, the system prompt |

### Providers

A provider is any service that speaks the OpenAI API, or a model on your own machine. All your chats use this one list.

1. Open **Server → Providers** and click **Add a provider**.
2. Type a name, the **Base URL** and the **API key**. A local server such as Ollama (`http://localhost:11434/v1`) needs no key. Keys are stored encrypted and never shown again.
3. Click **Fetch models from provider**, tick the ones you want, and click **Add selected**. Or type a model's name under **Add by name**.

Every model has a kind that says what it is for:

| Kind | Used for |
|---|---|
| **Chat** | Answering in chats. The chip next to it says whether it accepts images (**Images** or **Text only**); click it if the guess is wrong |
| **Embedding (memory search)** | Smart search in the memory. Which one is used is set under **Server → Settings** |
| **Pictures**, **Voice**, **Video** | Pictures in chats, reading aloud, and what a Feed post can carry |

The kind is guessed from the model's name when you add it. Change it in the list if it is wrong. A model or a whole provider can be disabled without deleting it.

### Usage and the token budget

**Server → Usage** shows the requests, the input and output tokens and the estimated cost, in total and by model, for today, 7 days, 30 days or all time.

The **token budget** is a limit on how many tokens all your chats together may use in a day or a month. It protects you from a bill that runs away, for example when an alarm rings often or a tool loops.

1. Under **Token budget**, type the number of tokens. **0 means no limit.**
2. Choose whether it is counted per **month** or per **day**.
3. Click **Save budget**.

When the budget is reached, the AI stops answering until the next day or month. The answer that failed says so: "the token budget for today is used up … raise it under Server → Usage". **Settings → Account** also shows how much is used.

### Settings

| Card | What it decides |
|---|---|
| **Network** | Whether tool servers may be on this computer or its local network. Leave it off if you run tool servers there. AI providers are never checked, so Ollama on the same machine always works |
| **Read-only links** | Whether read-only links to chats can be made at all |
| **Feed** | How many pictures, recordings and videos the AI may make in a day |
| **Queue, tools & capacity** | Queued messages per chat, tool steps per reply, retries, how many replies are written at once, how long a tool waits for your approval, when a silent model is given up on, and the longest time for one reply |
| **Backups** | How often a backup is made and how many are kept |
| **Housekeeping** | How long the usage log is kept, and how many alarm wake-ups per chat |
| **Long-term memory: smart search** | The embedding model for the memory of all chats |
| **Long chats (compaction)** | When a long chat is summarised, and with which model |
| **System prompt** | The text every chat's AI starts from |

Click **Save settings** at the bottom of the page after a change.

**Backups.** Knitnox makes a backup every day and keeps the newest seven. The **Backups** card shows when the last one ran and warns if it failed; **Back up now** makes one at once. A backup holds the database, the key that unlocks your saved API keys, and all uploaded files. Keep the backup folder on another disk than the data, or copy it elsewhere, so one broken disk cannot take both. If you update from a version of Knitnox that had several accounts, make a backup first and read "Update to a new version" in the [Install guide](/help/install).

**Housekeeping.** Old lines of the usage log, and the oldest alarm wake-ups of a chat that wakes up often, are removed after the limits on the **Housekeeping** card. Chats, the messages you wrote, memories, notes, tasks and posts are never removed this way.

## When something goes wrong

| What you see | What to do |
|---|---|
| "No models are available yet" | Click **Add an AI provider** and connect one under **Server → Providers** |
| "No model selected" or "model is disabled" | Click the model name at the top of the chat and pick another one, or enable the model under **Server → Providers** |
| "The token budget for today (or this month) is used up" | Wait for the next day or month, or raise the budget under **Server → Usage** |
| "Waiting for a free slot…" | Other chats are being answered first. It starts by itself |
| "Queue is full" | Wait for the AI to catch up, or remove a queued message |
| A tool card is waiting | Click **Allow once** or **Deny**. Unanswered cards are denied after a while |
| An alarm did not ring | Open **Note & alarm**. **Paused**: click **Switch on** (it pauses itself after three failed wake-ups; the chat says why). **Rings as soon as the chat is free**: an answer is still being written. Also check that the chat has a model |
| The AI at a wake-up did not know something | It does not read earlier messages when the alarm rings. Put what it needs in the alarm's prompt, the note or the chat's instructions |
| An answer stopped half way | Click **Retry** under it |
| "The provider stopped answering" or "the answer was cut off" | The AI provider went silent or hung up. What was written is kept. Click **Retry** |
| "Stopped after … minutes" | The answer took longer than the limit allows. Try a shorter request, or raise **Longest time for one reply** under **Server → Settings** |
| A tool server answers "this address is not allowed" | Its address is on this computer or its local network, and those are closed under **Server → Settings → Network**. Untick the box there if the server is yours |
| "Too many failed attempts" | Wait 15 minutes, then log in again |
| You forgot your password or username | See [Your account](#your-account) |
| Pages take very long to open | If you have many Knitnox tabs open, close some |

## Write down a problem or an idea

Open **Help → Issues** and click **Write down an issue**. Choose what kind it is (a bug, an idea or a question), give it a title, and say what you did, what you expected and what happened.

The list is your own, and only you see it. Add a note to an issue to say what was done or what to try next, mark it as done, reopen it, or delete it.
