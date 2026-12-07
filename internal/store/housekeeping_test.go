package store

import (
	"testing"
)

func count(t *testing.T, st *Store, q string, args ...any) int {
	t.Helper()
	var n int
	if err := st.DB.QueryRow(q, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Old usage rows go; recent ones, and everything when the limit is 0, stay.
func TestPruneUsage(t *testing.T) {
	st, _ := testStore(t)
	u, _ := st.CreateOwner("alice", "h")
	for _, when := range []string{"2020-01-01 00:00:00", "2021-06-01 00:00:00"} {
		st.DB.Exec(`INSERT INTO usage_log(user_id, model_name, kind, created_at) VALUES (?, 'm', 'chat', ?)`, u, when)
	}
	st.RecordUsage(UsageEntry{UserID: u, ModelName: "m", Kind: "chat", PromptTokens: 5, Billable: true})

	if n, err := st.PruneUsage(0); err != nil || n != 0 {
		t.Fatalf("limit 0 removed %d (%v)", n, err)
	}
	if n, err := st.PruneUsage(365); err != nil || n != 2 {
		t.Fatalf("usage: removed %d (%v), want 2", n, err)
	}
	if got := count(t, st, `SELECT COUNT(*) FROM usage_log`); got != 1 {
		t.Fatalf("%d usage rows left", got)
	}
	if used, _ := st.UsedTokens(u, "monthly"); used != 5 {
		t.Fatalf("this month's use changed: %d", used)
	}
}

// Only old finished alarm wake-ups go. Turns a person sent stay, in every chat.
func TestPruneAlarmRuns(t *testing.T) {
	st, _ := testStore(t)
	u, _ := st.CreateOwner("alice", "h")
	worker, _ := st.CreateThread(u, 0)
	chat, _ := st.CreateThread(u, 0)

	finish := func(id int64, thread int64, text string) int64 {
		st.CreateMessage(&Message{ThreadID: thread, RunID: id, Role: "assistant", Content: "done " + text})
		st.FinishRun(id, RunDone, "", 1)
		return id
	}
	var wakeups []int64
	for i := 0; i < 6; i++ {
		id, err := st.EnqueueAlarmRun(worker, u, "look around")
		if err != nil {
			t.Fatal(err)
		}
		wakeups = append(wakeups, finish(id, worker, "alarm"))
		typed, _ := st.EnqueueMessage(worker, u, "hello", 100, nil)
		finish(typed, worker, "typed")
		other, _ := st.EnqueueMessage(chat, u, "hello", 100, nil)
		finish(other, chat, "chat")
	}
	waiting, err := st.EnqueueAlarmRun(worker, u, "still waiting") // pending: never removed
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.EnqueueAlarmRun(worker, u, "a second one"); err != ErrThreadBusy {
		t.Fatalf("a wake-up was queued while the chat is busy: %v", err)
	}

	n, err := st.PruneAlarmRuns(2)
	if err != nil || n != 4 {
		t.Fatalf("removed %d (%v), want 4", n, err)
	}
	// The two newest finished wake-ups stay, and so does the one still waiting.
	for _, id := range []int64{wakeups[4], wakeups[5], waiting} {
		if _, err := st.RunByID(id); err != nil {
			t.Fatalf("run %d was removed: %v", id, err)
		}
	}
	if _, err := st.RunByID(wakeups[0]); err != ErrNotFound {
		t.Fatalf("the oldest wake-up is still there: %v", err)
	}
	if got := count(t, st, `SELECT COUNT(*) FROM messages WHERE run_id = ?`, wakeups[0]); got != 0 {
		t.Fatalf("%d messages of a removed run are left", got)
	}
	if got := count(t, st, `SELECT COUNT(*) FROM runs WHERE thread_id = ? AND kind = 'chat'`, worker); got != 6 {
		t.Fatalf("the chat has %d typed turns left, want all 6", got)
	}
	if got := count(t, st, `SELECT COUNT(*) FROM runs WHERE thread_id = ?`, chat); got != 6 {
		t.Fatalf("the other chat has %d runs left, want all 6", got)
	}
	if n, _ := st.PruneAlarmRuns(0); n != 0 {
		t.Fatalf("limit 0 removed %d", n)
	}
	if err := st.Optimize(); err != nil {
		t.Fatal(err)
	}
}
