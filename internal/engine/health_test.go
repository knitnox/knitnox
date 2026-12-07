package engine

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"knitnox/internal/store"
)

// eventually waits until ok holds. What happens just after a run is marked
// finished (the alarm's record, a notice in the chat) needs a moment.
func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatalf("it never happened: %s", what)
}

// ring starts a wake-up of the chat's alarm right now and waits for it to end.
func ring(t *testing.T, f *fixture, threadID int64) *store.Run {
	t.Helper()
	if err := f.eng.RingNow(threadID); err != nil {
		t.Fatal(err)
	}
	r := waitThreadIdle(t, f, threadID)
	if !r.IsAlarm() {
		t.Fatalf("the newest run of the chat is a %q run, want a wake-up", r.Kind)
	}
	return r
}

// A tool server that cannot be reached does not stop a wake-up, and does not
// go unnoticed: the run records which server it had to do without.
func TestWakeUpSaysWhichToolServerWasDown(t *testing.T) {
	llmSrv, _ := fakeLLM(t, 0)
	f := setup(t, llmSrv.URL)
	chat := newChat(t, f)
	mcpSrv := fakeMCP(t)
	if err := f.st.CreateThreadMCPServer(chat, "crm", mcpSrv.URL, "", store.ApprovalAuto); err != nil {
		t.Fatal(err)
	}
	if err := f.eng.SetAlarm(chat.ID, time.Now().Add(time.Hour), "look for new orders", 60, store.ByUser); err != nil {
		t.Fatal(err)
	}
	down := func(runID int64) string {
		msgs, _ := f.st.RunMessages(runID)
		if len(msgs) == 0 {
			t.Fatalf("run %d has no messages", runID)
		}
		return msgs[0].RunDown
	}

	r := ring(t, f, chat.ID) // all is well: nothing is said
	if r.Status != store.RunDone || down(r.ID) != "" {
		t.Fatalf("a healthy wake-up: %s, down %q", r.Status, down(r.ID))
	}

	mcpSrv.Close() // the tool server goes down
	r = ring(t, f, chat.ID)
	if r.Status != store.RunDone {
		t.Fatalf("the wake-up ended as %s: %s", r.Status, r.Error)
	}
	if got := down(r.ID); got != "crm" {
		t.Fatalf("the wake-up records %q as unreachable, want crm", got)
	}
	if text := ToolsDownText("crm"); !strings.Contains(text, "Could not reach the tool server crm") {
		t.Fatalf("text = %q", text)
	}
	if text := ToolsDownText("crm, mail"); !strings.Contains(text, "the tool servers crm, mail") {
		t.Fatalf("text for two = %q", text)
	}
	// It was not a failure: the alarm keeps a clean record.
	if a, _ := f.st.AlarmFor(chat.ID); a == nil || a.Fails != 0 || a.Paused {
		t.Fatalf("the alarm after a wake-up without a tool server = %+v", a)
	}
	// A turn somebody sent says it the same way.
	id := mustSubmit(t, f, chat.ID, f.owner, "any orders?")
	waitRun(t, f.st, id)
	if got := down(id); got != "crm" {
		t.Fatalf("a turn records %q as unreachable, want crm", got)
	}
}

// An alarm whose wake-ups keep failing pauses itself and says so in the chat,
// once. A wake-up that worked in between starts the count again.
func TestAlarmPausesAfterFailedWakeUps(t *testing.T) {
	var broken atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if broken.Load() {
			http.Error(w, "this key is not valid", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\ndata: [DONE]\n\n"))
	}))
	t.Cleanup(srv.Close)
	f := setup(t, srv.URL)
	chat := newChat(t, f)
	if err := f.eng.SetAlarm(chat.ID, time.Now().Add(time.Hour), "look for new orders", 60, store.ByUser); err != nil {
		t.Fatal(err)
	}
	alarm := func() *store.Alarm {
		a, err := f.st.AlarmFor(chat.ID)
		if err != nil || a == nil {
			t.Fatalf("the chat lost its alarm: %v", err)
		}
		return a
	}
	fails := func(want int) {
		t.Helper()
		eventually(t, "the alarm counts its failed wake-ups", func() bool { return alarm().Fails == want })
	}
	notices := func() int {
		msgs, _ := f.st.ListMessages(chat.ID, 200)
		n := 0
		for _, m := range msgs {
			if m.Role == "assistant" && strings.Contains(m.Content, "The alarm of this chat is paused") {
				n++
			}
		}
		return n
	}

	broken.Store(true)
	for i := 1; i < store.AlarmMaxFails; i++ {
		if r := ring(t, f, chat.ID); r.Status != store.RunFailed {
			t.Fatalf("wake-up %d ended as %s", i, r.Status)
		}
		fails(i)
	}
	// One that works: the count starts again.
	broken.Store(false)
	if r := ring(t, f, chat.ID); r.Status != store.RunDone {
		t.Fatalf("the wake-up ended as %s: %s", r.Status, r.Error)
	}
	fails(0)

	broken.Store(true)
	for i := 1; i <= store.AlarmMaxFails; i++ {
		if alarm().Paused {
			t.Fatalf("the alarm paused after %d failed wake-ups, want %d", i-1, store.AlarmMaxFails)
		}
		ring(t, f, chat.ID)
		fails(i)
	}
	eventually(t, "the chat says that its alarm is paused", func() bool { return alarm().Paused && notices() == 1 })

	// Paused: it does not ring by itself, however late it is.
	if err := f.st.MoveAlarm(chat.ID, time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	if n := f.eng.RunDueAlarms(); n != 0 {
		t.Fatalf("a paused alarm rang (%d)", n)
	}
	// The owner may still ring it by hand; another failure adds no second notice.
	ring(t, f, chat.ID)
	time.Sleep(100 * time.Millisecond)
	if a := alarm(); !a.Paused || notices() != 1 {
		t.Fatalf("after one more failed wake-up: %+v, %d notices", a, notices())
	}

	// Switched on again, it starts with a clean record and rings.
	broken.Store(false)
	if err := f.st.PauseAlarm(chat.ID, false); err != nil {
		t.Fatal(err)
	}
	if a := alarm(); a.Paused || a.Fails != 0 {
		t.Fatalf("switched on again: %+v", a)
	}
	if n := f.eng.RunDueAlarms(); n != 1 {
		t.Fatalf("the alarm did not ring after it was switched on again (%d)", n)
	}
	if r := waitThreadIdle(t, f, chat.ID); !r.IsAlarm() || r.Status != store.RunDone {
		t.Fatalf("the wake-up after switching on: %s %s", r.Kind, r.Status)
	}
}
