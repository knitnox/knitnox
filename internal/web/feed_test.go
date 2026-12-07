package web

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"knitnox/internal/store"
)

// hxGet asks for a fragment the way htmx does.
func (c *client) hxGet(path string) (int, string) {
	req, _ := http.NewRequest(http.MethodGet, c.a.srv.URL+path, nil)
	req.Header.Set("HX-Request", "true")
	r, err := c.http.Do(req)
	if err != nil {
		c.a.t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b)
}

// The Feed page: write, change, delete and restore posts. Posts are the
// owner's alone: there is no sharing, and nothing is reachable without a session.
func TestFeedPage(t *testing.T) {
	a := newApp(t)
	alice := a.owner()
	visitor := a.visitor()
	visitor.csrf = alice.csrf

	page := alice.get("/feed")
	for _, want := range []string{`href="/feed" class="sb-link is-active" aria-current="page"`, "Let the AI post", `data-toggle="#add"`,
		"Your feed is empty", `href="/feed/settings"`, `id="feed-list"`, `name="body"`, "Only you will see this post", `href="/feed"`} {
		if !strings.Contains(page, want) {
			t.Errorf("empty Feed page is missing %q", want)
		}
	}

	code, card := alice.hx("/feed", url.Values{"body": {"  The van is booked for Friday.  "}, "report": {"## Details\nFriday at nine."}})
	if code != http.StatusOK || !strings.Contains(card, `id="fp-1"`) || !strings.Contains(card, "The van is booked for Friday.") ||
		!strings.Contains(card, "Read the full report") || strings.Contains(card, "Seen by") || strings.Contains(card, "Shared") {
		t.Fatalf("create: %d %s", code, card)
	}
	if code, _ := alice.hx("/feed", url.Values{"body": {"  "}}); code != http.StatusBadRequest {
		t.Errorf("an empty post was accepted: %d", code)
	}
	alice.hx("/feed", url.Values{"body": {"Hello everyone, the printer works again."}, "visibility": {"public"}})
	alice.hx("/feed", url.Values{"body": {strings.Repeat("x", store.FeedBodyMax+50)}})
	if p, _ := a.st.FeedPostByID(alice.id, 3); len([]rune(p.Body)) != store.FeedBodyMax {
		t.Errorf("a long post was not cut to %d characters: %d", store.FeedBodyMax, len([]rune(p.Body)))
	}
	// Text is shown as text, never as markup.
	alice.hx("/feed", url.Values{"body": {`<script>alert(1)</script>`}, "report": {`<img src=x onerror=alert(1)>`}})
	if p := alice.get("/feed"); strings.Contains(p, "<script>alert(1)") || strings.Contains(p, "<img src=x") {
		t.Fatal("post text reached the page as markup")
	}

	// Asking for a shared post makes a private one: there is nobody to share with.
	if p, _ := a.st.FeedPostByID(alice.id, 2); p.Public {
		t.Fatal("a post was shared")
	}
	if p := alice.get("/feed"); strings.Contains(p, `value="public"`) || strings.Contains(p, ">Shared<") || strings.Contains(p, "/share") || strings.Contains(p, "view=public") {
		t.Fatal("the Feed still offers sharing")
	}
	for _, path := range []string{"/feed/p/1/share", "/feed/p/1/unshare"} {
		if code, _, _ := alice.post(path, url.Values{"public": {"1"}}); code != http.StatusNotFound && code != http.StatusMethodNotAllowed {
			t.Errorf("POST %s = %d, want it gone", path, code)
		}
	}
	if p, _ := a.st.FeedPostByID(alice.id, 1); p.Public {
		t.Fatal("a post was shared through the old address")
	}

	// Without a session nothing is read or changed.
	for _, path := range []string{"/feed", "/feed/p/1", "/feed/p/1/edit", "/feed/p/1/picture.svg", "/feed/settings"} {
		if code := visitor.getStatus(path); code == http.StatusOK {
			t.Errorf("visitor GET %s = %d", path, code)
		}
	}
	for _, path := range []string{"/feed", "/feed/p/2", "/feed/p/2/delete", "/feed/p/2/restore", "/feed/p/2/purge"} {
		if code, _, _ := visitor.post(path, url.Values{"body": {"hacked"}}); code != http.StatusUnauthorized {
			t.Errorf("visitor POST %s = %d, want 401", path, code)
		}
	}
	if p, _ := a.st.FeedPostByID(alice.id, 2); p.Body != "Hello everyone, the printer works again." || p.InBin() {
		t.Fatalf("the post changed: %+v", p)
	}

	// Change in place.
	if form := alice.get("/feed/p/1/edit"); !strings.Contains(form, `hx-post="/feed/p/1"`) || !strings.Contains(form, "The van is booked for Friday.") || !strings.Contains(form, "Friday at nine.") {
		t.Errorf("edit form: %s", form)
	}
	code, card = alice.hx("/feed/p/1", url.Values{"body": {"The bakery order moved to Monday."}, "report": {""}})
	if code != http.StatusOK || !strings.Contains(card, "moved to Monday") || strings.Contains(card, "Read the full report") || !strings.Contains(card, "changed") {
		t.Fatalf("update: %d %s", code, card)
	}

	// Delete leaves a line with Undo; the bin keeps the post; purge is final.
	if _, gone := alice.hx("/feed/p/1/delete", nil); !strings.Contains(gone, "in the bin") || !strings.Contains(gone, `hx-post="/feed/p/1/restore"`) || !strings.Contains(gone, `id="fp-1"`) {
		t.Fatalf("delete: %s", gone)
	}
	if strings.Contains(alice.get("/feed"), "moved to Monday") || !strings.Contains(alice.get("/feed?view=bin"), "moved to Monday") {
		t.Fatal("a deleted post is not in the bin")
	}
	if code := alice.getStatus("/feed/p/1/edit"); code != http.StatusBadRequest {
		t.Errorf("a binned post can be edited: %d", code)
	}
	if _, card = alice.hx("/feed/p/1/restore", nil); !strings.Contains(card, "moved to Monday") || !strings.Contains(card, `class="feed-post"`) {
		t.Fatalf("undo: %s", card)
	}
	if code, _ := alice.hx("/feed/p/1/purge", nil); code != http.StatusNotFound {
		t.Errorf("a post outside the bin was purged: %d", code)
	}
	alice.hx("/feed/p/1/delete", nil)
	if code, body := alice.hx("/feed/p/1/purge", nil); code != http.StatusOK || strings.TrimSpace(body) != "" {
		t.Fatalf("purge: %d %q", code, body)
	}
	if _, err := a.st.FeedPostByID(alice.id, 1); err == nil {
		t.Fatal("a purged post still exists")
	}
}

