package web

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"knitnox/internal/store"
)

// addModelNamed adds one more chat model and returns its id.
func (a *app) addModelNamed(name string) int64 {
	pid, err := a.st.CreateProvider("other", "http://127.0.0.1:1/v1", "k")
	if err != nil {
		a.t.Fatal(err)
	}
	a.st.CreateModel(pid, name, 8000, 0, 0, true)
	return a.st.ModelIDByName(pid, name)
}

// anonGet loads a page with no session at all, as someone who is not the owner would.
func (a *app) anonGet(path string) (int, string, http.Header) {
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := c.Get(a.srv.URL + path)
	if err != nil {
		a.t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b), r.Header
}

// A chat's memory page: only the AI writes there, the owner deletes what is
// wrong, and can look through the memory of all chats at once.
func TestChatMemoryPage(t *testing.T) {
	a := newApp(t)
	alice := a.owner()
	visitor := a.visitor()
	visitor.csrf = alice.csrf
	solo, _ := a.st.CreateThread(alice.id, 0)
	soloThread, _ := a.st.ThreadByID(solo)
	mem := store.ThreadMemory(soloThread)
	launch, _ := a.st.CreateMemory(mem, store.MemoryInput{Content: "The launch is in March.", Source: store.MemoryFromAI, ThreadID: solo})
	tests, _ := a.st.CreateMemory(mem, store.MemoryInput{Content: "Sam writes the tests.", About: []string{"Sam"}, Source: store.MemoryFromAI, ThreadID: solo})
	other, _ := a.st.CreateThread(alice.id, 0)
	otherThread, _ := a.st.ThreadByID(other)
	a.st.UpdateThreadSettings(other, "Trip to Lisbon", 0, "")
	otherMem := store.ThreadMemory(otherThread)
	flight, _ := a.st.CreateMemory(otherMem, store.MemoryInput{Content: "The flight leaves at seven.", Source: store.MemoryFromAI})
	path := fmt.Sprintf("/t/%d/memory", solo)
	opath := fmt.Sprintf("/t/%d/memory", other)

	page := alice.get(path)
	for _, want := range []string{"The launch is in March.", "Sam writes the tests.", "What the AI keeps in this chat", "Only the AI adds and changes facts",
		"All my chats", `href="/admin/settings#memory"`} {
		if !strings.Contains(page, want) {
			t.Errorf("the memory page lacks %q", want)
		}
	}
	if strings.Contains(page, "flight leaves") {
		t.Fatal("another chat's fact shows up in this chat's memory")
	}
	if strings.Contains(page, `name="content"`) || strings.Contains(page, "/edit") {
		t.Error("the page offers to add or edit a fact")
	}
	for _, gone := range []string{"from a message by", "Group memory", "the group", "Embedding model for your chats", `action="` + path + `/settings"`} {
		if strings.Contains(page, gone) {
			t.Errorf("the memory page still says %q", gone)
		}
	}
	if n := strings.Count(page, `aria-label="Delete this memory"`); n != 2 {
		t.Errorf("%d delete buttons, want 2", n)
	}
	if found := alice.get(path + "?q=launch"); !strings.Contains(found, "The launch is in March.") || strings.Contains(found, "Sam writes") {
		t.Error("search in the memory is wrong")
	}

	// All chats at once: each fact says which chat it is from, and is deleted through that chat.
	all := alice.get(path + "?all=1")
	for _, want := range []string{"The launch is in March.", "The flight leaves at seven.", "Trip to Lisbon", fmt.Sprintf(`hx-post="/t/%d/memory/`, other)} {
		if !strings.Contains(all, want) {
			t.Errorf("the memory of all chats lacks %q", want)
		}
	}

	// Nothing without a session.
	for _, p := range []string{path, path + "?all=1", path + "/things", path + "/graph"} {
		if visitor.getStatus(p) == http.StatusOK {
			t.Fatalf("a visitor can open %s", p)
		}
	}
	del := func(c *client, base string, id int64) int {
		code, _, _ := c.hxPost(fmt.Sprintf("%s/%d/delete", base, id), url.Values{})
		return code
	}
	if code := del(visitor, path, launch); code != http.StatusUnauthorized {
		t.Fatalf("a visitor deleting: %d", code)
	}
	if code, _, _ := visitor.post(path+"/clear", url.Values{}); code != http.StatusUnauthorized {
		t.Fatalf("a visitor emptying the memory: %d", code)
	}
	// One chat's page cannot reach into another chat's memory.
	if code := del(alice, path, flight); code != http.StatusNotFound {
		t.Fatalf("deleting another chat's fact through this chat: %d", code)
	}
	if left, _ := a.st.ListMemories(otherMem, "", 0, 10); len(left) != 1 {
		t.Fatalf("the other chat's memory: %+v", left)
	}
	if code := del(alice, path, launch); code != 200 {
		t.Fatalf("deleting a fact: %d", code)
	}
	if left, _ := a.st.ListMemories(mem, "", 0, 10); len(left) != 1 || left[0].ID != tests {
		t.Fatalf("left in the memory: %+v", left)
	}
	if code, _, _ := alice.hxPost(path+"/settings", url.Values{"embed_model": {"x"}}); code != http.StatusNotFound && code != http.StatusMethodNotAllowed {
		t.Errorf("the per-chat embedding form still answers: %d", code)
	}
	for _, old := range []string{"/memory", "/memory/things", "/memory/settings"} {
		if code := alice.getStatus(old); code != http.StatusNotFound {
			t.Errorf("the page %s of the old Memory feature still answers: %d", old, code)
		}
	}

	// Starting over: the owner empties one chat's memory; the other chats keep theirs.
	if code, _, h := alice.post(path+"/clear", url.Values{}); code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "done=wiped") {
		t.Fatalf("emptying a chat's memory: %d", code)
	}
	if left, _ := a.st.ListMemories(mem, "", 0, 10); len(left) != 0 {
		t.Fatalf("left after emptying: %+v", left)
	}
	if left, _ := a.st.ListMemories(otherMem, "", 0, 10); len(left) != 1 {
		t.Fatalf("another chat lost its memory: %+v", left)
	}
	if page := alice.get(opath); !strings.Contains(page, "The flight leaves at seven.") {
		t.Fatal("the other chat's memory page lost its fact")
	}
}

