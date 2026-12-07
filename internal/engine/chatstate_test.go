package engine

import (
	"strings"
	"testing"
	"time"

	"knitnox/internal/store"
)

// The AI keeps the chat's note and its tasks with a handful of small tools,
// and each chat has its own.
func TestNoteAndTaskTools(t *testing.T) {
	llmSrv, _ := fakeLLM(t, 0)
	f := setup(t, llmSrv.URL)
	chat, other := newChat(t, f), newChat(t, f)
	tools := func(tc *turnCtx) *toolset {
		ts := &toolset{routes: map[string]toolRoute{}, local: map[string]localTool{}}
		f.eng.addStateTools(ts, tc)
		return ts
	}
	tc := &turnCtx{thread: chat, stateOn: true}
	ts := tools(tc)

	if got := f.eng.chatState(tc); got != "" {
		t.Fatalf("a chat with nothing to show has this state: %q", got)
	}

	if out := callTool(ts, "note_write", `{"text":"  The budget is 500 euros.  "}`); out != "The note is saved." {
		t.Fatalf("note_write = %q", out)
	}
	if got := mustThread(t, f.st, chat.ID).Note; got != "The budget is 500 euros." {
		t.Fatalf("the note = %q", got)
	}
	if out := callTool(ts, "note_write", `{"text":"`+strings.Repeat("x", store.NoteMax+1)+`"}`); !strings.Contains(out, "it takes at most") {
		t.Fatalf("a note that is too long = %q", out)
	}
	if out := callTool(ts, "note_write", `{}`); out != "Error: text is required." {
		t.Fatalf("note_write without a text = %q", out)
	}

	if out := callTool(ts, "task_add", `{"title":"Book the hall","notes":"Ask Rina first","due":"2030-12-24"}`); out != "Added as task #1." {
		t.Fatalf("task_add = %q", out)
	}
	if out := callTool(ts, "task_add", `{"title":"  "}`); !strings.HasPrefix(out, "Error: ") {
		t.Fatalf("a task without a title = %q", out)
	}
	if out := callTool(ts, "task_add", `{"title":"Send invitations","due":"next week"}`); !strings.HasPrefix(out, "Error: ") {
		t.Fatalf("a task with a made-up day = %q", out)
	}
	callTool(ts, "task_add", `{"title":"Send invitations"}`)
	if tasks, _ := f.st.ListTasks(chat.ID, false, 10); len(tasks) != 2 || tasks[0].CreatedBy != store.ByAI {
		t.Fatalf("tasks = %+v", tasks)
	}

	// The names other tools use for a status are understood.
	if out := callTool(ts, "task_update", `{"id":1,"status":"in_progress"}`); !strings.HasPrefix(out, "Updated: #1 [doing] Book the hall, due 2030-12-24 (") || !strings.HasSuffix(out, "): Ask Rina first") {
		t.Fatalf("task_update = %q", out)
	}
	if out := callTool(ts, "task_update", `{"id":1,"status":"someday"}`); !strings.HasPrefix(out, "Error: ") {
		t.Fatalf("a made-up status = %q", out)
	}
	if out := callTool(ts, "task_update", `{"id":99,"status":"done"}`); out != "Error: this chat has no task #99." {
		t.Fatalf("a task that does not exist = %q", out)
	}

	// What the model is shown on every turn.
	state := f.eng.chatState(tc)
	if !strings.HasPrefix(state, "\n\n<chat_state>\nNote:\nThe budget is 500 euros.\n\nOpen tasks:\n") || !strings.HasSuffix(state, "</chat_state>") ||
		!strings.Contains(state, "- #1 [doing] Book the hall, due 2030-12-24") || !strings.Contains(state, "- #2 [todo] Send invitations\n") {
		t.Fatalf("state = %q", state)
	}
	if strings.Contains(state, "Alarm:") {
		t.Fatalf("a chat without an alarm is shown one: %q", state)
	}

	// Another chat has its own list and cannot reach this one.
	theirs := tools(&turnCtx{thread: other, stateOn: true})
	if out := callTool(theirs, "task_list", `{"include_done":true}`); out != "This chat has no tasks." {
		t.Fatalf("another chat's list = %q", out)
	}
	for _, call := range []string{"task_update", "task_delete"} {
		if out := callTool(theirs, call, `{"id":1,"status":"done"}`); out != "Error: this chat has no task #1." {
			t.Fatalf("%s on another chat's task = %q", call, out)
		}
	}

	// Finished tasks leave the state and stay in the list.
	callTool(ts, "task_update", `{"id":1,"status":"done"}`)
	if out := callTool(ts, "task_delete", `{"id":2}`); out != "Task #2 deleted." {
		t.Fatalf("task_delete = %q", out)
	}
	if out := callTool(ts, "task_list", `{}`); out != "This chat has no open tasks." {
		t.Fatalf("task_list = %q", out)
	}
	if out := callTool(ts, "task_list", `{"include_done":true}`); !strings.HasPrefix(out, "- #1 [done] Book the hall") {
		t.Fatalf("task_list with finished tasks = %q", out)
	}
	if state := f.eng.chatState(tc); strings.Contains(state, "Open tasks") || !strings.Contains(state, "Note:\n") {
		t.Fatalf("state with no open task = %q", state)
	}
	if out := callTool(ts, "note_write", `{"text":""}`); out != "The note is empty now." {
		t.Fatalf("clearing the note = %q", out)
	}
	if got := f.eng.chatState(tc); got != "" {
		t.Fatalf("state after everything is cleared = %q", got)
	}

	// The alarm is part of the state for a run that may set it.
	if err := f.eng.SetAlarm(chat.ID, time.Now().Add(time.Hour), "Check the mail.", 0, store.ByUser); err != nil {
		t.Fatal(err)
	}
	if got := f.eng.chatState(tc); got != "" {
		t.Fatalf("a run without the alarm tools is shown the alarm: %q", got)
	}
	tc.alarmOn = true
	if got := f.eng.chatState(tc); !strings.HasPrefix(got, "\n\n<chat_state>\nAlarm: rings ") || !strings.Contains(got, ", once\nIts prompt: Check the mail.\n") {
		t.Fatalf("state with an alarm = %q", got)
	}
}