// The first page holds 20 posts, each next step 10 more; new posts are counted
// and fetched apart, so the page can announce them instead of moving.
func TestFeedPagingAndNewPosts(t *testing.T) {
	a := newApp(t)
	alice := a.owner()
	for i := 1; i <= 35; i++ {
		if _, err := a.st.CreateFeedPost(alice.id, store.FeedPostInput{Body: fmt.Sprintf("Post number %d.", i)}, store.FeedActor{Kind: store.FeedByAI}); err != nil {
			t.Fatal(err)
		}
	}
	cards := func(s string) int { return strings.Count(s, `class="feed-post`) }

	if n := a.st.FeedUnread(alice.id, true); n != 35 {
		t.Fatalf("unread = %d, want 35", n)
	}
	if home := alice.get("/"); !strings.Contains(home, `title="35 new posts"`) {
		t.Error("the sidebar does not count the new posts")
	}
	page := alice.get("/feed")
	if cards(page) != 20 || !strings.Contains(page, "Post number 35.") || strings.Contains(page, "Post number 15.") ||
		!strings.Contains(page, `hx-get="/feed/more?before=16&view=mine"`) || !strings.Contains(page, ">New<") {
		t.Fatalf("first page: %d cards", cards(page))
	}
	// Looking at the feed clears the count; the posts are not “new” the second time.
	if n := a.st.FeedUnread(alice.id, true); n != 0 {
		t.Errorf("unread after looking = %d", n)
	}
	if strings.Contains(alice.get("/feed"), ">New<") {
		t.Error("posts are still marked new on the second look")
	}

	code, more := alice.hxGet("/feed/more?before=16&view=mine")
	if code != http.StatusOK || cards(more) != 10 || !strings.Contains(more, "Post number 15.") || !strings.Contains(more, "/feed/more?before=6&view=mine") {
		t.Fatalf("second step: %d, %d cards", code, cards(more))
	}
	if _, last := alice.hxGet("/feed/more?before=6&view=mine"); cards(last) != 5 || strings.Contains(last, "feed-more") {
		t.Fatalf("last step: %d cards", cards(last))
	}
	if code, _ := alice.hxGet("/feed/more?view=mine"); code != http.StatusBadRequest {
		t.Errorf("more without a position: %d", code)
	}

	// Two posts arrive. The count says so; fetching them brings exactly those two.
	a.st.CreateFeedPost(alice.id, store.FeedPostInput{Body: "Fresh one."}, store.FeedActor{Kind: store.FeedByAI})
	a.st.CreateFeedPost(alice.id, store.FeedPostInput{Body: "Fresh two."}, store.FeedActor{Kind: store.FeedByAI})
	var count struct{ N int }
	json.Unmarshal([]byte(alice.get("/feed/count?after=35&view=mine")), &count)
	if count.N != 2 {
		t.Fatalf("count = %d, want 2", count.N)
	}
	json.Unmarshal([]byte(alice.get("/feed/count?after=35&view=mine&from=user")), &count)
	if count.N != 0 {
		t.Errorf("count for people only = %d, want 0", count.N)
	}
	_, fresh := alice.hxGet("/feed/new?after=35&view=mine")
	if cards(fresh) != 2 || !strings.Contains(fresh, "Fresh one.") || !strings.Contains(fresh, "Fresh two.") || strings.Contains(fresh, "feed-more") || !strings.Contains(fresh, ">New<") {
		t.Fatalf("new posts: %s", fresh)
	}

	// Filters: by kind of author, by word.
	if p := alice.get("/feed?from=ai"); cards(p) != 20 || !strings.Contains(p, "Fresh two.") || !strings.Contains(p, "from=ai") {
		t.Error("the “AI in chats” filter is wrong")
	}
	if p := alice.get("/feed?agent=Scout"); cards(p) != 20 || strings.Contains(p, "agent=") || strings.Contains(p, "All agents") {
		t.Error("the Feed still knows agents")
	}
	if p := alice.get("/feed?q=number+7."); cards(p) != 1 || !strings.Contains(p, "Post number 7.") {
		t.Error("finding a post by word is wrong")
	}
	if p := alice.get("/feed?from=user"); cards(p) != 0 || !strings.Contains(p, "Nothing here") {
		t.Error("an empty filter does not say so")
	}
}

