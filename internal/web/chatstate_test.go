package web

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"knitnox/internal/store"
)

// A chat's note and tasks in its panel: the owner writes them, the AI is
// shown them, and nobody without a session can read or change them.
func TestChatNoteAndTasks(t *testing.T) {
	a := newApp(t)
	alice := a.owner()
	bob := a.visitor()
	bob.csrf = alice.csrf
	model := a.addModel(fakeLLM(t).URL)
	tid, _ := a.st.CreateThread(alice.id, model)
	path := fmt.Sprintf("/t/%d", tid)

	// An empty chat: the panel offers a note, tasks, an alarm and the memory.
	panel := alice.get(path + "/panel")
	for _, want := range []string{`id="note"`, `id="tasks"`, `id="alarm"`, "Open the memory", "No open tasks", "Set an alarm", "Tool servers only for this chat"} {
		if !strings.Contains(panel, want) {
			t.Errorf("the panel of a new chat lacks %q", want)
		}
	}

	// The note.
	code, panel := alice.hx(path+"/note", url.Values{"note": {"Budget is 500.\r\nSam pays."}})
	if code != 200 || !strings.Contains(panel, "Budget is 500.\nSam pays.</textarea>") {
		t.Fatalf("save the note: %d", code)
	}
	if th, _ := a.st.ThreadByID(tid); th.Note != "Budget is 500.\nSam pays." {
		t.Fatalf("the note = %q", th.Note)
	}
	if code, _ := alice.hx(path+"/note", url.Values{"note": {strings.Repeat("x", store.NoteMax+1)}}); code != http.StatusBadRequest {
		t.Errorf("a note that is too long: %d", code)
	}
	if code, _ := bob.hx(path+"/note", url.Values{"note": {"planted"}}); code != http.StatusUnauthorized {
		t.Fatalf("someone else writing the note: %d", code)
	}
	if bob.getStatus(path+"/panel") == 200 || bob.getStatus(path+"/chips") == 200 {
		t.Fatal("someone else can read the chat's panel")
	}
	if th, _ := a.st.ThreadByID(tid); th.Note != "Budget is 500.\nSam pays." {
		t.Fatalf("the note after a refused request = %q", th.Note)
	}

	// Tasks: add, with mistakes refused.
	code, panel = alice.hx(path+"/tasks", url.Values{"title": {"  Call   Sam "}, "due": {"2030-01-02"}})
	if code != 200 || !strings.Contains(panel, "Call Sam") || !strings.Contains(panel, `name="due" value="2030-01-02"`) {
		t.Fatalf("add a task: %d", code)
	}
	for name, form := range map[string]url.Values{
		"no title": {"title": {"   "}},
		"bad date": {"title": {"x"}, "due": {"next week"}},
	} {
		if code, _ := alice.hx(path+"/tasks", form); code != http.StatusBadRequest {
			t.Errorf("a task with %s: %d", name, code)
		}
	}
	tasks, _ := a.st.ListTasks(tid, true, 10)
	if len(tasks) != 1 || tasks[0].Title != "Call Sam" || tasks[0].CreatedBy != store.ByUser || tasks[0].Status != store.TaskTodo {
		t.Fatalf("tasks = %+v", tasks)
	}
	act := fmt.Sprintf("%s/tasks/%d", path, tasks[0].ID)

	// The top of the chat counts the open tasks.
	if chips := alice.get(path + "/chips"); !strings.Contains(chips, "open task") || !strings.Contains(chips, ">1<") {
		t.Errorf("the chips = %q", chips)
	}
	if page := alice.get(path); !strings.Contains(page, `id="chat-chips"`) || !strings.Contains(page, "open task") {
		t.Error("the chat page does not show its open tasks")
	}

	// Change it, mark it as in progress, tick it off.
	if code, _ := alice.hx(act, url.Values{"action": {"save"}, "title": {"Call Sam today"}, "notes": {"About the invoice"}, "due": {""}}); code != 200 {
		t.Fatalf("save a task: %d", code)
	}
	if code, panel := alice.hx(act, url.Values{"action": {"doing"}}); code != 200 || !strings.Contains(panel, "In progress") {
		t.Fatalf("mark as in progress: %d", code)
	}
	if k, _ := a.st.TaskByID(tid, tasks[0].ID); k.Title != "Call Sam today" || k.Notes != "About the invoice" || k.Due != "" || k.Status != store.TaskDoing {
		t.Fatalf("the task after changes = %+v", k)
	}
	if code, _ := alice.hx(act, url.Values{"action": {"fly"}}); code != http.StatusBadRequest {
		t.Errorf("an unknown action: %d", code)
	}
	if code, _ := bob.hx(act, url.Values{"action": {"delete"}}); code != http.StatusUnauthorized {
		t.Fatalf("someone else deleting a task: %d", code)
	}

	// The AI is shown the note and the open tasks with the newest message.
	if _, _, h := alice.post(path+"/messages", url.Values{"content": {"What is open?"}}); h == nil {
		t.Fatal("no answer to a message")
	}
	a.waitDone(tid)
	msgs, _ := a.st.ListMessages(tid, 50)
	answer := msgs[len(msgs)-1].Content
	for _, want := range []string{"What is open?", "<chat_state>", "Budget is 500.", "Call Sam today", "[doing]"} {
		if !strings.Contains(answer, want) {
			t.Errorf("what the model was sent lacks %q:\n%s", want, answer)
		}
	}
	if page := alice.get(path); strings.Contains(page, "&lt;chat_state&gt;") && !strings.Contains(page, "echo:") {
		t.Error("the chat page shows the state block as part of the person's message")
	}
	if stored := msgs[0].Content; strings.Contains(stored, "chat_state") {
		t.Fatalf("the state block was stored with the person's message: %q", stored)
	}

	// Done, then cleared.
	code, panel = alice.hx(act, url.Values{"action": {"done"}})
	if code != 200 || !strings.Contains(panel, "Done (1)") || !strings.Contains(panel, "No open tasks") {
		t.Fatalf("tick off: %d", code)
	}
	if code, _ := alice.hx(act, url.Values{"action": {"todo"}}); code != 200 {
		t.Fatalf("not done after all: %d", code)
	}
	alice.hx(act, url.Values{"action": {"done"}})
	if code, _ := alice.hx(path+"/tasks/clear", url.Values{}); code != 200 {
		t.Fatalf("clear the finished tasks: %d", code)
	}
	if open, done := a.st.TaskCounts(tid); open != 0 || done != 0 {
		t.Fatalf("after clearing: %d open, %d done", open, done)
	}
	if code, _ := alice.hx(act, url.Values{"action": {"done"}}); code != http.StatusNotFound {
		t.Errorf("a task that is gone: %d", code)
	}

	// The exports carry what the chat keeps.
	alice.hx(path+"/tasks", url.Values{"title": {"Send the invoice"}})
	th, _ := a.st.ThreadByID(tid)
	a.st.CreateMemory(store.ThreadMemory(th), store.MemoryInput{Content: "Sam prefers mail.", Source: store.MemoryFromAI})
	var doc struct {
		Note  string `json:"note"`
		Tasks []struct {
			Title  string `json:"title"`
			Status string `json:"status"`
		} `json:"tasks"`
		Memories []struct {
			Content string `json:"content"`
		} `json:"memories"`
	}
	if err := json.Unmarshal([]byte(alice.get(path+"/export?format=json")), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Note != "Budget is 500.\nSam pays." || len(doc.Tasks) != 1 || doc.Tasks[0].Title != "Send the invoice" || len(doc.Memories) != 1 || doc.Memories[0].Content != "Sam prefers mail." {
		t.Fatalf("the JSON export = %+v", doc)
	}
	if md := alice.get(path + "/export"); !strings.Contains(md, "Note of this chat") || !strings.Contains(md, "- [ ] Send the invoice") {
		t.Errorf("the Markdown export lacks the note or the tasks:\n%s", md)
	}
}

// A chat's alarm: the owner sets it in the panel; when it rings the AI works
// in the chat with a fresh context; the chat list marks the chat.
func TestChatAlarm(t *testing.T) {
	a := newApp(t)
	alice := a.owner()
	bob := a.visitor()
	bob.csrf = alice.csrf
	model := a.addModel(fakeLLM(t).URL)
	tid, _ := a.st.CreateThread(alice.id, model)
	a.st.UpdateThreadSettings(tid, "Inbox watch", model, "You look after the inbox.")
	path := fmt.Sprintf("/t/%d", tid)
	loc := a.st.MustLocation(alice.id)
	at := time.Now().In(loc).Add(48 * time.Hour)

	// A conversation first, so there is something a wake-up must not see.
	alice.post(path+"/messages", url.Values{"content": {"The secret word is pineapple."}})
	a.waitDone(tid)

	if page := alice.get(path); strings.Contains(page, `data-alarm="on"`) {
		t.Fatal("a chat without an alarm is marked as having one")
	}
	// Mistakes are refused.
	for name, form := range map[string]url.Values{
		"no prompt": {"at": {at.Format(inputTime)}, "prompt": {"  "}},
		"no time":   {"prompt": {"Check the inbox."}},
		"the past":  {"at": {time.Now().In(loc).Add(-time.Hour).Format(inputTime)}, "prompt": {"Check the inbox."}},
		"too far":   {"at": {time.Now().In(loc).AddDate(2, 0, 0).Format(inputTime)}, "prompt": {"Check the inbox."}},
	} {
		if code, _ := alice.hx(path+"/alarm", form); code != http.StatusBadRequest {
			t.Errorf("an alarm with %s: %d", name, code)
		}
	}
	if code, _ := bob.hx(path+"/alarm", url.Values{"at": {at.Format(inputTime)}, "prompt": {"Planted."}}); code != http.StatusUnauthorized {
		t.Fatalf("someone else setting the alarm: %d", code)
	}

	// Set it: every day.
	code, panel := alice.hx(path+"/alarm", url.Values{"at": {at.Format(inputTime)}, "prompt": {"Check the inbox and note what is new."}, "repeat": {"1440"}})
	if code != 200 || !strings.Contains(panel, "Check the inbox and note what is new.") || !strings.Contains(panel, "then every day") || !strings.Contains(panel, "Ring now") {
		t.Fatalf("set the alarm: %d", code)
	}
	al, _ := a.st.AlarmFor(tid)
	if al == nil || al.RepeatMinutes != 1440 || al.SetBy != store.ByUser || al.Paused || al.When().Format(inputTime) != at.UTC().Format(inputTime) {
		t.Fatalf("the alarm = %+v", al)
	}
	page := alice.get(path)
	if !strings.Contains(page, `class="sb-alarm" data-alarm="on"`) || !strings.Contains(page, "every day") {
		t.Error("the chat list or the top of the chat does not show the alarm")
	}
	if home := alice.get("/"); !strings.Contains(home, `data-alarm="on"`) || strings.Contains(home, `id="start"`) && !strings.Contains(home, `class="is-done"`) {
		t.Error("the home page does not mark the chat with the alarm")
	}

	// Pause: the list shows it, and a due alarm does not ring.
	if code, panel := alice.hx(path+"/alarm/pause", url.Values{"paused": {"1"}}); code != 200 || !strings.Contains(panel, "Paused") || !strings.Contains(panel, "Switch on") {
		t.Fatalf("pause: %d", code)
	}
	if page := alice.get(path); !strings.Contains(page, `data-alarm="paused"`) || !strings.Contains(page, "Alarm paused") {
		t.Error("a paused alarm is not shown as paused")
	}
	a.st.MoveAlarm(tid, time.Now().Add(-time.Minute))
	if n := a.eng.RunDueAlarms(); n != 0 {
		t.Fatalf("a paused alarm rang: %d", n)
	}
	a.st.MoveAlarm(tid, at)
	alice.hx(path+"/alarm/pause", url.Values{"paused": {"0"}})

	// Ring now: a wake-up with a fresh context, shown as such; the alarm's own time stays.
	before := a.st.LastRunID(tid)
	al, _ = a.st.AlarmFor(tid)
	if code, _ := alice.hx(path+"/alarm/run", url.Values{}); code != http.StatusNoContent {
		t.Fatalf("ring now: %d", code)
	}
	a.waitDone(tid)
	rid := a.st.LastRunID(tid)
	run, _ := a.st.RunByID(rid)
	if rid == before || !run.IsAlarm() || run.Status != store.RunDone {
		t.Fatalf("the wake-up = %+v", run)
	}
	msgs, _ := a.st.RunMessages(rid)
	answer := msgs[len(msgs)-1].Content
	if !strings.Contains(answer, "Check the inbox and note what is new.") || strings.Contains(answer, "pineapple") {
		t.Fatalf("what the model was sent when the alarm rang: %q", answer)
	}
	if again, _ := a.st.AlarmFor(tid); again == nil || again.WakeAt != al.WakeAt {
		t.Fatalf("ringing now moved the alarm: %+v", again)
	}
	page = alice.get(path)
	if !strings.Contains(page, "The alarm rang") || !strings.Contains(page, "msg-alarm") {
		t.Error("the chat does not show that the alarm rang")
	}
	if strings.Contains(page, fmt.Sprintf(`data-edit="/t/%d/runs/%d/edit"`, tid, rid)) {
		t.Error("the alarm's prompt can be edited like a message")
	}
	if code, _, _ := alice.post(fmt.Sprintf("%s/runs/%d/edit", path, rid), url.Values{"content": {"Do something else."}}); code != http.StatusBadRequest {
		t.Fatalf("editing the prompt of a wake-up: %d", code)
	}
	if md := alice.get(path + "/export"); !strings.Contains(md, "Alarm") {
		t.Error("the Markdown export does not say that the alarm wrote the prompt")
	}

	// It rings by itself when its time has come, and a repeating alarm moves on.
	a.st.MoveAlarm(tid, time.Now().Add(-time.Minute))
	if n := a.eng.RunDueAlarms(); n != 1 {
		t.Fatalf("a due alarm started %d wake-ups, want 1", n)
	}
	a.waitDone(tid)
	if run, _ := a.st.RunByID(a.st.LastRunID(tid)); !run.IsAlarm() || run.ID == rid {
		t.Fatalf("no new wake-up: %+v", run)
	}
	if next, _ := a.st.AlarmFor(tid); next == nil || !next.When().After(time.Now()) {
		t.Fatalf("a repeating alarm did not move on: %+v", next)
	}

	// The next turn somebody sends sees the wake-up's prompt and answer, marked as the alarm's.
	alice.post(path+"/messages", url.Values{"content": {"What did you find?"}})
	a.waitDone(tid)

	// Remove it.
	if code, panel := alice.hx(path+"/alarm/off", url.Values{}); code != 200 || !strings.Contains(panel, "Set an alarm") {
		t.Fatalf("remove the alarm: %d", code)
	}
	if gone, _ := a.st.AlarmFor(tid); gone != nil {
		t.Fatalf("the alarm is still there: %+v", gone)
	}
	if code, _ := alice.hx(path+"/alarm/run", url.Values{}); code != http.StatusBadRequest {
		t.Errorf("ring now without an alarm: %d", code)
	}
	if page := alice.get(path); strings.Contains(page, `data-alarm="on"`) {
		t.Error("the chat is still marked after its alarm was removed")
	}

	// An alarm that rings once is gone after it rang; deleting a chat takes its alarm along.
	alice.hx(path+"/alarm", url.Values{"at": {at.Format(inputTime)}, "prompt": {"Once."}, "repeat": {"0"}})
	a.st.MoveAlarm(tid, time.Now().Add(-time.Minute))
	if n := a.eng.RunDueAlarms(); n != 1 {
		t.Fatalf("a one-time alarm started %d wake-ups", n)
	}
	a.waitDone(tid)
	if once, _ := a.st.AlarmFor(tid); once != nil {
		t.Fatalf("a one-time alarm is still set after it rang: %+v", once)
	}
	alice.hx(path+"/alarm", url.Values{"at": {at.Format(inputTime)}, "prompt": {"Again."}})
	if code, _, _ := alice.post(path+"/delete", url.Values{}); code != http.StatusSeeOther {
		t.Fatalf("delete the chat: %d", code)
	}
	if due, _ := a.st.DueAlarms(store.FormatTime(time.Now().AddDate(2, 0, 0))); len(due) != 0 {
		t.Fatalf("alarms left after the chat was deleted: %+v", due)
	}
}
