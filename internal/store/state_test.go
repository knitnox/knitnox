package store

import (
	"database/sql"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"knitnox/internal/secret"
)

// Migration 019 on a database that still has agents, a Plan Book and one
// memory per person: an agent becomes a normal chat with its job, note, tasks,
// alarm and tools; every project with tasks becomes a chat; and nothing that
// was remembered is lost. Migration 020 then leaves the first account alone
// with all of it, the group included.
func TestMigrationToChatUnits(t *testing.T) {
	box, _ := secret.New("test")
	path := filepath.Join(t.TempDir(), "old.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	must := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	must(`CREATE TABLE schema_migrations (version TEXT PRIMARY KEY, applied_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP)`)
	files, _ := fs.Glob(migrationFS, "migrations/*.sql")
	sort.Strings(files)
	for _, f := range files {
		version := strings.TrimSuffix(filepath.Base(f), ".sql")
		if version >= "019" {
			break
		}
		body, _ := migrationFS.ReadFile(f)
		must(string(body))
		must(`INSERT INTO schema_migrations(version) VALUES (?)`, version)
	}
	headers, _ := box.Seal("Authorization: Bearer x")
	must(`INSERT INTO users(id, username, password_hash) VALUES (1, 'alice', 'x'), (2, 'bob', 'x')`)
	must(`INSERT INTO providers(id, name, base_url) VALUES (1, 'P', 'https://p.example/v1')`)
	must(`INSERT INTO models(id, provider_id, name) VALUES (7, 1, 'chatty')`)
	// Threads: 1 alice's chat, 2 a group, 3 and 4 her agents, 5 bob's chat.
	must(`INSERT INTO threads(id, owner_user_id, title, kind, model_id) VALUES
		(1, 1, 'Trip', 'chat', 7), (2, 1, 'Team', 'group', 7), (3, 1, 'New chat', 'chat', 7), (4, 1, 'New chat', 'chat', NULL), (5, 2, 'Bob', 'chat', NULL)`)
	must(`INSERT INTO thread_members(thread_id, user_id, role) VALUES (1, 1, 'owner'), (2, 1, 'owner'), (2, 2, 'member'), (3, 1, 'owner'), (4, 1, 'owner'), (5, 2, 'owner')`)
	must(`INSERT INTO agents(id, user_id, thread_id, name, instructions, notes, memory, schedule_minutes, only_with_tasks, next_run_at, enabled, use_memory, feed_access)
		VALUES (1, 1, 3, 'Watcher', 'Watch the news.', 'Skip sports.', 'Last seen: Monday.', 60, 1, '2030-01-01 08:00:00', 1, 1, 'post'),
		       (2, 1, 4, 'Helper', 'Help.', '', '', 0, 0, NULL, 0, 0, 'none')`)
	must(`INSERT INTO agent_tasks(agent_id, title, details, status, result, created_by) VALUES
		(1, 'Read the paper', 'front page', 'pending', '', 'user'),
		(1, 'Check prices', '', 'done', 'all the same', 'chat'),
		(1, 'Call the bank', '', 'failed', 'nobody answered', 'agent'),
		(1, 'Dropped', '', 'cancelled', '', 'user')`)
	must(`INSERT INTO runs(id, thread_id, author_user_id, status) VALUES (1, 3, 1, 'done'), (2, 1, 1, 'done')`)
	must(`INSERT INTO messages(thread_id, run_id, author_user_id, role, content) VALUES (3, 1, 1, 'user', 'Scheduled run.'), (1, 2, 1, 'user', 'hello')`)
	// Servers: 1 and 2 are alice's shared ones (the agent may use only 1), 3 belongs to the agent, 4 to the group.
	must(`INSERT INTO mcp_servers(id, user_id, name, url, headers_enc) VALUES (1, 1, 'Mail', 'https://mail.example/mcp', ?), (2, 1, 'Files', 'https://files.example/mcp', ?)`, headers, headers)
	must(`INSERT INTO mcp_servers(id, user_id, name, url, headers_enc, agent_id) VALUES (3, 1, 'News', 'https://news.example/mcp', ?, 1)`, headers)
	must(`INSERT INTO mcp_servers(id, user_id, name, url, headers_enc, group_id) VALUES (4, 1, 'Wiki', 'https://wiki.example/mcp', ?, 2)`, headers)
	must(`INSERT INTO agent_mcp(agent_id, mcp_server_id) VALUES (1, 1)`)
	must(`INSERT INTO thread_agents(thread_id, agent_id) VALUES (1, 1)`)
	must(`INSERT INTO thread_tools_off(thread_id, key) VALUES (1, 'plan'), (1, 'agents'), (1, 'memory')`)
	must(`INSERT INTO feed_posts(id, user_id, body, created_by, actor_name, agent_id) VALUES (1, 1, 'Found something.', 'agent', 'Watcher', 1), (2, 1, 'Mine.', 'user', '', NULL)`)
	// Plan Book: one project with tasks, one without, and loose tasks.
	must(`INSERT INTO plan_settings(user_id, enabled) VALUES (1, 1)`)
	must(`INSERT INTO plan_projects(id, user_id, name, name_key, notes) VALUES (1, 1, 'Move house', 'move house', 'By March.'), (2, 1, 'Empty', 'empty', '')`)
	must(`INSERT INTO plan_tasks(id, user_id, project_id, title, notes, status, due_date, created_by, source_thread_id, deleted_at) VALUES
		(1, 1, 1, 'Book a van', 'a big one', 'doing', '2030-02-01', 'ai', 1, NULL),
		(2, 1, 1, 'Pack books', '', 'done', '', 'user', NULL, NULL),
		(3, 1, 1, 'In the bin', '', 'todo', '', 'user', NULL, '2026-01-01 00:00:00'),
		(4, 1, NULL, 'Buy tickets', '', 'todo', '', 'ai', 1, NULL),
		(5, 1, NULL, 'Water plants', '', 'todo', '', 'user', NULL, NULL),
		(6, 1, NULL, 'Team task', '', 'todo', '', 'user', 2, NULL)`)
	must(`INSERT INTO plan_log(task_id, actor, action) VALUES (1, 'ai', 'added it')`)
	// Memory: alice has her own and the group has one; bob has none.
	must(`INSERT INTO memory_settings(user_id, enabled) VALUES (1, 1)`)
	must(`INSERT INTO memories(id, user_id, group_id, content, source, source_thread_id, pinned) VALUES
		(1, 1, 0, 'Sam works at Acme Bakery.', 'ai', 1, 1), (2, 1, 2, 'The team ships on Friday.', 'ai', 2, 0)`)
	must(`INSERT INTO memory_entities(id, user_id, group_id, name, name_key) VALUES (1, 1, 0, 'Sam', 'sam'), (2, 1, 0, 'Acme Bakery', 'acme bakery'), (3, 1, 2, 'Team', 'team')`)
	must(`INSERT INTO memory_mentions(memory_id, entity_id) VALUES (1, 1), (1, 2), (2, 3)`)
	must(`INSERT INTO memory_relations(user_id, group_id, memory_id, subject_id, predicate, object_id) VALUES (1, 0, 1, 1, 'works at', 2)`)
	must(`INSERT INTO memories_fts(rowid, content, about) VALUES (1, 'Sam works at Acme Bakery.', 'Sam · Acme Bakery'), (2, 'The team ships on Friday.', 'Team')`)
	db.Close()

	s, err := Open(path, box)
	if err != nil {
		t.Fatalf("opening the old database: %v", err)
	}
	defer s.Close()
	titled := func(title string) *Thread {
		t.Helper()
		var id int64
		if err := s.DB.QueryRow(`SELECT id FROM threads WHERE owner_user_id = 1 AND title = ?`, title).Scan(&id); err != nil {
			t.Fatalf("no chat called %q: %v", title, err)
		}
		th, _ := s.ThreadByID(id)
		return th
	}

	// The agent is a chat now.
	w, _ := s.ThreadByID(3)
	if w.Title != "Watcher" || w.Instructions != "Watch the news.\n\nSkip sports." || w.Note != "Last seen: Monday." {
		t.Fatalf("the agent's chat = %+v", w)
	}
	if h, _ := s.ThreadByID(4); h.Title != "Helper" || h.Instructions != "Help." || h.Note != "" {
		t.Fatalf("the second agent's chat = %+v", h)
	}
	tasks, err := s.ListTasks(3, false, 50)
	if err != nil || len(tasks) != 3 {
		t.Fatalf("the agent's tasks = %+v, %v", tasks, err)
	}
	if tasks[0].Title != "Read the paper" || tasks[0].Status != TaskTodo || tasks[0].Notes != "front page" || tasks[0].CreatedBy != ByUser {
		t.Fatalf("the open task = %+v", tasks[0])
	}
	for _, k := range tasks[1:] {
		want := map[string]string{"Check prices": "Result: all the same", "Call the bank": "Failed: nobody answered"}[k.Title]
		if k.Status != TaskDone || k.Notes != want || k.CreatedBy != ByAI {
			t.Fatalf("a finished task = %+v, want notes %q", k, want)
		}
	}
	al, err := s.AlarmFor(3)
	if err != nil || al == nil || al.WakeAt != "2030-01-01 08:00:00" || al.RepeatMinutes != 60 || al.Paused || al.OwnerUserID != 1 ||
		!strings.Contains(al.Prompt, "open tasks") || !strings.Contains(al.Prompt, "no open task") {
		t.Fatalf("the agent's alarm = %+v, %v", al, err)
	}
	if al, _ := s.AlarmFor(4); al != nil {
		t.Fatalf("an agent without a schedule got an alarm: %+v", al)
	}
	var kind string
	s.DB.QueryRow(`SELECT kind FROM runs WHERE id = 1`).Scan(&kind)
	if kind != RunAlarm {
		t.Fatalf("the agent's old run is of kind %q", kind)
	}
	s.DB.QueryRow(`SELECT kind FROM runs WHERE id = 2`).Scan(&kind)
	if kind != RunChat {
		t.Fatalf("a chat's run is of kind %q", kind)
	}
	// Tools: its own server is the chat's own, the shared one it could not use is off.
	own, _ := s.ListThreadServers(3)
	if len(own) != 1 || own[0].Name != "News" || own[0].Headers != "Authorization: Bearer x" {
		t.Fatalf("the chat's own servers = %+v", own)
	}
	if shared, _ := s.ListMCPServers(1); len(shared) != 2 {
		t.Fatalf("alice's own servers = %+v", shared)
	}
	off := s.ThreadToolsOff(3)
	if off[ToolServerKey(1)] || !off[ToolServerKey(2)] || off[ToolFeed] || off[ToolChats] || !off[ToolPictures] {
		t.Fatalf("switches of the first agent's chat = %v", off)
	}
	if used, _ := s.ThreadMCPServers(w); len(used) != 3 { // off-switches are applied by the engine, not here
		t.Fatalf("servers within reach of the chat = %+v", used)
	}
	if off := s.ThreadToolsOff(4); !off[ToolFeed] || !off[ToolChats] || !off[ToolServerKey(1)] || !off[ToolServerKey(2)] {
		t.Fatalf("switches of the second agent's chat = %v", off)
	}
	if off := s.ThreadToolsOff(1); len(off) != 2 || !off[ToolMemory] || !off[ToolChats] {
		t.Fatalf("switches of the chat = %v", off)
	}
	if g, _ := s.ListThreadServers(2); len(g) != 1 || g[0].Name != "Wiki" {
		t.Fatalf("the group's servers = %+v", g)
	}
	posts, _, err := s.ListFeed(1, FeedFilter{View: FeedViewMine, Limit: 10})
	if err != nil || len(posts) != 2 {
		t.Fatalf("feed = %+v, %v", posts, err)
	}
	for _, p := range posts {
		if p.ID == 1 && (p.CreatedBy != FeedByAI || p.SourceThreadID != 3 || p.SourceTitle != "Watcher") {
			t.Fatalf("the agent's post = %+v", p)
		}
	}

	// The Plan Book.
	move := titled("Move house")
	if move.Note != "By March." || !move.ModelID.Valid || move.ModelID.Int64 != 7 {
		t.Fatalf("the project's chat = %+v", move)
	}
	pt, _ := s.ListTasks(move.ID, false, 50)
	if len(pt) != 2 || pt[0].Title != "Book a van" || pt[0].Status != TaskDoing || pt[0].Due != "2030-02-01" || pt[0].Notes != "a big one" || pt[1].Title != "Pack books" || pt[1].Status != TaskDone {
		t.Fatalf("the project's tasks = %+v", pt)
	}
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM threads WHERE title = 'Empty'`).Scan(&n)
	if n != 0 {
		t.Fatal("a project without tasks became a chat")
	}
	if trip, _ := s.ListTasks(1, false, 50); len(trip) != 1 || trip[0].Title != "Buy tickets" {
		t.Fatalf("the task made in a chat = %+v", trip)
	}
	rest, _ := s.ListTasks(titled("Tasks from the Plan Book").ID, false, 50)
	if len(rest) != 2 || rest[0].Title != "Water plants" || rest[1].Title != "Team task" {
		t.Fatalf("the loose tasks = %+v", rest)
	}
	if g, _ := s.ListTasks(2, false, 50); len(g) != 0 {
		t.Fatalf("a personal task went to a group: %+v", g)
	}

	// Memory.
	earlier := titled("Earlier memory")
	m, err := s.MemoryByID(ThreadMemory(earlier), 1)
	if err != nil || len(m.Entities) != 2 || len(m.Relations) != 1 || m.SourceThreadID != 1 || m.ThreadTitle != "Earlier memory" {
		t.Fatalf("alice's memory = %+v, %v", m, err)
	}
	group, _ := s.ThreadByID(2)
	if gm, err := s.MemoryByID(ThreadMemory(group), 2); err != nil || len(gm.Entities) != 1 {
		t.Fatalf("the group's memory = %+v, %v", gm, err)
	}
	// The group is one of her chats now (020), so all chats together find both.
	if hits, _ := s.SearchMemoryText(AllChats(1), "friday bakery", 5); len(hits) != 2 {
		t.Fatalf("alice's chats together find %+v", hits)
	}
	s.DB.QueryRow(`SELECT COUNT(*) FROM threads WHERE owner_user_id != 1`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d chats of the other account are left", n)
	}

	// The old tables are gone and nothing points into the void.
	for _, table := range []string{"agent_tasks", "agent_mcp", "thread_agents", "store_agents", "plan_tasks", "plan_projects", "plan_log", "plan_settings"} {
		s.DB.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = ?`, table).Scan(&n)
		if n != 0 {
			t.Errorf("table %s is still there", table)
		}
	}
	s.DB.QueryRow(`SELECT COUNT(*) FROM agents`).Scan(&n)
	if n != 0 {
		t.Errorf("%d agents left", n)
	}
	s.DB.QueryRow(`SELECT COUNT(*) FROM pragma_foreign_key_check`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d broken references after the migration", n)
	}
	// The app still writes where the old tables were referenced.
	if _, err := s.CreateFeedPost(1, FeedPostInput{Body: "After the move."}, FeedActor{Kind: FeedByAI, ThreadID: 3}); err != nil {
		t.Fatalf("posting to the feed: %v", err)
	}
	if err := s.CreateThreadMCPServer(w, "More", "https://more.example/mcp", "", ApprovalAuto); err != nil {
		t.Fatalf("adding a server to a chat: %v", err)
	}
	// Deleting the chat takes its memory, tasks and alarm along.
	if err := s.DeleteThread(earlier.ID); err != nil {
		t.Fatal(err)
	}
	if st := s.MemoryStats(AllChats(1), ""); st.Memories != 1 || st.Entities != 1 || st.Relations != 0 { // what the former group keeps
		t.Fatalf("memory left after its chat was deleted: %+v", st)
	}
	if err := s.DeleteThread(3); err != nil {
		t.Fatal(err)
	}
	s.DB.QueryRow(`SELECT (SELECT COUNT(*) FROM thread_tasks WHERE thread_id = 3) + (SELECT COUNT(*) FROM thread_alarms WHERE thread_id = 3)
		+ (SELECT COUNT(*) FROM mcp_servers WHERE thread_id = 3)`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d rows left of a deleted chat", n)
	}
}

