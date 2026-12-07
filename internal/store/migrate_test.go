package store

import (
	"database/sql"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"knitnox/internal/secret"
)

// oldDatabase builds a database as it was before the migration named before
// ("015"), lets seed fill it, and opens it with today's code, which runs the
// remaining migrations.
func oldDatabase(t *testing.T, before string, seed func(must func(q string, args ...any), box *secret.Box)) *Store {
	t.Helper()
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
		if version >= before {
			break
		}
		body, _ := migrationFS.ReadFile(f)
		must(string(body))
		must(`INSERT INTO schema_migrations(version) VALUES (?)`, version)
	}
	seed(must, box)
	db.Close()

	s, err := Open(path, box)
	if err != nil {
		t.Fatalf("opening the old database: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func brokenReferences(t *testing.T, s *Store) {
	t.Helper()
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM pragma_foreign_key_check`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d broken references after the migration", n)
	}
}

// A database from before groups existed, with two people: the older account
// becomes the owner and keeps everything it had. The chat it shared with the
// other person is an ordinary chat of its own now, with its tool server; its
// memory came through the rebuild of the memory tables (015) and the move
// into a chat (019). The other account is gone.
func TestMigrationFromBeforeGroups(t *testing.T) {
	s := oldDatabase(t, "015", func(must func(q string, args ...any), box *secret.Box) {
		headers, _ := box.Seal("Authorization: Bearer x")
		must(`INSERT INTO users(id, username, password_hash) VALUES (1, 'alice', 'x'), (2, 'bob', 'x')`)
		must(`INSERT INTO threads(id, owner_user_id, title) VALUES (1, 1, 'Mine'), (2, 1, 'Ours')`)
		must(`INSERT INTO thread_members(thread_id, user_id, role) VALUES (1, 1, 'owner'), (2, 1, 'owner'), (2, 2, 'member')`)
		must(`INSERT INTO thread_invites(token, thread_id, created_by, expires_at) VALUES ('to-mine', 1, 1, '2999-01-01 00:00:00'), ('to-ours', 2, 1, '2999-01-01 00:00:00')`)
		must(`INSERT INTO mcp_servers(id, user_id, name, url, headers_enc, approval) VALUES (1, 1, 'Mail', 'https://mail.example/mcp', ?, 'ask')`, headers)
		must(`INSERT INTO thread_mcp(thread_id, mcp_server_id) VALUES (2, 1)`)
		must(`INSERT INTO thread_tools_off(thread_id, key) VALUES (1, 'plan'), (2, 'memory')`)
		must(`INSERT INTO memories(id, user_id, content, source, pinned) VALUES (1, 1, 'Sam works at Acme Bakery.', 'ai', 1), (2, 2, 'Bob likes rye.', 'user', 0)`)
		must(`INSERT INTO memory_entities(id, user_id, name, name_key) VALUES (1, 1, 'Sam', 'sam'), (2, 1, 'Acme Bakery', 'acme bakery'), (3, 2, 'Sam', 'sam')`)
		must(`INSERT INTO memory_mentions(memory_id, entity_id) VALUES (1, 1), (1, 2), (2, 3)`)
		must(`INSERT INTO memory_relations(user_id, memory_id, subject_id, predicate, object_id) VALUES (1, 1, 1, 'works at', 2)`)
		must(`INSERT INTO memories_fts(rowid, content, about) VALUES (1, 'Sam works at Acme Bakery.', 'Sam · Acme Bakery'), (2, 'Bob likes rye.', 'Sam')`)
	})

	if n, _ := s.CountUsers(); n != 1 {
		t.Fatalf("%d accounts left, want the owner alone", n)
	}
	if o, err := s.Owner(); err != nil || o.Username != "alice" {
		t.Fatalf("owner = %+v, %v", o, err)
	}
	mine, _ := s.ThreadByID(1)
	ours, err := s.ThreadByID(2)
	if err != nil || mine.OwnerUserID != 1 || ours.OwnerUserID != 1 {
		t.Fatalf("chats: mine %+v, ours %+v, %v", mine, ours, err)
	}
	// The server ticked for the shared chat was copied to it, key and all; the owner keeps theirs.
	gs, err := s.ListThreadServers(2)
	if err != nil || len(gs) != 1 || gs[0].URL != "https://mail.example/mcp" || gs[0].Headers != "Authorization: Bearer x" || !gs[0].Asks() || gs[0].ThreadID != 2 {
		t.Fatalf("the chat's own servers = %+v, %v", gs, err)
	}
	if own, _ := s.ListMCPServers(1); len(own) != 1 || own[0].ID != 1 {
		t.Fatalf("the owner's servers = %+v", own)
	}
	if used, _ := s.ThreadMCPServers(ours); len(used) != 2 { // the owner's and the chat's own
		t.Fatalf("the chat uses %+v", used)
	}
	if off := s.ThreadToolsOff(2); len(off) != 0 {
		t.Errorf("switches of the shared chat: %v", off)
	}
	if off := s.ThreadToolsOff(1); len(off) != 0 {
		t.Errorf("the switch of the Plan Book, which is gone, is still there: %v", off)
	}

	// Memory came through the rebuild, and now belongs to a chat of the owner.
	var id int64
	if err := s.DB.QueryRow(`SELECT id FROM threads WHERE owner_user_id = 1 AND title = 'Earlier memory'`).Scan(&id); err != nil {
		t.Fatalf("no chat for the earlier memory: %v", err)
	}
	th, _ := s.ThreadByID(id)
	alice := ThreadMemory(th)
	m, err := s.MemoryByID(alice, 1)
	if err != nil || len(m.Entities) != 2 || len(m.Relations) != 1 || m.Relations[0].Subject != "Sam" || m.Relations[0].Object != "Acme Bakery" {
		t.Fatalf("alice's memory = %+v, %v", m, err)
	}
	if hits, _ := s.SearchMemoryText(alice, "bakery", 5); len(hits) != 1 {
		t.Fatalf("word search after the migration: %+v", hits)
	}
	if st := s.MemoryStats(alice, ""); st.Memories != 1 || st.Entities != 2 || st.Relations != 1 {
		t.Fatalf("alice's numbers = %+v", st)
	}
	if hits, _ := s.SearchMemoryText(AllChats(1), "bakery", 5); len(hits) != 1 {
		t.Fatalf("alice's chats together find %+v", hits)
	}
	// Bob's memory left with bob.
	var n int
	s.DB.QueryRow(`SELECT (SELECT COUNT(*) FROM memories) + (SELECT COUNT(*) FROM threads WHERE owner_user_id = 2)`).Scan(&n)
	if n != 1 {
		t.Fatalf("%d memories and chats of the other account left, want alice's one memory", n)
	}

	// A chat has things of its own: "Sam" can exist here next to the one above.
	launch, err := s.CreateMemory(ThreadMemory(ours), MemoryInput{Content: "Sam leads the launch.", About: []string{"Sam"}, Source: MemoryFromAI})
	if err != nil {
		t.Fatalf("a memory about a name another chat also has: %v", err)
	}
	if st := s.MemoryStats(ThreadMemory(ours), ""); st.Memories != 1 || st.Entities != 1 {
		t.Fatalf("the chat's numbers = %+v", st)
	}
	if st := s.MemoryStats(alice, ""); st.Memories != 1 || st.Entities != 2 {
		t.Fatalf("the other chat's numbers changed: %+v", st)
	}
	// What was a group is one of the owner's chats: all chats together can read it.
	if _, err := s.MemoryByID(AllChats(1), launch); err != nil {
		t.Fatalf("the former group's memory is not readable from the other chats: %v", err)
	}
	if _, err := s.CreateMemory(AllChats(1), MemoryInput{Content: "Saved nowhere."}); err != ErrReadOnlyMemory {
		t.Fatalf("saving to all chats at once: %v", err)
	}
	// Deleting a memory drops the things nothing mentions any more, and only that chat's.
	if err := s.DeleteMemory(alice, 1); err != nil {
		t.Fatal(err)
	}
	if st := s.MemoryStats(ThreadMemory(ours), ""); st.Entities != 1 {
		t.Fatalf("deleting a memory removed another chat's things: %+v", st)
	}
	brokenReferences(t, s)
}

// Migration 020 on a database of several people: the oldest admin who can
// sign in becomes the owner. A group they were in becomes one of their chats
// and says who wrote what; other people's chats, groups, providers and posts
// are gone; the owner's own providers join the one list.
func TestMigrationToSingleUser(t *testing.T) {
	s := oldDatabase(t, "020", func(must func(q string, args ...any), box *secret.Box) {
		headers, _ := box.Seal("Authorization: Bearer x")
		// 1 is the oldest account, 2 the oldest admin but blocked, 3 the owner-to-be.
		must(`INSERT INTO users(id, username, password_hash, role, disabled) VALUES
			(1, 'sam', 'x', 'user', 0), (2, 'zed', 'x', 'admin', 1), (3, 'alice', 'x', 'admin', 0), (4, 'bob', 'x', 'user', 0)`)
		must(`INSERT INTO sessions(token_hash, user_id, csrf, expires_at) VALUES ('a', 3, 'c', '2999-01-01 00:00:00'), ('b', 4, 'c', '2999-01-01 00:00:00')`)
		must(`INSERT INTO quotas(user_id, period, token_limit) VALUES (3, 'daily', 5000), (4, 'monthly', 100)`)
		must(`INSERT INTO providers(id, owner_user_id, name, base_url) VALUES
			(1, NULL, 'Shared', 'https://shared.example/v1'), (2, 3, 'Alice own', 'https://alice.example/v1'), (3, 4, 'Bob own', 'https://bob.example/v1')`)
		must(`INSERT INTO models(id, provider_id, name) VALUES (1, 1, 'shared-chat'), (2, 2, 'alice-chat'), (3, 3, 'bob-chat')`)
		// 1 alice's chat, 2 a group of bob's with alice in it, 3 a group without her, 4 bob's chat, 5 alice's own group.
		must(`INSERT INTO threads(id, owner_user_id, title, kind, model_id) VALUES
			(1, 3, 'Trip', 'chat', 2), (2, 4, 'Team', 'group', 1), (3, 1, 'Others', 'group', 1), (4, 4, 'Bob', 'chat', 3), (5, 3, 'Family', 'group', 1)`)
		must(`INSERT INTO thread_members(thread_id, user_id, role, pinned, archived) VALUES
			(1, 3, 'owner', 1, 0), (2, 4, 'owner', 1, 0), (2, 3, 'member', 0, 1), (2, 1, 'viewer', 0, 0),
			(3, 1, 'owner', 0, 0), (3, 4, 'member', 0, 0), (4, 4, 'owner', 0, 0), (5, 3, 'owner', 0, 0), (5, 4, 'member', 0, 0)`)
		must(`INSERT INTO thread_invites(token, thread_id, created_by, expires_at) VALUES ('to-team', 2, 4, '2999-01-01 00:00:00')`)
		must(`INSERT INTO thread_groups(thread_id, group_id) VALUES (1, 2)`)
		must(`INSERT INTO group_settings(thread_id, embed_provider_id, embed_model) VALUES (2, 3, 'bob-embed')`)
		must(`INSERT INTO runs(id, thread_id, author_user_id, status) VALUES (1, 2, 4, 'done'), (2, 2, 3, 'done'), (3, 1, 3, 'done'), (4, 3, 1, 'done')`)
		must(`INSERT INTO messages(id, thread_id, run_id, author_user_id, role, content) VALUES
			(1, 2, 1, 4, 'user', 'Do we ship on Friday?'), (2, 2, 1, NULL, 'assistant', 'Yes.'), (3, 2, 2, 3, 'user', 'Good.'),
			(4, 1, 3, 3, 'user', 'hello'), (5, 3, 4, 1, 'user', 'private talk')`)
		must(`INSERT INTO thread_tasks(thread_id, title) VALUES (2, 'Write the notes'), (3, 'Gone')`)
		must(`INSERT INTO mcp_servers(id, user_id, name, url, headers_enc, thread_id) VALUES
			(1, 3, 'Mail', 'https://mail.example/mcp', ?, NULL), (2, 4, 'Bobs', 'https://bob.example/mcp', ?, NULL), (3, 4, 'Wiki', 'https://wiki.example/mcp', ?, 2)`, headers, headers, headers)
		must(`INSERT INTO memories(id, user_id, thread_id, content, source, said_by) VALUES
			(1, 3, 1, 'The trip is in May.', 'ai', NULL), (2, 4, 2, 'The team ships on Friday.', 'ai', 4), (3, 1, 3, 'Others know this.', 'ai', 1)`)
		must(`INSERT INTO memory_entities(id, user_id, thread_id, name, name_key) VALUES (1, 4, 2, 'Team', 'team'), (2, 4, 2, 'Friday', 'friday')`)
		must(`INSERT INTO memory_mentions(memory_id, entity_id) VALUES (2, 1), (2, 2)`)
		must(`INSERT INTO memory_relations(user_id, thread_id, memory_id, subject_id, predicate, object_id) VALUES (4, 2, 2, 1, 'ships on', 2)`)
		must(`INSERT INTO memories_fts(rowid, content, about) VALUES (1, 'The trip is in May.', ''), (2, 'The team ships on Friday.', 'Team · Friday'), (3, 'Others know this.', '')`)
		must(`INSERT INTO memory_settings(user_id, enabled, embed_provider_id, embed_model, embed_dimensions) VALUES (3, 1, 2, 'alice-embed', 256), (4, 1, 3, 'bob-embed', 0)`)
		must(`INSERT INTO feed_posts(id, user_id, body, visibility) VALUES (1, 3, 'For everyone.', 'public'), (2, 4, 'Bob says.', 'public')`)
		must(`INSERT INTO audit_log(actor_id, actor_name, action) VALUES (3, 'alice', 'settings.save')`)
		must(`INSERT INTO settings(key, value) VALUES ('allow_signup', '1'), ('feed_public', '1'), ('audit_keep_days', '30'),
			('embed_provider_id', '1'), ('embed_model', 'shared-embed'), ('queue_max', '7')`)
	})

	if n, _ := s.CountUsers(); n != 1 {
		t.Fatalf("%d accounts left", n)
	}
	owner, err := s.Owner()
	if err != nil || owner.ID != 3 || owner.Username != "alice" {
		t.Fatalf("owner = %+v, %v", owner, err)
	}
	if _, err := s.CreateOwner("eve", "h"); err != ErrOwnerExists {
		t.Fatalf("a second account: %v", err)
	}
	if q, _ := s.QuotaFor(3); q.TokenLimit != 5000 || q.Period != "daily" {
		t.Fatalf("the owner's token budget = %+v", q)
	}

	// Chats: her own, and the two groups she was in. Pinned and archived are hers.
	list, err := s.ListThreadsForUser(3)
	if err != nil || len(list) != 3 {
		t.Fatalf("chats = %+v, %v", list, err)
	}
	for _, it := range list {
		want := map[int64][2]bool{1: {true, false}, 2: {false, true}, 5: {false, false}}[it.ID]
		if it.Pinned != want[0] || it.Archived != want[1] {
			t.Fatalf("chat %d %q: pinned %v archived %v", it.ID, it.Title, it.Pinned, it.Archived)
		}
	}
	team, err := s.ThreadByID(2)
	if err != nil || team.OwnerUserID != 3 || team.Title != "Team" {
		t.Fatalf("the group she was in = %+v, %v", team, err)
	}
	for _, gone := range []int64{3, 4} {
		if _, err := s.ThreadByID(gone); err != ErrNotFound {
			t.Fatalf("chat %d of other people is still there: %v", gone, err)
		}
	}
	content := func(id int64) (text string, author sql.NullInt64) {
		t.Helper()
		if err := s.DB.QueryRow(`SELECT content, author_user_id FROM messages WHERE id = ?`, id).Scan(&text, &author); err != nil {
			t.Fatalf("message %d: %v", id, err)
		}
		return
	}
	for id, want := range map[int64]string{1: "[bob]: Do we ship on Friday?", 2: "Yes.", 3: "[alice]: Good.", 4: "hello"} {
		got, author := content(id)
		if got != want {
			t.Errorf("message %d = %q, want %q", id, got, want)
		}
		if id != 2 && (!author.Valid || author.Int64 != 3) {
			t.Errorf("message %d is written by %v, want the owner", id, author)
		}
	}
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM messages`).Scan(&n)
	if n != 4 {
		t.Fatalf("%d messages left, want 4", n)
	}
	if tasks, _ := s.ListTasks(2, false, 10); len(tasks) != 1 || tasks[0].Title != "Write the notes" {
		t.Fatalf("the group's tasks = %+v", tasks)
	}

	// Memory of the group is hers now, and her chats together can read it.
	m, err := s.MemoryByID(ThreadMemory(team), 2)
	if err != nil || len(m.Entities) != 2 || len(m.Relations) != 1 {
		t.Fatalf("the group's memory = %+v, %v", m, err)
	}
	if hits, _ := s.SearchMemoryText(AllChats(3), "friday", 5); len(hits) != 1 || hits[0].ID != 2 {
		t.Fatalf("all chats together find %+v", hits)
	}
	if st := s.MemoryStats(AllChats(3), ""); st.Memories != 2 {
		t.Fatalf("memories left: %+v", st)
	}

	// Tool servers: her own, and the group's own; bob's is gone.
	if own, _ := s.ListMCPServers(3); len(own) != 1 || own[0].Name != "Mail" {
		t.Fatalf("her servers = %+v", own)
	}
	if gs, _ := s.ListThreadServers(2); len(gs) != 1 || gs[0].Name != "Wiki" || gs[0].UserID != 3 || gs[0].Headers != "Authorization: Bearer x" {
		t.Fatalf("the group's servers = %+v", gs)
	}
	s.DB.QueryRow(`SELECT COUNT(*) FROM mcp_servers`).Scan(&n)
	if n != 2 {
		t.Fatalf("%d tool servers left", n)
	}

	// One list of providers: the shared one and her own.
	provs, err := s.ListProviders()
	if err != nil || len(provs) != 2 || provs[0].Name == "Bob own" || provs[1].Name == "Bob own" {
		t.Fatalf("providers = %+v, %v", provs, err)
	}
	if opts, _ := s.ModelOptions(); len(opts) != 2 {
		t.Fatalf("models to choose from = %+v", opts)
	}
	if trip, _ := s.ThreadByID(1); !trip.ModelID.Valid || trip.ModelID.Int64 != 2 {
		t.Fatalf("her chat lost its model: %+v", trip)
	}

	// Settings: her own embedding model wins; what was about other people is gone.
	st, err := s.LoadSettings()
	if err != nil || st.EmbedProviderID != 2 || st.EmbedModel != "alice-embed" || st.EmbedDimensions != 256 || st.QueueMax != 7 {
		t.Fatalf("settings = %+v, %v", st, err)
	}
	s.DB.QueryRow(`SELECT COUNT(*) FROM settings WHERE key IN ('allow_signup', 'feed_public', 'audit_keep_days')`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d settings of the multi-user time left", n)
	}
	s.DB.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&n)
	if n != 1 {
		t.Fatalf("%d sessions left", n)
	}

	// What only made sense with several people is gone.
	for _, table := range []string{"thread_members", "thread_groups", "group_settings", "thread_invites", "thread_mcp", "audit_log", "memory_settings", "single_owner", "kept_groups"} {
		s.DB.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = ?`, table).Scan(&n)
		if n != 0 {
			t.Errorf("table %s is still there", table)
		}
	}
	s.DB.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('threads') WHERE name IN ('kind', 'group_notice', 'allow_owner_key')`).Scan(&n)
	if n != 0 {
		t.Errorf("%d group columns left in threads", n)
	}
	brokenReferences(t, s)

	// The app works on what is left.
	id, err := s.CreateThread(3, 1)
	if err != nil {
		t.Fatalf("a new chat: %v", err)
	}
	if err := s.SetThreadFlag(id, "pinned", true); err != nil {
		t.Fatal(err)
	}
	if pinned, archived := s.ThreadFlags(id); !pinned || archived {
		t.Fatalf("flags of the new chat: %v %v", pinned, archived)
	}
	if err := s.DeleteThread(2); err != nil {
		t.Fatal(err)
	}
	if st := s.MemoryStats(AllChats(3), ""); st.Memories != 1 || st.Entities != 0 {
		t.Fatalf("memory after deleting the former group: %+v", st)
	}
}