// The things and connections of a chat's memory: the owner walks them on a
// map, nobody else can, and nothing there can be changed.
func TestChatMemoryThings(t *testing.T) {
	a := newApp(t)
	alice := a.owner()
	visitor := a.visitor()
	tid, _ := a.st.CreateThread(alice.id, 0)
	th, _ := a.st.ThreadByID(tid)
	mem := store.ThreadMemory(th)
	otherID, _ := a.st.CreateThread(alice.id, 0)
	otherThread, _ := a.st.ThreadByID(otherID)
	otherMem := store.ThreadMemory(otherThread)
	a.st.CreateMemory(mem, store.MemoryInput{Content: "Sam writes the tests for Apollo.", About: []string{"Lisbon"}, Source: store.MemoryFromAI, ThreadID: tid,
		Relations: []store.RelationInput{{Subject: "Sam", Predicate: "writes tests for", Object: "Apollo"}}})
	a.st.CreateMemory(otherMem, store.MemoryInput{Content: "Private.",
		Relations: []store.RelationInput{{Subject: "Zed", Predicate: "knows", Object: "Yara"}}})
	base := fmt.Sprintf("/t/%d/memory", tid)
	obase := fmt.Sprintf("/t/%d/memory", otherID)
	apollo, _ := a.st.EntityByName(mem, "Apollo")
	zed, _ := a.st.EntityByName(otherMem, "Zed")
	thing := fmt.Sprintf("%s/things/%d", base, apollo.ID)

	// The memory list leads to the things, and each name is a link.
	list := alice.get(base)
	for _, want := range []string{base + `/things"`, thing + `">Apollo</a>`, `class="chip thing-chip" href="` + base + "/things/"} {
		if !strings.Contains(list, want) {
			t.Errorf("the memory list lacks %q", want)
		}
	}
	if strings.Contains(list, "memory.js") {
		t.Error("the memory list loads the map's script, which it does not need")
	}

	// The list of things with the map.
	page := alice.get(base + "/things")
	for _, want := range []string{"Things and how they connect", `id="mem-graph"`, `data-src="` + base + `/graph"`, `data-things="` + base + `/things"`,
		`src="/static/memory.js`, ">Apollo<", ">Sam<", ">Lisbon<", "This chat's best-connected things"} {
		if !strings.Contains(page, want) {
			t.Errorf("the things page lacks %q", want)
		}
	}
	if strings.Contains(page, "Zed") {
		t.Fatal("another chat's thing shows up among this chat's things")
	}
	if found := alice.get(base + "/things?q=apo"); !strings.Contains(found, ">Apollo<") || strings.Contains(found, ">Lisbon<") || strings.Contains(found, `id="mem-graph"`) {
		t.Error("finding a thing by name is wrong")
	}

	// One thing: its connections, its memories, the map around it, and no way to change it.
	page = alice.get(thing)
	for _, want := range []string{"<h2>Apollo</h2>", "<i>writes tests for</i>", "Sam writes the tests for Apollo.", fmt.Sprintf(`data-focus="%d"`, apollo.ID),
		`aria-label="Delete this memory"`} {
		if !strings.Contains(page, want) {
			t.Errorf("the page of a thing lacks %q", want)
		}
	}
	for _, not := range []string{"Rename this thing", `name="name"`, `name="content"`, "/edit", "Save name", "from a message by"} {
		if strings.Contains(page, not) {
			t.Errorf("the page of a thing offers to change something, or names a sender: %q", not)
		}
	}
	if code, _, _ := alice.post(thing, url.Values{"name": {"Renamed"}}); code == http.StatusSeeOther || code == http.StatusOK {
		t.Fatalf("renaming a thing: %d", code)
	}
	if e, err := a.st.EntityByID(mem, apollo.ID); err != nil || e.Name != "Apollo" {
		t.Fatalf("the thing after trying to rename it: %+v %v", e, err)
	}

	// The map's data.
	graph := alice.get(base + "/graph")
	if !strings.Contains(graph, `"name":"Apollo"`) || !strings.Contains(graph, `"p":"writes tests for"`) || strings.Contains(graph, "Zed") {
		t.Fatalf("the graph = %s", graph)
	}
	if around := alice.get(fmt.Sprintf("%s/graph?focus=%d", base, apollo.ID)); !strings.Contains(around, `"name":"Sam"`) {
		t.Fatalf("the graph around a thing = %s", around)
	}

	// Closed without a session, and one chat's pages cannot reach into another chat's memory.
	for _, p := range []string{base + "/things", thing, base + "/graph"} {
		if code := visitor.getStatus(p); code == http.StatusOK {
			t.Errorf("a visitor GET %s = %d", p, code)
		}
	}
	for _, p := range []string{fmt.Sprintf("%s/things/%d", base, zed.ID), fmt.Sprintf("%s/graph?focus=%d", base, zed.ID),
		fmt.Sprintf("%s/things/%d", obase, apollo.ID), fmt.Sprintf("%s/graph?focus=%d", obase, apollo.ID)} {
		if code := alice.getStatus(p); code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", p, code)
		}
	}
	if graph := alice.get(obase + "/graph"); !strings.Contains(graph, `"name":"Zed"`) || strings.Contains(graph, "Apollo") {
		t.Fatalf("the graph of the other chat = %s", graph)
	}
}