func TestTasks(t *testing.T) {
	st, _ := testStore(t)
	u, _ := st.CreateOwner("alice", "h")
	chat, _ := st.CreateThread(u, 0)
	other, _ := st.CreateThread(u, 0)

	if _, err := st.CreateTask(chat, "   ", "", "", ByUser); err != ErrTaskTitle {
		t.Fatalf("a task without a title: %v", err)
	}
	if _, err := st.CreateTask(chat, "Pay rent", "", "next week", ByUser); err != ErrTaskDue {
		t.Fatalf("a task with a bad date: %v", err)
	}
	later, _ := st.CreateTask(chat, "Pay  rent", "", "2030-03-01", ByAI)
	sooner, _ := st.CreateTask(chat, "Call Sam", "about the van", "2030-01-15", ByUser)
	undated, _ := st.CreateTask(chat, "Tidy up", "", "", ByUser)
	st.CreateTask(other, "Elsewhere", "", "", ByUser)

	list, err := st.ListTasks(chat, false, 50)
	if err != nil || len(list) != 3 || list[0].ID != sooner || list[1].ID != later || list[2].ID != undated {
		t.Fatalf("order by due date: %+v, %v", list, err)
	}
	if list[1].Title != "Pay rent" || list[1].CreatedBy != ByAI || !list[1].Open() {
		t.Fatalf("task = %+v", list[1])
	}
	doing, done, bad := TaskDoing, TaskDone, "later"
	if err := st.UpdateTask(chat, undated, TaskPatch{Status: &doing}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateTask(chat, sooner, TaskPatch{Status: &done}); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateTask(chat, later, TaskPatch{Status: &bad}); err != ErrTaskStatus {
		t.Fatalf("a status that does not exist: %v", err)
	}
	if err := st.UpdateTask(other, later, TaskPatch{Status: &done}); err != ErrNotFound {
		t.Fatalf("changing a task through another chat: %v", err)
	}
	list, _ = st.ListTasks(chat, false, 50)
	if list[0].ID != undated || list[1].ID != later || list[2].ID != sooner {
		t.Fatalf("what is being worked on comes first, what is done last: %+v", list)
	}
	if open, _ := st.ListTasks(chat, true, 50); len(open) != 2 {
		t.Fatalf("open tasks: %+v", open)
	}
	if open, fin := st.TaskCounts(chat); open != 2 || fin != 1 {
		t.Fatalf("counts = %d open, %d done", open, fin)
	}
	if err := st.DeleteTask(other, later); err != ErrNotFound {
		t.Fatalf("deleting a task through another chat: %v", err)
	}
	if n, err := st.ClearDoneTasks(chat); err != nil || n != 1 {
		t.Fatalf("cleared %d (%v)", n, err)
	}
	if err := st.SetThreadNote(chat, "  Budget: 400.  "); err != nil {
		t.Fatal(err)
	}
	if th, _ := st.ThreadByID(chat); th.Note != "Budget: 400." {
		t.Fatalf("note = %q", th.Note)
	}
}

func TestAlarms(t *testing.T) {
	st, _ := testStore(t)
	u, _ := st.CreateOwner("alice", "h")
	chat, _ := st.CreateThread(u, 0)
	other, _ := st.CreateThread(u, 0)
	soon := time.Now().Add(time.Hour)

	if err := st.SetAlarm(chat, soon, "  ", 0, ByUser); err != ErrAlarmPrompt {
		t.Fatalf("an alarm without a prompt: %v", err)
	}
	if err := st.SetAlarm(chat, time.Now().Add(-time.Minute), "Look.", 0, ByUser); err != ErrAlarmTime {
		t.Fatalf("an alarm in the past: %v", err)
	}
	if err := st.SetAlarm(9999, soon, "Look.", 0, ByUser); err != ErrNotFound {
		t.Fatalf("an alarm in a chat that does not exist: %v", err)
	}
	if a, err := st.AlarmFor(chat); a != nil || err != nil {
		t.Fatalf("a chat without an alarm: %+v, %v", a, err)
	}
	if err := st.SetAlarm(chat, soon, "Check the weather.", 2, ByAI); err != nil {
		t.Fatal(err)
	}
	a, _ := st.AlarmFor(chat)
	if a == nil || a.Prompt != "Check the weather." || a.RepeatMinutes != AlarmMinRepeat || a.SetBy != ByAI || a.Paused || a.OwnerUserID != u ||
		a.When().Unix() != soon.Unix() {
		t.Fatalf("alarm = %+v", a)
	}
	list, _ := st.ListThreadsForUser(u)
	for _, th := range list {
		if want := map[int64]string{chat: AlarmOn, other: ""}[th.ID]; th.Alarm != want {
			t.Fatalf("chat %d shows alarm %q, want %q", th.ID, th.Alarm, want)
		}
	}
	if due, _ := st.DueAlarms(Now()); len(due) != 0 {
		t.Fatalf("due too early: %+v", due)
	}
	due, _ := st.DueAlarms(FormatTime(soon.Add(time.Minute)))
	if len(due) != 1 || due[0].ThreadID != chat {
		t.Fatalf("due = %+v", due)
	}
	// Three failed wake-ups in a row pause it; one that worked in between starts the count again.
	for i, step := range []struct{ ok, paused bool }{{false, false}, {false, false}, {true, false}, {false, false}, {false, false}, {false, true}} {
		paused, err := st.AlarmResult(chat, step.ok)
		if err != nil || paused != step.paused {
			t.Fatalf("step %d: paused %v (%v), want %v", i, paused, err, step.paused)
		}
	}
	if due, _ := st.DueAlarms(FormatTime(soon.Add(time.Minute))); len(due) != 0 {
		t.Fatalf("a paused alarm is due: %+v", due)
	}
	if list, _ := st.ListThreadsForUser(u); list[0].Alarm != AlarmPaused && list[1].Alarm != AlarmPaused {
		t.Fatalf("the list does not show the pause: %+v", list)
	}
	if err := st.PauseAlarm(chat, false); err != nil {
		t.Fatal(err)
	}
	if a, _ := st.AlarmFor(chat); a.Paused || a.Fails != 0 {
		t.Fatalf("switched back on: %+v", a)
	}
	if had, err := st.DeleteAlarm(chat); err != nil || !had {
		t.Fatalf("delete: %v %v", had, err)
	}
	if err := st.PauseAlarm(chat, true); err != ErrNotFound {
		t.Fatalf("pausing an alarm that is gone: %v", err)
	}
}
