package engine

import (
	"strings"
	"testing"

	"knitnox/internal/store"
)

// A tool server that belongs to one chat is used there, next to the servers
// from Settings, and in no other chat.
func TestChatUsesItsOwnToolServers(t *testing.T) {
	llmSrv, _ := fakeLLM(t, 0)
	mcpSrv := fakeMCP(t)
	f := setup(t, llmSrv.URL)
	chat := newChat(t, f)
	if err := f.st.CreateThreadMCPServer(chat, "clock", mcpSrv.URL, "", store.ApprovalAuto); err != nil {
		t.Fatal(err)
	}
	f.st.SetThreadTool(chat.ID, store.ToolMemory, false) // leave the server as the only tool
	f.st.SetThreadTool(chat.ID, store.ToolChats, false)
	f.st.SetThreadTool(chat.ID, store.ToolTasks, false)
	f.st.SetThreadTool(chat.ID, store.ToolAlarm, false)

	if mine, _ := f.st.ListMCPServers(f.owner); len(mine) != 0 {
		t.Fatalf("the chat's server shows up among the servers of every chat: %+v", mine)
	}
	other := newChat(t, f)
	if used, _ := f.st.ThreadMCPServers(other); len(used) != 0 {
		t.Fatalf("another chat uses the server: %+v", used)
	}
	if used, _ := f.st.ThreadMCPServers(chat); len(used) != 1 {
		t.Fatalf("the chat's servers = %+v", used)
	}

	runID := mustSubmit(t, f, chat.ID, f.owner, "what time is it")
	if r := waitRun(t, f.st, runID); r.Status != store.RunDone {
		t.Fatalf("status %s: %s", r.Status, r.Error)
	}
	msgs, _ := f.st.RunMessages(runID)
	usedTool := false
	for _, m := range msgs {
		usedTool = usedTool || m.Role == "tool"
	}
	if !usedTool {
		t.Fatal("the message did not use the chat's tool server")
	}

	// A server from Settings works in every chat, next to a chat's own.
	if err := f.st.CreateMCPServer(f.owner, "everywhere", mcpSrv.URL, "", store.ApprovalAuto); err != nil {
		t.Fatal(err)
	}
	names := func(th *store.Thread) string {
		used, _ := f.st.ThreadMCPServers(th)
		var out []string
		for _, m := range used {
			out = append(out, m.Name)
		}
		return strings.Join(out, ",")
	}
	if got := names(chat); got != "clock,everywhere" {
		t.Fatalf("the chat uses %q", got)
	}
	if got := names(other); got != "everywhere" {
		t.Fatalf("another chat uses %q", got)
	}
	if mine, _ := f.st.ListMCPServers(f.owner); len(mine) != 1 || mine[0].Name != "everywhere" {
		t.Fatalf("the servers of every chat = %+v", mine)
	}
}
