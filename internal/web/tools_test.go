package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"knitnox/internal/store"
)

// The Tools menu: the owner switches things off for one chat; nobody without
// a session can; what is not set up cannot be switched; the cost note shows
// only once the chat has messages.
func TestToolsMenu(t *testing.T) {
	a := newApp(t)
	alice := a.owner()
	bob := a.visitor()
	bob.csrf = alice.csrf
	if err := a.st.CreateMCPServer(alice.id, "Mail", "http://127.0.0.1:1/mcp", "", store.ApprovalAsk); err != nil {
		t.Fatal(err)
	}
	servers, _ := a.st.ListMCPServers(alice.id)
	mail := store.ToolServerKey(servers[0].ID)

	tid, _ := a.st.CreateThread(alice.id, 0)
	path := fmt.Sprintf("/t/%d", tid)
	set := func(c *client, key, on string) (int, string) {
		code, body, _ := c.hxPost(path+"/tools", url.Values{"key": {key}, "on": {on}})
		return code, body
	}

	page := alice.get(path)
	for _, want := range []string{`id="tools-body"`, "Memory", "Memory of your other chats", "Note and tasks", "Alarm", "Mail", "asks you before each tool", "Pictures", "No picture model yet. Add one under Server → Providers"} {
		if !strings.Contains(page, want) {
			t.Errorf("the chat page lacks %q", want)
		}
	}
	if strings.Contains(page, "tools-cost") {
		t.Error("the cost note is shown in a chat without messages")
	}
	if n := strings.Count(page, `id="tools-count"`); n != 1 {
		t.Errorf("%d elements with the id tools-count", n)
	}

	// Switch memory and the mail server off.
	code, body := set(alice, store.ToolMemory, "0")
	if code != 200 || !strings.Contains(body, ">1 off<") {
		t.Fatalf("memory off: %d %q", code, body)
	}
	set(alice, mail, "0")
	off := a.st.ThreadToolsOff(tid)
	if !off[store.ToolMemory] || !off[mail] || len(off) != 2 {
		t.Fatalf("stored: %v", off)
	}
	if page := alice.get(path); !strings.Contains(page, ">2 off<") {
		t.Error("the pill does not say 2 off")
	}
	set(alice, store.ToolMemory, "1")
	if off := a.st.ThreadToolsOff(tid); off[store.ToolMemory] || !off[mail] {
		t.Fatalf("after switching memory back on: %v", off)
	}
	// What every chat has can each be switched off: the look into other chats, note and tasks, the alarm.
	for _, key := range []string{store.ToolChats, store.ToolTasks, store.ToolAlarm} {
		if code, _ := set(alice, key, "0"); code != 200 || !a.st.ThreadToolsOff(tid)[key] {
			t.Errorf("switching %q off: %d", key, code)
		}
		set(alice, key, "1")
	}

	// Not set up (no picture model yet), made up, or a server that does not exist: refused, nothing stored.
	for _, key := range []string{store.ToolPictures, "feed", "plan", "agents", "everything", "mcp:99999", ""} {
		if code, _ := set(alice, key, "0"); code != http.StatusBadRequest {
			t.Errorf("key %q: %d, want 400", key, code)
		}
	}
	if off := a.st.ThreadToolsOff(tid); len(off) != 1 {
		t.Fatalf("refused requests stored something: %v", off)
	}

	// Someone who is not signed in.
	if code, _ := set(bob, mail, "1"); code != http.StatusUnauthorized {
		t.Fatalf("without a session: %d", code)
	}
	if off := a.st.ThreadToolsOff(tid); !off[mail] {
		t.Fatalf("a refused request switched the server on: %v", off)
	}
	// A tool server that belongs to this chat alone is a row of this chat, and of no other.
	th, _ := a.st.ThreadByID(tid)
	if err := a.st.CreateThreadMCPServer(th, "Books", "http://127.0.0.1:1/mcp", "", store.ApprovalAsk); err != nil {
		t.Fatal(err)
	}
	all, _ := a.st.ThreadMCPServers(th)
	var books string
	for _, sv := range all {
		if sv.Name == "Books" {
			books = store.ToolServerKey(sv.ID)
		}
	}
	if code, _ := set(alice, books, "0"); code != 200 || !a.st.ThreadToolsOff(tid)[books] {
		t.Fatalf("the chat's own server off: %d", code)
	}
	set(alice, books, "1")
	other, _ := a.st.CreateThread(alice.id, 0)
	if code, _, _ := alice.hxPost(fmt.Sprintf("/t/%d/tools", other), url.Values{"key": {books}, "on": {"0"}}); code != http.StatusBadRequest {
		t.Fatalf("another chat switching this chat's server: %d, want 400", code)
	}
	if page := alice.get(fmt.Sprintf("/t/%d", other)); strings.Contains(page, ">Books<") {
		t.Error("another chat lists this chat's own server")
	}

	// With messages in the chat, the menu warns about the cost; after a change it says so.
	runID, _ := a.st.EnqueueMessage(tid, alice.id, "hello", 10, nil)
	a.st.FinishRun(runID, store.RunDone, "", 1)
	if !strings.Contains(alice.get(path), "tools-cost") {
		t.Error("no cost note in a chat that has messages")
	}
	if _, body := set(alice, mail, "1"); !strings.Contains(body, "Changed.") || !strings.Contains(body, "read the conversation again") {
		t.Fatalf("after a change mid-chat: %q", body)
	}
}

// On the home screen the choice is made before the chat exists and applies to its first message.
func TestToolsChosenBeforeTheFirstMessage(t *testing.T) {
	a := newApp(t)
	alice := a.owner()
	pid, _ := a.st.CreateProvider("shared", "http://127.0.0.1:1/v1", "k") // the home screen shows the message box only when a model exists
	a.st.CreateModel(pid, "chat-model", 100000, 0, 0, false)
	a.st.CreateMCPServer(alice.id, "Mail", "http://127.0.0.1:1/mcp", "", store.ApprovalAuto)
	servers, _ := a.st.ListMCPServers(alice.id)
	mail := store.ToolServerKey(servers[0].ID)

	home := alice.get("/")
	for _, want := range []string{`name="tools_menu"`, `value="memory" checked`, `value="chats" checked`, `value="tasks" checked`, `value="alarm" checked`, `value="` + mail + `" checked`} {
		if !strings.Contains(home, want) {
			t.Errorf("the home screen lacks %q", want)
		}
	}
	newest := func() int64 {
		list, _ := a.st.ListThreadsForUser(alice.id)
		var id int64
		for _, th := range list {
			id = max(id, th.ID)
		}
		return id
	}

	// Note and tasks and the alarm left ticked; memory, the other chats and mail unticked.
	if code, _, _ := alice.post("/t", url.Values{"tools_menu": {"1"}, "tool_on": {store.ToolTasks, store.ToolAlarm}}); code != http.StatusSeeOther {
		t.Fatalf("new chat: %d", code)
	}
	off := a.st.ThreadToolsOff(newest())
	if !off[store.ToolMemory] || !off[store.ToolChats] || !off[mail] || off[store.ToolTasks] || off[store.ToolAlarm] || len(off) != 3 {
		t.Fatalf("stored for the new chat: %v", off)
	}
	// A form without the menu (an older page still open): everything stays on.
	alice.post("/t", url.Values{})
	if off := a.st.ThreadToolsOff(newest()); len(off) != 0 {
		t.Fatalf("without the menu: %v", off)
	}
}
