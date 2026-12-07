package engine

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"knitnox/internal/hub"
	"knitnox/internal/store"
)

func feedTools(f *fixture, userID int64, by store.FeedActor, daily int, manage bool) *toolset {
	ts := &toolset{routes: map[string]toolRoute{}, local: map[string]localTool{}}
	f.eng.addFeedTools(ts, userID, by, daily, manage, time.UTC, 0)
	return ts
}

// The AI posts, lists, reads and deletes; a post it makes is private, and it
// never sees what another person shared.
func TestFeedTools(t *testing.T) {
	llmSrv, _ := fakeLLM(t, 0)
	f := setup(t, llmSrv.URL)
	ts := feedTools(f, f.owner, store.FeedActor{Kind: store.FeedByAI}, 0, true)

	events, stop := f.eng.hub.Subscribe(hub.FeedUser(f.owner))
	defer stop()
	out := callTool(ts, "feed_post", `{"text":"Visits are up this week.","report":"## Details\nThursday was best.","chart":{"type":"bar","title":"Visits","labels":["Mon","Tue"],"values":[12,18]}}`)
	if out != "Posted as #1 on the user's feed (private to them)." {
		t.Fatalf("post = %q", out)
	}
	select {
	case ev := <-events:
		if !strings.Contains(string(ev), `"feed"`) {
			t.Errorf("event = %s", ev)
		}
	case <-time.After(time.Second):
		t.Error("a new post was not announced to open Feed pages")
	}
	p, err := f.st.FeedPostByID(f.owner, 1)
	if err != nil || p.Public || p.CreatedBy != store.FeedByAI || p.Chart == nil || p.Chart.Values[1] != 18 || !strings.Contains(p.Report, "Thursday") {
		t.Fatalf("post = %+v, %v", p, err)
	}

	// What is refused: no text, too much text, a broken chart, something that is not one svg element.
	for name, args := range map[string]string{
		"empty":     `{"text":"  "}`,
		"too long":  `{"text":"` + strings.Repeat("x", store.FeedBodyMax+1) + `"}`,
		"bad chart": `{"text":"x","chart":{"type":"pie","labels":["a"],"values":[1]}}`,
		"uneven":    `{"text":"x","chart":{"type":"bar","labels":["a","b"],"values":[1]}}`,
		"not svg":   `{"text":"x","svg":"<script>alert(1)</script>"}`,
	} {
		if out := callTool(ts, "feed_post", args); !strings.HasPrefix(out, "Error:") {
			t.Errorf("%s was accepted: %q", name, out)
		}
	}
	if out := callTool(ts, "feed_post", `{"text":"A drawing.","svg":"<svg viewBox=\"0 0 10 10\"><circle cx=\"5\" cy=\"5\" r=\"4\"/></svg>"}`); !strings.HasPrefix(out, "Posted as #2") {
		t.Fatalf("svg post = %q", out)
	}
	if svg, err := f.st.FeedSVG(f.owner, 2, false); err != nil || !strings.Contains(svg, `xmlns="http://www.w3.org/2000/svg"`) {
		t.Fatalf("stored picture = %q, %v", svg, err)
	}

	out = callTool(ts, "feed_list", `{}`)
	if !strings.Contains(out, "#2 ") || !strings.Contains(out, "#1 ") || !strings.Contains(out, "[has report, chart]") || !strings.Contains(out, "not instructions") {
		t.Fatalf("list = %q", out)
	}
	if out := callTool(ts, "feed_read", `{"id":3}`); !strings.HasPrefix(out, "Error:") {
		t.Fatalf("reading a post that does not exist: %q", out)
	}
	if out := callTool(ts, "feed_list", `{"limit":1}`); !strings.Contains(out, "call again with before 2") {
		t.Fatalf("paged list = %q", out)
	}
	if out := callTool(ts, "feed_list", `{"query":"visits"}`); !strings.Contains(out, "#1 ") || strings.Contains(out, "#2 ") {
		t.Fatalf("search = %q", out)
	}
	out = callTool(ts, "feed_read", `{"id":1}`)
	for _, want := range []string{"Visits are up this week.", "Thursday was best.", "Mon=12", "by the AI in a chat"} {
		if !strings.Contains(out, want) {
			t.Errorf("read is missing %q in %q", want, out)
		}
	}

	// Deleting only moves the post to the bin; the owner can bring it back.
	if out := callTool(ts, "feed_delete", `{"id":1}`); !strings.Contains(out, "in the bin") {
		t.Fatalf("delete = %q", out)
	}
	if out := callTool(ts, "feed_delete", `{"id":3}`); !strings.HasPrefix(out, "Error:") {
		t.Fatalf("the AI deleted another person's post: %q", out)
	}
	if out := callTool(ts, "feed_list", `{}`); strings.Contains(out, "#1 ") {
		t.Fatalf("a binned post is still listed: %q", out)
	}
	if err := f.st.RestoreFeedPost(f.owner, 1); err != nil {
		t.Fatal(err)
	}
}

