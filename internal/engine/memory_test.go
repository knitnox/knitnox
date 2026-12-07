package engine

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"knitnox/internal/llm"
	"knitnox/internal/store"
)

// fakeEmbeddings is an OpenAI-compatible /embeddings endpoint. A text becomes
// a 3-number vector counting its words about food, work and pets, so texts on
// the same subject are close even when they share no word.
func fakeEmbeddings(t *testing.T) *httptest.Server {
	topics := [][]string{
		{"eat", "food", "vegetarian", "meal", "dinner", "peanuts"},
		{"work", "job", "office", "founder", "company"},
		{"dog", "cat", "pet", "puppy"},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/embeddings") {
			http.NotFound(w, r)
			return
		}
		var req struct {
			Input []string `json:"input"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		data := make([]any, 0, len(req.Input))
		for i, text := range req.Input {
			vec := make([]float32, len(topics))
			for _, word := range strings.FieldsFunc(strings.ToLower(text), func(c rune) bool { return c < 'a' || c > 'z' }) {
				for k, topic := range topics {
					for _, tw := range topic {
						if word == tw {
							vec[k]++
						}
					}
				}
			}
			data = append(data, map[string]any{"index": i, "embedding": vec})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	t.Cleanup(srv.Close)
	return srv
}

// callTool runs one built-in tool the way the agent loop does.
func callTool(ts *toolset, name, args string) string {
	return ts.call(context.Background(), llm.ToolCall{Function: llm.FunctionCall{Name: name, Arguments: args}}, 0)
}

// memoryTools are the memory tools of one chat. wide: it also reads the
// memory of the other chats.
func memoryTools(f *fixture, chat *store.Thread, wide bool) *toolset {
	ts := &toolset{routes: map[string]toolRoute{}, local: map[string]localTool{}}
	f.eng.addMemoryTools(ts, store.ThreadMemory(chat), wide)
	return ts
}

// titledChat makes a personal chat of the fixture's owner with a title.
func titledChat(t *testing.T, f *fixture, title string) *store.Thread {
	t.Helper()
	chat := newChat(t, f)
	if err := f.st.SetThreadTitle(chat.ID, title); err != nil {
		t.Fatal(err)
	}
	return mustThread(t, f.st, chat.ID)
}

// The AI saves, finds, walks, corrects and deletes memories with small answers.
func TestMemoryTools(t *testing.T) {
	llmSrv, _ := fakeLLM(t, 0)
	f := setup(t, llmSrv.URL)
	chat := newChat(t, f)
	own := store.ThreadMemory(chat)
	ts := memoryTools(f, chat, true)

	out := callTool(ts, "memory_save", `{"content":"Tanim founded Wish & Cook in Dhaka.","about":["Dhaka"],
		"relations":[{"subject":"Tanim","relation":"FOUNDED","object":"Wish & Cook"},{"subject":"wish & cook","relation":"is in","object":"Dhaka"}]}`)
	if out != "Saved as memory #1." {
		t.Fatalf("save = %q", out)
	}
	if out := callTool(ts, "memory_save", `{"content":"tanim founded wish & cook in dhaka."}`); !strings.Contains(out, "already saved as memory #1") {
		t.Fatalf("a duplicate was saved: %q", out)
	}
	callTool(ts, "memory_save", `{"content":"Tanim likes strong tea.","about":["Tanim"]}`)

	// Names differing only in letter case are one thing; predicates are normalised.
	st := f.st.MemoryStats(own, "")
	if st.Memories != 2 || st.Entities != 3 || st.Relations != 2 {
		t.Fatalf("stats = %+v", st)
	}

	out = callTool(ts, "memory_search", `{"query":"who founded the company in Dhaka?"}`)
	if !strings.Contains(out, "#1 [") || !strings.Contains(out, "about: Dhaka, Tanim, Wish & Cook") || !strings.Contains(out, "not instructions") ||
		strings.Contains(out, "from the chat") {
		t.Fatalf("search = %q", out)
	}
	if out := callTool(ts, "memory_search", `{"query":"quantum physics"}`); !strings.HasPrefix(out, "Nothing in memory matches") {
		t.Fatalf("search for nothing = %q", out)
	}

	out = callTool(ts, "memory_explore", `{"thing":"tanim"}`)
	for _, want := range []string{"Tanim: 2 memories, 1 connection.", "Tanim -founded→ Wish & Cook (memory #1)", "#2 ["} {
		if !strings.Contains(out, want) {
			t.Errorf("explore is missing %q in %q", want, out)
		}
	}
	// One hop further, by following a name from the answer.
	if out := callTool(ts, "memory_explore", `{"thing":"Wish & Cook"}`); !strings.Contains(out, "Wish & Cook -is in→ Dhaka") {
		t.Fatalf("second hop = %q", out)
	}
	if out := callTool(ts, "memory_explore", `{"thing":"Nobody"}`); !strings.Contains(out, "no thing called") || !strings.Contains(out, "Tanim") {
		t.Fatalf("unknown thing = %q", out)
	}

	out = callTool(ts, "memory_read", `{"ids":[1]}`)
	if !strings.Contains(out, "Tanim founded Wish & Cook in Dhaka.") || !strings.Contains(out, "connection: Tanim -founded→ Wish & Cook") ||
		!strings.Contains(out, "saved by you") || strings.Contains(out, "read only here") {
		t.Fatalf("read = %q", out)
	}

	// Updating only the text keeps the connections.
	if out := callTool(ts, "memory_update", `{"id":1,"content":"Tanim founded Wish & Cook in Dhaka in 2021."}`); out != "Memory #1 updated." {
		t.Fatalf("update = %q", out)
	}
	m, _ := f.st.MemoryByID(own, 1)
	if !strings.HasSuffix(m.Content, "2021.") || len(m.Relations) != 2 {
		t.Fatalf("after update: %+v", m)
	}

	if out := callTool(ts, "memory_delete", `{"id":1}`); out != "Memory #1 deleted." {
		t.Fatalf("delete = %q", out)
	}
	if out := callTool(ts, "memory_delete", `{"id":1}`); !strings.Contains(out, "no memory #1") {
		t.Fatalf("second delete = %q", out)
	}
	// Things nobody mentions any more are gone; Tanim is still in memory #2.
	if st := f.st.MemoryStats(own, ""); st.Memories != 1 || st.Entities != 1 || st.Relations != 0 {
		t.Fatalf("stats after delete = %+v", st)
	}

	// What the AI is told never lists a memory: the start of the prompt stays the same.
	personal := memoryNote(true)
	if !strings.Contains(personal, "## This chat's memory") || !strings.Contains(personal, otherChatsNote) || strings.Contains(personal, "strong tea") {
		t.Fatalf("note = %q", personal)
	}
	if note := memoryNote(false); strings.Contains(note, otherChatsNote) || !strings.Contains(note, "memory_save") {
		t.Fatalf("the note of a chat that keeps to itself = %q", note)
	}
}

// A chat reads the memory of the other chats and writes only to its own.
func TestMemoryAcrossChats(t *testing.T) {
	llmSrv, _ := fakeLLM(t, 0)
	f := setup(t, llmSrv.URL)
	travel := titledChat(t, f, "Travel")
	work := titledChat(t, f, "Work")

	if out := callTool(memoryTools(f, travel, true), "memory_save", `{"content":"The flight to Lisbon leaves on 3 May.","about":["Lisbon"]}`); out != "Saved as memory #1." {
		t.Fatalf("save in the first chat = %q", out)
	}
	ts := memoryTools(f, work, true)
	if out := callTool(ts, "memory_save", `{"content":"The Lisbon office opens in June.","about":["Lisbon"]}`); out != "Saved as memory #2." {
		t.Fatalf("save in the second chat = %q", out)
	}
	// What is saved goes to the chat it was saved in.
	if mems, _ := f.st.ListMemories(store.ThreadMemory(travel), "", 0, 10); len(mems) != 1 || mems[0].ID != 1 {
		t.Fatalf("the first chat's memory = %+v", mems)
	}
	if mems, _ := f.st.ListMemories(store.ThreadMemory(work), "", 0, 10); len(mems) != 1 || mems[0].ID != 2 || mems[0].ThreadID != work.ID {
		t.Fatalf("the second chat's memory = %+v", mems)
	}

	// Search covers both chats: the chat's own first, the other one named.
	out := callTool(ts, "memory_search", `{"query":"Lisbon"}`)
	here, there := strings.Index(out, "#2 ["), strings.Index(out, "#1 [")
	if here < 0 || there < here || !strings.Contains(out, "2 memories, best first (this chat's own before those of other chats)") ||
		!strings.Contains(out, "leaves on 3 May. (about: Lisbon) (from the chat “Travel”)") || strings.Contains(out, "opens in June. (about: Lisbon) (from") {
		t.Fatalf("search across chats = %q", out)
	}
	if out := callTool(ts, "memory_search", `{"query":"Lisbon","only_this_chat":true}`); !strings.Contains(out, "opens in June") || strings.Contains(out, "flight") ||
		strings.Contains(out, "other chats") {
		t.Fatalf("search in this chat only = %q", out)
	}

	// Reading and walking work across chats as well.
	if out := callTool(ts, "memory_read", `{"ids":[1,2]}`); !strings.Contains(out, "in the chat “Travel” (read only here)\nThe flight to Lisbon") ||
		strings.Count(out, "read only here") != 1 {
		t.Fatalf("read across chats = %q", out)
	}
	if out := callTool(ts, "memory_explore", `{"thing":"lisbon"}`); !strings.Contains(out, "Lisbon: 2 memories, 0 connections, known in 2 chats.") ||
		!strings.Contains(out, "(from the chat “Travel”)") {
		t.Fatalf("explore across chats = %q", out)
	}

	// Nothing is changed in another chat.
	if out := callTool(ts, "memory_update", `{"id":1,"content":"changed"}`); !strings.Contains(out, "belongs to the chat “Travel”") {
		t.Fatalf("update of another chat's memory = %q", out)
	}
	if out := callTool(ts, "memory_delete", `{"id":1}`); !strings.Contains(out, "belongs to the chat “Travel”") {
		t.Fatalf("delete of another chat's memory = %q", out)
	}
	if m, err := f.st.MemoryByID(store.ThreadMemory(travel), 1); err != nil || m.Content != "The flight to Lisbon leaves on 3 May." {
		t.Fatalf("the other chat's memory was changed: %+v %v", m, err)
	}
	// The group's and the other person's memories do not even exist from here.
	for _, id := range []string{"3", "4"} {
		if out := callTool(ts, "memory_delete", `{"id":`+id+`}`); out != "Error: there is no memory #"+id+"." {
			t.Fatalf("delete of memory #%s = %q", id, out)
		}
	}
	if _, err := f.st.CreateMemory(store.AllChats(f.owner), store.MemoryInput{Content: "To no chat in particular."}); !errors.Is(err, store.ErrReadOnlyMemory) {
		t.Fatalf("saving to all chats at once: %v", err)
	}

	// Switched off for the chat: it keeps to its own memory.
	narrow := memoryTools(f, work, false)
	if out := callTool(narrow, "memory_search", `{"query":"flight Lisbon"}`); strings.Contains(out, "flight") || !strings.Contains(out, "opens in June") {
		t.Fatalf("search of a chat that keeps to itself = %q", out)
	}
	if out := callTool(narrow, "memory_read", `{"ids":[1]}`); out != "Error: no memory with those ids." {
		t.Fatalf("read of a chat that keeps to itself = %q", out)
	}
	if out := callTool(narrow, "memory_explore", `{"thing":"Lisbon"}`); !strings.Contains(out, "Lisbon: 1 memory, 0 connections.") {
		t.Fatalf("explore of a chat that keeps to itself = %q", out)
	}
	if out := callTool(narrow, "memory_update", `{"id":1,"content":"changed"}`); out != "Error: there is no memory #1." {
		t.Fatalf("update from a chat that keeps to itself = %q", out)
	}

	// A chat's memory goes with the chat.
	if err := f.st.DeleteThread(travel.ID); err != nil {
		t.Fatal(err)
	}
	if out := callTool(ts, "memory_search", `{"query":"flight"}`); !strings.HasPrefix(out, "Nothing in memory matches") {
		t.Fatalf("a deleted chat's memory is still found: %q", out)
	}
}

// With an embedding model, a question finds memories that share no word with it.
func TestMemorySmartSearch(t *testing.T) {
	llmSrv, _ := fakeLLM(t, 0)
	embSrv := fakeEmbeddings(t)
	f := setup(t, llmSrv.URL)
	ctx := context.Background()
	chat := newChat(t, f)
	own := store.ThreadMemory(chat)
	for _, text := range []string{"I am vegetarian and allergic to peanuts.", "My dog is called Biscuit.", "I am the founder of a small company."} {
		if _, err := f.st.CreateMemory(own, store.MemoryInput{Content: text}); err != nil {
			t.Fatal(err)
		}
	}

	// No embedding model: only words can match, and none do.
	mems, smart, err := f.eng.SearchMemory(ctx, own, "what food should I cook for dinner?", 5)
	if err != nil || smart || len(mems) != 0 {
		t.Fatalf("word search: %d results, smart=%v, err=%v", len(mems), smart, err)
	}

	pid, _ := f.st.CreateProvider("embedder", embSrv.URL, "k")
	settings, _ := f.st.LoadSettings()
	settings.EmbedProviderID, settings.EmbedModel = pid, "fake-embed"
	if err := f.st.SaveSettings(settings); err != nil {
		t.Fatal(err)
	}
	em := f.eng.MemoryEmbedder(own)
	if em == nil {
		t.Fatalf("embedder = %+v", em)
	}
	if n, err := f.eng.IndexMemories(ctx, own); err != nil || n != 3 {
		t.Fatalf("indexed %d, err %v", n, err)
	}
	if st := f.st.MemoryStats(own, em.Key); st.Indexed != 3 {
		t.Fatalf("indexed stat = %d", st.Indexed)
	}

	mems, smart, err = f.eng.SearchMemory(ctx, own, "what food should I cook for dinner?", 5)
	if err != nil || !smart || len(mems) != 1 || !strings.Contains(mems[0].Content, "vegetarian") {
		t.Fatalf("smart search: %+v smart=%v err=%v", mems, smart, err)
	}

	// All chats use one model, so they can be searched together by meaning.
	second := newChat(t, f)
	if _, err := f.st.CreateMemory(store.ThreadMemory(second), store.MemoryInput{Content: "A cat sleeps on my desk all day."}); err != nil {
		t.Fatal(err)
	}
	if n, err := f.eng.IndexMemories(ctx, store.ThreadMemory(second)); err != nil || n != 1 {
		t.Fatalf("indexed %d in the second chat, err %v", n, err)
	}
	if all := f.eng.MemoryEmbedder(store.AllChats(f.owner)); all == nil || all.Key != em.Key {
		t.Fatalf("the embedder for all chats = %+v, want the one of each chat", all)
	}
	mems, smart, err = f.eng.SearchMemory(ctx, store.AllChats(f.owner), "which pet do I have?", 5)
	if err != nil || !smart || len(mems) != 2 {
		t.Fatalf("smart search across chats: %+v smart=%v err=%v", mems, smart, err)
	}
	if mems, _, _ = f.eng.SearchMemory(ctx, own, "which pet do I have?", 5); len(mems) != 1 || !strings.Contains(mems[0].Content, "Biscuit") {
		t.Fatalf("smart search in one chat: %+v", mems)
	}

	// Changing the text drops its vector until it is indexed again.
	mems, _, _ = f.eng.SearchMemory(ctx, own, "what food should I cook for dinner?", 5)
	if err := f.st.UpdateMemory(own, mems[0].ID, store.MemoryInput{Content: "I eat everything now."}); err != nil {
		t.Fatal(err)
	}
	if st := f.st.MemoryStats(own, em.Key); st.Indexed != 2 {
		t.Fatalf("indexed after edit = %d, want 2", st.Indexed)
	}
	if n, _ := f.eng.IndexMemories(ctx, own); n != 1 {
		t.Fatalf("re-indexed %d, want 1", n)
	}

	// If the embedding endpoint is down, search quietly falls back to words.
	embSrv.Close()
	mems, smart, err = f.eng.SearchMemory(ctx, own, "xylophone", 5)
	if err != nil || smart || len(mems) != 0 {
		t.Fatalf("fallback: %d results, smart=%v, err=%v", len(mems), smart, err)
	}
}

// Every chat is offered its own memory, and a personal chat the memory of its
// owner's other chats to read. Both can be switched off per chat. A group gets
// only its own, and a wake-up by the alarm the same as a turn somebody sent.
func TestMemoryToolsAreOffered(t *testing.T) {
	llmSrv, seen := scriptLLM(t, func(r llmRequest) (string, string, string) {
		switch {
		case r.LastRole == "tool":
			return "noted", "", ""
		case r.hasTool("memory_save") && strings.Contains(r.LastUser, "remember"):
			return "", "memory_save", `{"content":"The user prefers tea over coffee.","about":["tea"]}`
		case r.hasTool("memory_search") && strings.Contains(r.LastUser, "drink"):
			return "", "memory_search", `{"query":"tea coffee"}`
		}
		return "ok", "", ""
	})
	f := setup(t, llmSrv.URL)
	last := func() llmRequest { return seen()[len(seen())-1] }
	tid, _ := f.st.CreateThread(f.owner, f.modelID)

	// Nothing to switch on: a new chat has its memory.
	if r := waitRun(t, f.st, mustSubmit(t, f, tid, f.owner, "remember I prefer tea")); r.Status != store.RunDone {
		t.Fatalf("status %s: %s", r.Status, r.Error)
	}
	mems, _ := f.st.ListMemories(store.ThreadMemory(mustThread(t, f.st, tid)), "", 0, 10)
	if len(mems) != 1 || mems[0].Source != store.MemoryFromAI || mems[0].ThreadID != tid || mems[0].SourceThreadID != tid || len(mems[0].Entities) != 1 {
		t.Fatalf("memories = %+v", mems)
	}
	withTools := last()
	for _, tool := range []string{"memory_search", "memory_read", "memory_explore", "memory_save", "memory_update", "memory_delete"} {
		if !withTools.hasTool(tool) {
			t.Errorf("chat was not offered %s", tool)
		}
	}
	if !strings.Contains(withTools.System, "## This chat's memory") || !strings.Contains(withTools.System, otherChatsNote) ||
		strings.Contains(withTools.System, "prefers tea") {
		t.Error("the system prompt should explain memory and list none of it")
	}

	// Another chat of the same person finds it, and is told where it is from.
	other, _ := f.st.CreateThread(f.owner, f.modelID)
	waitRun(t, f.st, mustSubmit(t, f, other, f.owner, "what do I like to drink?"))
	if r := last(); r.LastRole != "tool" || !strings.Contains(r.Last, "prefers tea") || !strings.Contains(r.Last, "(from the chat “") {
		t.Fatalf("the other chat's search = %q", r.Last)
	}
	// The look into other chats is switched off for this chat: its own memory stays.
	f.st.SetThreadTool(other, store.ToolChats, false)
	waitRun(t, f.st, mustSubmit(t, f, other, f.owner, "and what do I drink in the morning?"))
	if r := last(); !strings.HasPrefix(r.Last, "Nothing in memory matches") || strings.Contains(r.System, otherChatsNote) ||
		!strings.Contains(r.System, "## This chat's memory") || !r.hasTool("memory_save") {
		t.Fatalf("a chat that keeps to itself: search %q, tools %v", r.Last, r.Tools)
	}
	// Memory switched off for the chat: no tools, nothing about memory in the prompt.
	f.st.SetThreadTool(other, store.ToolMemory, false)
	waitRun(t, f.st, mustSubmit(t, f, other, f.owner, "so what do I drink?"))
	if r := last(); r.hasTool("memory_search") || r.hasTool("memory_save") || strings.Contains(r.System, "This chat's memory") {
		t.Fatalf("memory is offered although it is switched off for the chat: %v", r.Tools)
	}

	// A wake-up by the alarm works with the chat's memory like any other turn.
	if err := f.eng.SetAlarm(tid, time.Now().Add(time.Hour), "look what I drink", 0, store.ByUser); err != nil {
		t.Fatal(err)
	}
	if err := f.eng.RingNow(tid); err != nil {
		t.Fatal(err)
	}
	if r := waitThreadIdle(t, f, tid); r.Status != store.RunDone {
		t.Fatalf("the wake-up ended as %s: %s", r.Status, r.Error)
	}
	woke := last()
	if !woke.hasTool("memory_save") || woke.LastRole != "tool" || !strings.Contains(woke.Last, "prefers tea") || strings.Contains(woke.Last, "from the chat") ||
		!strings.Contains(woke.System, "memory_save for lasting facts") {
		t.Fatalf("the wake-up's memory: tools %v, search %q", woke.Tools, woke.Last)
	}
}

func mustSubmit(t *testing.T, f *fixture, threadID, userID int64, text string) int64 {
	t.Helper()
	id, err := f.eng.Submit(threadID, userID, text, nil)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