// A database nobody has used yet comes through the same migrations, and its
// set-up makes exactly one account, however many browsers try at once.
func TestOnlyOneOwner(t *testing.T) {
	st, _ := testStore(t)
	if _, err := st.Owner(); err != ErrNotFound {
		t.Fatalf("a new database has an owner: %v", err)
	}
	done := make(chan error, 12)
	for i := 0; i < cap(done); i++ {
		go func() {
			_, err := st.CreateOwner("user"+string(rune('a'+i)), "h")
			done <- err
		}()
	}
	made := 0
	for i := 0; i < cap(done); i++ {
		switch err := <-done; err {
		case nil:
			made++
		case ErrOwnerExists:
		default:
			t.Error(err)
		}
	}
	if n, _ := st.CountUsers(); made != 1 || n != 1 {
		t.Fatalf("%d accounts were made, %d exist", made, n)
	}
}

// Before the step that deletes the other accounts, the database is kept as it
// was, in a file next to it. A new install has nothing to keep.
func TestCopyBeforeSingleUser(t *testing.T) {
	s := oldDatabase(t, "020", func(must func(q string, args ...any), box *secret.Box) {
		must(`INSERT INTO users(id, username, password_hash, role) VALUES (1, 'alice', 'x', 'admin'), (2, 'bob', 'x', 'user')`)
		must(`INSERT INTO threads(id, owner_user_id, title) VALUES (1, 2, 'Bob alone')`)
		must(`INSERT INTO thread_members(thread_id, user_id, role) VALUES (1, 2, 'owner')`)
	})
	if n, _ := s.CountUsers(); n != 1 {
		t.Fatalf("%d accounts after the migration", n)
	}
	kept := CopyBefore(s.path, "020_single_user")
	if err := CheckDatabaseFile(kept); err != nil {
		t.Fatalf("the copy from before the migration: %v", err)
	}
	old, err := sql.Open("sqlite", "file:"+filepath.ToSlash(kept)+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	var users, chats, applied int
	old.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&users)
	old.QueryRow(`SELECT COUNT(*) FROM threads WHERE title = 'Bob alone'`).Scan(&chats)
	old.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = '020_single_user'`).Scan(&applied)
	if users != 2 || chats != 1 || applied != 0 {
		t.Fatalf("the copy holds %d accounts, %d of bob's chats, migration applied %d times; want 2, 1, 0", users, chats, applied)
	}

	// Opening again does not write the copy a second time, and a new install writes none.
	before, _ := os.Stat(kept)
	s.Close()
	again, err := Open(s.path, s.Box)
	if err != nil {
		t.Fatal(err)
	}
	again.Close()
	if after, _ := os.Stat(kept); after == nil || !after.ModTime().Equal(before.ModTime()) || after.Size() != before.Size() {
		t.Fatal("the copy was written again")
	}
	fresh := filepath.Join(t.TempDir(), "new.db")
	n, err := Open(fresh, s.Box)
	if err != nil {
		t.Fatal(err)
	}
	n.Close()
	if _, err := os.Stat(CopyBefore(fresh, "020_single_user")); !os.IsNotExist(err) {
		t.Fatalf("a new install kept a copy: %v", err)
	}
}

// The Feed is removed with its posts and settings; what chats still use of it
// stays: the daily limit under its new name, and the picture and voice models.
func TestMigrationRemovesTheFeed(t *testing.T) {
	s := oldDatabase(t, "021", func(must func(q string, args ...any), box *secret.Box) {
		must(`INSERT INTO users(id, username, password_hash, role) VALUES (1, 'alice', 'x', 'admin')`)
		must(`INSERT INTO providers(id, name, base_url) VALUES (1, 'P', 'https://p.example/v1')`)
		must(`INSERT INTO models(id, provider_id, name, kind) VALUES (1, 1, 'chatty', 'chat'), (2, 1, 'painter', 'image'), (3, 1, 'speaker', 'voice'), (4, 1, 'filmer', 'video')`)
		must(`INSERT INTO threads(id, owner_user_id, title) VALUES (1, 1, 'Trip')`)
		must(`INSERT INTO models(id, provider_id, name, kind, voice_name) VALUES (5, 1, 'whisperer', 'voice', 'alloy')`)
		must(`INSERT INTO feed_settings(user_id, ai_enabled, image_model_id, video_model_id, voice_model_id, voice_name) VALUES (1, 1, 2, 4, 3, 'Kore')`)
		must(`INSERT INTO feed_posts(id, user_id, body, source_thread_id) VALUES (1, 1, 'A post.', 1), (2, 1, 'Another.', NULL)`)
		must(`INSERT INTO thread_tools_off(thread_id, key) VALUES (1, 'feed'), (1, 'memory')`)
		must(`INSERT INTO settings(key, value) VALUES ('feed_media_daily', '7'), ('queue_max', '5')`)
	})
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name LIKE 'feed%'`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d tables or indexes of the Feed are left", n)
	}
	st, err := s.LoadSettings()
	if err != nil || st.MediaDaily != 7 || st.QueueMax != 5 {
		t.Fatalf("settings = %+v, %v", st, err)
	}
	s.DB.QueryRow(`SELECT COUNT(*) FROM settings WHERE key LIKE 'feed%'`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d settings of the Feed are left", n)
	}
	if off := s.ThreadToolsOff(1); len(off) != 1 || !off[ToolMemory] {
		t.Fatalf("the chat's switches = %v", off)
	}
	if m, _, err := s.MediaModel(ModelImage); err != nil || m == nil || m.Name != "painter" {
		t.Fatalf("the picture model = %+v, %v", m, err)
	}
	// The voice typed in the Feed's settings is now on the voice model chosen there, and on no other.
	if m, _, err := s.MediaModel(ModelVoice); err != nil || m == nil || m.Name != "speaker" || m.VoiceName != "Kore" {
		t.Fatalf("the voice model = %+v, %v", m, err)
	}
	if m, err := s.ModelByID(5); err != nil || m.VoiceName != "alloy" {
		t.Fatalf("the other voice model = %+v, %v", m, err)
	}
	s.DB.QueryRow(`SELECT COUNT(*) FROM models`).Scan(&n)
	if n != 4 {
		t.Fatalf("%d models, want 4: the video model has no use any more", n)
	}
	if th, err := s.ThreadByID(1); err != nil || th.Title != "Trip" {
		t.Fatalf("the chat a post came from = %+v, %v", th, err)
	}
	brokenReferences(t, s)

	// The posts are in the copy that was kept first.
	old, err := sql.Open("sqlite", "file:"+filepath.ToSlash(CopyBefore(s.path, "021_no_feed"))+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if err := old.QueryRow(`SELECT COUNT(*) FROM feed_posts`).Scan(&n); err != nil || n != 2 {
		t.Fatalf("posts in the copy from before: %d, %v", n, err)
	}
}