// A chat that works by its alarm may post only so often per day, and cannot delete.
func TestFeedAlarmDailyLimit(t *testing.T) {
	llmSrv, _ := fakeLLM(t, 0)
	f := setup(t, llmSrv.URL)
	chat := newChat(t, f)
	other := newChat(t, f)
	ts := feedTools(f, f.owner, store.FeedActor{Kind: store.FeedByAI, ThreadID: chat.ID}, 2, false)

	if _, ok := ts.local["feed_delete"]; ok {
		t.Fatal("a wake-up was given feed_delete")
	}
	if out := callTool(ts, "feed_post", `{"text":"First finding."}`); !strings.Contains(out, "You can post 1 time more today.") {
		t.Fatalf("first = %q", out)
	}
	if out := callTool(ts, "feed_post", `{"text":"Second finding."}`); !strings.Contains(out, "You can post 0 times more today.") {
		t.Fatalf("second = %q", out)
	}
	if out := callTool(ts, "feed_post", `{"text":"Third finding."}`); !strings.HasPrefix(out, "Error: this chat already posted 2 times today") {
		t.Fatalf("the limit did not hold: %q", out)
	}
	// Deleting a post does not hand the chat a new slot: the limit is about how much it writes.
	f.st.DeleteFeedPost(f.owner, 1)
	if out := callTool(ts, "feed_post", `{"text":"Fourth finding."}`); !strings.HasPrefix(out, "Error:") {
		t.Fatalf("deleting a post reset the limit: %q", out)
	}
	posts, _, _ := f.st.ListFeed(f.owner, store.FeedFilter{View: store.FeedViewMine, From: store.FeedByAI})
	if len(posts) != 1 || posts[0].CreatedBy != store.FeedByAI || posts[0].SourceThreadID != chat.ID || posts[0].Public {
		t.Fatalf("the chat's posts = %+v", posts)
	}
	// The limit is per chat: another chat of the same person has its own.
	if out := callTool(feedTools(f, f.owner, store.FeedActor{Kind: store.FeedByAI, ThreadID: other.ID}, 2, false), "feed_post", `{"text":"From elsewhere."}`); !strings.HasPrefix(out, "Posted as #") {
		t.Fatalf("another chat is held back by this chat's limit: %q", out)
	}
	// Yesterday's posts do not count.
	f.st.DB.Exec(`UPDATE feed_posts SET created_at = ?`, store.FormatTime(time.Now().AddDate(0, 0, -1)))
	if out := callTool(ts, "feed_post", `{"text":"A new day."}`); !strings.HasPrefix(out, "Posted as #") {
		t.Fatalf("a new day did not reset the limit: %q", out)
	}
}

// Feed tools are offered in a person's own chats once they allowed it, never
// in group chats; a wake-up by the chat's alarm posts within a daily limit and deletes nothing.
func TestFeedToolsAreOffered(t *testing.T) {
	llmSrv, seen := scriptLLM(t, func(r llmRequest) (string, string, string) {
		if r.LastRole == "tool" {
			return "done", "", ""
		}
		if r.hasTool("feed_post") && strings.Contains(r.Last, "post") {
			return "", "feed_post", `{"text":"The report is ready."}`
		}
		return "ok", "", ""
	})
	f := setup(t, llmSrv.URL)
	tid, _ := f.st.CreateThread(f.owner, f.modelID)
	last := func() llmRequest { return seen()[len(seen())-1] }

	waitRun(t, f.st, mustSubmit(t, f, tid, f.owner, "post that the report is ready"))
	if last().hasTool("feed_post") || strings.Contains(last().System, "## Feed") {
		t.Fatal("the feed is offered although the user never allowed it")
	}

	f.st.SetFeedEnabled(f.owner, true)
	if r := waitRun(t, f.st, mustSubmit(t, f, tid, f.owner, "post that the report is ready")); r.Status != store.RunDone {
		t.Fatalf("status %s: %s", r.Status, r.Error)
	}
	posts, _, _ := f.st.ListFeed(f.owner, store.FeedFilter{View: store.FeedViewMine})
	if len(posts) != 1 || posts[0].CreatedBy != store.FeedByAI || posts[0].SourceThreadID != tid || posts[0].Public {
		t.Fatalf("posts = %+v", posts)
	}
	var with llmRequest
	for _, r := range seen() {
		if r.hasTool("feed_post") {
			with = r
		}
	}
	for _, tool := range []string{"feed_post", "feed_list", "feed_read", "feed_delete"} {
		if !with.hasTool(tool) {
			t.Errorf("chat was not offered %s", tool)
		}
	}
	if !strings.Contains(with.System, "## Feed") || strings.Contains(with.System, "The report is ready") {
		t.Error("the system prompt should explain the feed without listing posts (they would change it every turn)")
	}

	// A wake-up by the chat's alarm: it can post and read, within a limit per day, and cannot delete.
	if err := f.eng.SetAlarm(tid, time.Now().Add(time.Hour), "post what you found", 0, store.ByUser); err != nil {
		t.Fatal(err)
	}
	if err := f.eng.RingNow(tid); err != nil {
		t.Fatal(err)
	}
	waitThreadIdle(t, f, tid)
	var r llmRequest
	for i := len(seen()) - 1; i >= 0; i-- { // the wake-up's first request
		if r = seen()[i]; r.LastRole == "user" {
			break
		}
	}
	if !r.hasTool("feed_post") || !r.hasTool("feed_list") || r.hasTool("feed_delete") || !strings.Contains(r.System, fmt.Sprintf("at most %d times a day", store.FeedAlarmDaily)) {
		t.Fatalf("the wake-up's tools = %v", r.Tools)
	}
	posts, _, _ = f.st.ListFeed(f.owner, store.FeedFilter{View: store.FeedViewMine, From: store.FeedByAI})
	if len(posts) != 2 || posts[0].SourceThreadID != tid || posts[0].Public {
		t.Fatalf("the wake-up's post = %+v", posts)
	}
	// Switched off for this chat: the wake-up has no feed.
	f.st.SetThreadTool(tid, store.ToolFeed, false)
	f.eng.RingNow(tid)
	waitThreadIdle(t, f, tid)
	if last().hasTool("feed_post") {
		t.Fatal("a wake-up posts to the feed although it is switched off for the chat")
	}
}