// The read-only link of a chat: anyone who has it can read, nobody
// can write, it shows the chat as it was when last updated, and tool results
// only when the owner says so.
func TestReadOnlyLink(t *testing.T) {
	a := newApp(t)
	alice := a.owner()
	bob := a.visitor() // someone who has the link and no account
	bob.csrf = alice.csrf
	tid, _ := a.st.CreateThread(alice.id, 0)
	a.st.SetThreadTitle(tid, "Bread plan")
	run1, _ := a.st.EnqueueMessage(tid, alice.id, "how do I bake bread?", 10, nil)
	a.st.CreateMessage(&store.Message{ThreadID: tid, RunID: run1, Role: "assistant",
		ToolCalls: `[{"id":"c1","type":"function","function":{"name":"memory_search","arguments":"{\"query\":\"flour\"}"}}]`})
	a.st.CreateMessage(&store.Message{ThreadID: tid, RunID: run1, Role: "tool", Content: "TOOLSECRET likes rye", ToolCallID: "c1", ToolName: "memory_search"})
	a.st.CreateMessage(&store.Message{ThreadID: tid, RunID: run1, Role: "assistant", Content: "Mix flour and water."})
	a.st.FinishRun(run1, store.RunDone, "", 2)
	path := fmt.Sprintf("/t/%d", tid)

	if code, _, _ := a.anonGet("/s/nothing"); code != http.StatusNotFound {
		t.Fatalf("a link that does not exist: %d", code)
	}
	if code, _, _ := bob.hxPost(path+"/share", url.Values{}); code != http.StatusUnauthorized {
		t.Fatalf("someone else making a link: %d", code)
	}
	if code, body, _ := alice.hxPost(path+"/share", url.Values{}); code != 200 || !strings.Contains(body, "/s/") {
		t.Fatalf("making the link: %d", code)
	}
	sh, err := a.st.ShareOf(tid)
	if err != nil || len(sh.Token) != 32 || sh.ShowTools {
		t.Fatalf("the link = %+v, %v", sh, err)
	}
	link := "/s/" + sh.Token

	// No account needed. Text yes, tools no, nothing to send, not for search engines.
	code, page, h := a.anonGet(link)
	if code != 200 {
		t.Fatalf("opening the link without an account: %d", code)
	}
	for _, want := range []string{"Bread plan", "how do I bake bread?", "Mix flour and water.", "Read-only copy", "alice"} {
		if !strings.Contains(page, want) {
			t.Errorf("the shared page lacks %q", want)
		}
	}
	for _, not := range []string{"TOOLSECRET", "memory_search", "<form", "<textarea", "data-csrf", `id="sidebar"`} {
		if strings.Contains(page, not) {
			t.Errorf("the shared page contains %q", not)
		}
	}
	if !strings.Contains(h.Get("X-Robots-Tag"), "noindex") || h.Get("Cache-Control") != "no-store" {
		t.Errorf("headers of the shared page: %v", h)
	}
	// The chat itself stays closed to everyone else.
	if code, _, _ := a.anonGet(path); code == 200 {
		t.Fatal("the chat page opens without an account")
	}
	if bob.getStatus(path) == http.StatusOK || bob.getStatus(path+"/messages") == http.StatusOK {
		t.Fatal("a visitor can open a chat because it has a link")
	}
	if code, _, _ := bob.post(path+"/messages", url.Values{"content": {"hi"}}); code != http.StatusUnauthorized {
		t.Fatalf("writing into a shared chat: %d", code)
	}
	if msgs, _ := a.st.AllMessages(tid); len(msgs) != 4 {
		t.Fatalf("%d messages after a visitor tried to write, want 4", len(msgs))
	}

	// What is written later stays private until the owner updates the link.
	png := []byte("\x89PNG\r\n\x1a\n not really a picture")
	att, err := a.st.SaveUpload(png, "image/png", "oven.png", store.KindImage, "")
	if err != nil {
		t.Fatal(err)
	}
	run2, _ := a.st.EnqueueMessage(tid, alice.id, "LATER and private", 10, []store.NewAttachment{att})
	a.st.CreateMessage(&store.Message{ThreadID: tid, RunID: run2, Role: "assistant", Content: "Noted."})
	a.st.FinishRun(run2, store.RunDone, "", 1)
	msgs, _ := a.st.RunMessages(run2)
	files, _ := a.st.AttachmentsByMessage([]int64{msgs[0].ID})
	file := fmt.Sprintf("%s/files/%d", link, files[msgs[0].ID][0].ID)
	if _, page, _ := a.anonGet(link); strings.Contains(page, "LATER and private") {
		t.Fatal("a message written after sharing is shown by the link")
	}
	if code, _, _ := a.anonGet(file); code != http.StatusNotFound {
		t.Fatalf("a file sent after sharing: %d", code)
	}
	if panel := alice.get(path + "/panel"); !strings.Contains(panel, "share-behind") {
		t.Error("the panel does not say that the link is behind the chat")
	}

	// Updated, this time with tool results: same address, newer content.
	alice.hxPost(path+"/share", url.Values{"show_tools": {"1"}})
	if again, _ := a.st.ShareOf(tid); again.Token != sh.Token || !again.ShowTools || again.UntilRun != run2 {
		t.Fatalf("after updating: %+v", again)
	}
	_, page, _ = a.anonGet(link)
	if !strings.Contains(page, "LATER and private") || !strings.Contains(page, "TOOLSECRET") || !strings.Contains(page, file) {
		t.Fatal("the updated link does not show the newer messages, the tool result and the picture")
	}
	if code, _, h := a.anonGet(file); code != 200 || h.Get("Content-Type") != "image/png" {
		t.Fatalf("the picture through the link: %d %s", code, h.Get("Content-Type"))
	}
	if code, _, _ := a.anonGet(fmt.Sprintf("/files/%d", files[msgs[0].ID][0].ID)); code == 200 {
		t.Fatal("the owner's file address opens without a session")
	}

	// Read-only links can be turned off for the whole server: none works, none can be made.
	settings, _ := a.st.LoadSettings()
	settings.ShareLinks = false
	a.st.SaveSettings(settings)
	if code, _, _ := a.anonGet(link); code != http.StatusNotFound {
		t.Fatalf("a link while links are turned off: %d", code)
	}
	if code, _, _ := a.anonGet(file); code != http.StatusNotFound {
		t.Fatalf("a file while links are turned off: %d", code)
	}
	if code, _, _ := alice.hxPost(path+"/share", url.Values{}); code != http.StatusForbidden {
		t.Fatalf("making a link while links are turned off: %d", code)
	}
	if panel := alice.get(path + "/panel"); !strings.Contains(panel, "Read-only links are turned off") {
		t.Error("the panel does not say that links are turned off")
	}
	settings.ShareLinks = true
	a.st.SaveSettings(settings)
	if code, _, _ := a.anonGet(link); code != 200 {
		t.Fatalf("the link after links were turned on again: %d", code)
	}

	// Stopped: gone for everyone.
	if code, _, _ := bob.hxPost(path+"/share/stop", url.Values{}); code != http.StatusUnauthorized {
		t.Fatalf("someone else stopping the link: %d", code)
	}
	alice.hxPost(path+"/share/stop", url.Values{})
	if code, _, _ := a.anonGet(link); code != http.StatusNotFound {
		t.Fatalf("a stopped link: %d", code)
	}
	if code, _, _ := a.anonGet(file); code != http.StatusNotFound {
		t.Fatalf("a file of a stopped link: %d", code)
	}
}