// The state travels at the end of the newest user message. The system prompt
// and the stored messages stay as they are, so the start of the prompt is the
// same from turn to turn whatever happens to the note and the tasks.
func TestChatStateKeepsThePromptPrefix(t *testing.T) {
	llmSrv, seen := scriptLLM(t, func(r llmRequest) (string, string, string) {
		if r.LastRole != "tool" && strings.Contains(r.LastUser, "note that") {
			return "", "note_write", `{"text":"We meet on Fridays."}`
		}
		return "ok", "", ""
	})
	f := setup(t, llmSrv.URL)
	last := func() llmRequest { return seen()[len(seen())-1] }
	chat := newChat(t, f)

	// Nothing kept yet: nothing is added.
	first := mustSubmit(t, f, chat.ID, f.owner, "hello")
	waitRun(t, f.st, first)
	empty := last()
	if strings.Contains(empty.Last, "<chat_state>") || !strings.Contains(empty.System, "## This chat's note and tasks") {
		t.Fatalf("a chat with nothing kept: last %q", empty.Last)
	}

	waitRun(t, f.st, mustSubmit(t, f, chat.ID, f.owner, "note that we meet on Fridays"))
	if got := mustThread(t, f.st, chat.ID).Note; got != "We meet on Fridays." {
		t.Fatalf("the note = %q", got)
	}
	if _, err := f.st.CreateTask(chat.ID, "Bring the slides", "", "", store.ByUser); err != nil {
		t.Fatal(err)
	}

	waitRun(t, f.st, mustSubmit(t, f, chat.ID, f.owner, "what is next?"))
	now := last()
	if now.System != empty.System {
		t.Fatal("the note or the tasks changed the system prompt")
	}
	if strings.Contains(now.System, "Fridays") || strings.Contains(now.System, "Bring the slides") {
		t.Fatal("the system prompt carries the chat's state")
	}
	if !strings.HasPrefix(now.Last, "what is next?\n\n<chat_state>\nNote:\nWe meet on Fridays.\n\nOpen tasks:\n- #1 [todo] Bring the slides\n") {
		t.Fatalf("the newest message = %q", now.Last)
	}
	// Only the newest message carries it; the earlier ones are sent as they were stored.
	withState := 0
	for _, m := range now.All {
		if strings.Contains(m, "<chat_state>") {
			withState++
		}
	}
	if withState != 1 || now.All[0] != "user: hello" {
		t.Fatalf("%d messages carry the state; the first one is %q", withState, now.All[0])
	}
	msgs, _ := f.st.ListMessages(chat.ID, 100)
	for _, m := range msgs {
		if strings.Contains(m.Content, "<chat_state>") {
			t.Fatalf("the state was stored with a message: %q", m.Content)
		}
	}

	// Switched off for the chat: no tools, no state, nothing about it in the prompt.
	f.st.SetThreadTool(chat.ID, store.ToolTasks, false)
	f.st.SetThreadTool(chat.ID, store.ToolAlarm, false)
	waitRun(t, f.st, mustSubmit(t, f, chat.ID, f.owner, "and now?"))
	if off := last(); off.hasTool("note_write") || off.hasTool("task_add") || strings.Contains(off.Last, "<chat_state>") ||
		strings.Contains(off.System, "This chat's note and tasks") {
		t.Fatalf("note and tasks are switched off: tools %v, last %q", off.Tools, off.Last)
	}
}

// When a task is due, in words.
func TestDueWords(t *testing.T) {
	today := "2026-11-11" // a Wednesday
	for due, want := range map[string][2]string{
		"":           {"", ""},
		"soon":       {"", ""},
		"2026-11-11": {"today", "today"},
		"2026-11-12": {"tomorrow", "later"},
		"2026-11-14": {"Saturday", "later"},
		"2026-11-25": {"Wed 25 Nov", "later"},
		"2027-01-05": {"5 Jan 2027", "later"},
		"2026-11-10": {"1 day late", "late"},
		"2026-11-01": {"10 days late", "late"},
	} {
		if words, kind := DueWords(due, today); words != want[0] || kind != want[1] {
			t.Errorf("DueWords(%q) = %q, %q; want %q, %q", due, words, kind, want[0], want[1])
		}
	}
}
