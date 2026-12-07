package engine

import (
	"strings"
	"testing"

	"knitnox/internal/store"
)

// What the owner switches off in a chat's Tools menu is not offered to the
// AI in that chat, and other chats are not affected.
func TestToolsSwitchedOffForOneChat(t *testing.T) {
	llmSrv, seen := scriptLLM(t, func(llmRequest) (string, string, string) { return "ok", "", "" })
	mp := newMediaProvider(t)
	f := setup(t, llmSrv.URL)
	mcpSrv := fakeMCP(t)
	if err := f.st.CreateMCPServer(f.owner, "lookup", mcpSrv.URL, "", store.ApprovalAuto); err != nil {
		t.Fatal(err)
	}
	servers, _ := f.st.ListMCPServers(f.owner)
	serverKey := store.ToolServerKey(servers[0].ID)
	f.st.SetFeedEnabled(f.owner, true)
	pid, _ := f.st.CreateProvider("media", mp.URL, "k")
	f.st.CreateModelKind(pid, "img-1", store.ModelImage, 0, 0, 0, false)

	chat, _ := f.st.CreateThread(f.owner, f.modelID)
	other, _ := f.st.CreateThread(f.owner, f.modelID)
	offered := func(threadID int64) llmRequest {
		t.Helper()
		if r := waitRun(t, f.st, mustSubmit(t, f, threadID, f.owner, "hello")); r.Status != store.RunDone {
			t.Fatalf("run = %+v", r)
		}
		return seen()[len(seen())-1]
	}
	has := func(r llmRequest, part string) bool {
		for _, name := range r.Tools {
			if strings.Contains(name, part) {
				return true
			}
		}
		return false
	}
	groups := map[string]string{ // switch -> a tool that belongs to it
		store.ToolMemory: "memory_search", store.ToolTasks: "task_add", store.ToolAlarm: "alarm_set", store.ToolFeed: "feed_post",
		store.ToolPictures: "make_picture", serverKey: "_lookup",
	}
	// Looking into the memory of the person's other chats is one more switch: it changes how
	// memory_search is described, not which tools there are.
	if sys := offered(chat).System; !strings.Contains(sys, otherChatsNote) {
		t.Fatalf("the prompt does not say that the other chats can be searched:\n%s", sys)
	}
	f.st.SetThreadTool(chat, store.ToolChats, false)
	if r := offered(chat); strings.Contains(r.System, otherChatsNote) || !has(r, "memory_search") {
		t.Fatal("switching the other chats off should keep the chat's own memory and stop the look into the others")
	}
	f.st.SetThreadTool(chat, store.ToolChats, true)

	all := offered(chat)
	for key, tool := range groups {
		if !has(all, tool) {
			t.Fatalf("with nothing switched off, %s (%s) is not offered: %v", tool, key, all.Tools)
		}
	}

	// One at a time: only that group goes.
	for key, tool := range groups {
		if err := f.st.SetThreadTool(chat, key, false); err != nil {
			t.Fatal(err)
		}
		r := offered(chat)
		if has(r, tool) {
			t.Errorf("%s is switched off but %s is still offered", key, tool)
		}
		for otherKey, otherTool := range groups {
			if otherKey != key && !has(r, otherTool) {
				t.Errorf("switching %s off also took %s away", key, otherTool)
			}
		}
		f.st.SetThreadTool(chat, key, true)
	}

	// Everything off: no tools at all, and the prompt no longer explains them.
	for key := range groups {
		f.st.SetThreadTool(chat, key, false)
	}
	none := offered(chat)
	if len(none.Tools) != 0 {
		t.Fatalf("everything is off but these are offered: %v", none.Tools)
	}
	for _, word := range []string{"make_picture", "## Feed", "memory_search", "task_add", "alarm_set", "<chat_state>"} {
		if strings.Contains(none.System, word) {
			t.Errorf("the system prompt still mentions %q", word)
		}
	}
	if r := offered(other); !has(r, "memory_search") || !has(r, "_lookup") || !has(r, "make_picture") {
		t.Fatalf("another chat lost its tools: %v", r.Tools)
	}

	if err := f.st.SetThreadTool(chat, "mcp:abc", false); err != store.ErrBadToolKey {
		t.Fatalf("a made-up key: %v", err)
	}
	if err := f.st.SetThreadTool(chat, "everything", false); err != store.ErrBadToolKey {
		t.Fatalf("a made-up group: %v", err)
	}
}

// Nobody has to choose a model first: the first one of its kind is used. A
// chosen one wins, and a kind can be turned off.
func TestMediaModelDefaults(t *testing.T) {
	mp := newMediaProvider(t)
	f := setup(t, mp.URL)
	model := func(kind string) string {
		m, _, err := f.st.FeedMediaModel(f.owner, kind)
		if err != nil {
			t.Fatal(err)
		}
		if m == nil {
			return ""
		}
		return m.Name
	}
	if got := model(store.MediaImage); got != "" {
		t.Fatalf("with nothing set up: %q", got)
	}

	// Models are added under Providers: they work without visiting the Feed settings.
	first := sharedProvider(t, f)
	f.st.CreateModelKind(first, "first-img", store.ModelImage, 0, 0, 0, false)
	f.st.CreateModelKind(first, "first-tts", store.ModelVoice, 0, 0, 0, false)
	if model(store.MediaImage) != "first-img" || model(store.MediaVoice) != "first-tts" {
		t.Fatalf("picture %q, voice %q", model(store.MediaImage), model(store.MediaVoice))
	}
	if pic, voice := f.eng.CanMakeInChat(f.owner); !pic || !voice {
		t.Fatal("the models cannot be used in a chat")
	}

	// Another one is picked, or pictures are turned off: both are respected.
	second, _ := f.st.CreateProvider("second", mp.URL, "k")
	f.st.CreateModelKind(second, "second-img", store.ModelImage, 0, 0, 0, false)
	if got := model(store.MediaImage); got != "first-img" {
		t.Fatalf("a second model took over by itself: %q", got)
	}
	f.st.SaveFeedModels(f.owner, store.FeedModels{Image: f.st.ModelIDByName(second, "second-img")})
	if got := model(store.MediaImage); got != "second-img" {
		t.Fatalf("after choosing the second: %q", got)
	}
	f.st.SaveFeedModels(f.owner, store.FeedModels{Image: -1})
	if got := model(store.MediaImage); got != "" {
		t.Fatalf("after turning pictures off: %q", got)
	}
}