// A chart is drawn by the server from numbers; a picture drawn by the AI is
// only handed out as an image that can do nothing.
func TestFeedChartAndPicture(t *testing.T) {
	a := newApp(t)
	alice := a.owner()
	chart := &store.FeedChart{Type: "bar", Title: `Visits <b>`, Unit: "%", Labels: []string{`Mon"><script>`, "Tue"}, Values: []float64{12.5, -3}}
	evil := `<svg viewBox="0 0 10 10"><script>alert(document.cookie)</script><circle r="4"/></svg>`
	id, err := a.st.CreateFeedPost(alice.id, store.FeedPostInput{Body: "Numbers.", Chart: chart, SVG: evil}, store.FeedActor{Kind: store.FeedByAI})
	if err != nil {
		t.Fatal(err)
	}
	page := alice.get("/feed")
	for _, want := range []string{`class="feed-chart-svg"`, `class="fc-bar"`, "12.5%", "-3%", "Visits &lt;b&gt;", fmt.Sprintf(`<img src="/feed/p/%d/picture.svg"`, id)} {
		if !strings.Contains(page, want) {
			t.Errorf("the post is missing %q", want)
		}
	}
	if strings.Contains(page, "<script>alert") || strings.Contains(page, `Mon"><script>`) {
		t.Fatal("chart or picture text reached the page as markup")
	}

	req, _ := http.NewRequest(http.MethodGet, a.srv.URL+fmt.Sprintf("/feed/p/%d/picture.svg", id), nil)
	r, err := alice.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if ct, csp := r.Header.Get("Content-Type"), r.Header.Get("Content-Security-Policy"); !strings.HasPrefix(ct, "image/svg+xml") ||
		!strings.Contains(csp, "default-src 'none'") || !strings.Contains(csp, "sandbox") || strings.Contains(csp, "script-src") {
		t.Fatalf("picture headers: %q, %q", ct, csp)
	}
	if code := a.visitor().getStatus(fmt.Sprintf("/feed/p/%d/picture.svg", id)); code == http.StatusOK {
		t.Errorf("a visitor can load the picture of a post: %d", code)
	}

	line := drawFeedChart(store.FeedChart{Type: "line", Labels: []string{"a", "b", "c"}, Values: []float64{1, 5, 3}})
	if !strings.Contains(string(line), `class="fc-line"`) || strings.Count(string(line), `class="fc-dot"`) != 3 {
		t.Errorf("line chart: %s", line)
	}
}

// Who may post: the owner's switch for the AI in the chats.
func TestFeedSwitches(t *testing.T) {
	a := newApp(t)
	alice := a.owner()
	if a.st.FeedEnabled(alice.id) {
		t.Fatal("the AI may post before the owner said so")
	}

	if code, _, h := alice.post("/feed/settings", url.Values{"enabled": {"1"}}); code != http.StatusSeeOther || h.Get("Location") != "/feed/settings?done=on" {
		t.Fatalf("turn on: %d %s", code, h.Get("Location"))
	}
	if !a.st.FeedEnabled(alice.id) {
		t.Fatal("the switch did not change the setting")
	}
	if p := alice.get("/feed/settings?done=on"); !strings.Contains(p, "The AI can now post to your feed") || !strings.Contains(p, "Turn off") {
		t.Error("the page does not show that the AI may post now")
	}
}
