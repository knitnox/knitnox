package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"knitnox/internal/store"
)

func TestHelpGuides(t *testing.T) {
	a := newApp(t)
	alice := a.owner()

	if got := alice.getStatus("/help"); got != http.StatusSeeOther {
		t.Fatalf("/help = %d, want a redirect to the user guide", got)
	}
	for path, want := range map[string]string{
		"/help/guide":      "Start in three steps",
		"/help/features":   "Known limits",
		"/help/install":    "Why your computer shows a warning",
		"/help/developers": "Run it in two minutes",
		"/help/build":      "Cross-compilation: build for another system",
	} {
		page := alice.get(path)
		if !strings.Contains(page, want) {
			t.Errorf("%s is missing %q", path, want)
		}
		if strings.Contains(page, "<h1># ") || !strings.Contains(page, `id="help-body"`) {
			t.Errorf("%s did not render as a guide", path)
		}
	}
	if got := alice.getStatus("/help/nope"); got != http.StatusNotFound {
		t.Fatalf("unknown guide = %d", got)
	}
	if !strings.Contains(alice.get("/"), `href="/help"`) {
		t.Fatal("sidebar has no Help link")
	}
}

// The Issues page is the owner's own list of things to fix or try.
func TestIssues(t *testing.T) {
	a := newApp(t)
	alice := a.owner()
	visitor := a.visitor()
	visitor.csrf = alice.csrf

	code, body, _ := alice.post("/issues", url.Values{"kind": {"idea"}, "title": {"Dark  mode   toggle"}, "body": {"A switch in <b>Settings</b>."}})
	if code != http.StatusSeeOther {
		t.Fatalf("create issue = %d %s", code, body)
	}
	if code, _, _ := alice.post("/issues", url.Values{"title": {"   "}}); code != http.StatusBadRequest {
		t.Fatalf("empty title = %d", code)
	}
	list, _ := a.st.ListIssues(store.IssueOpen, 0)
	if len(list) != 1 || list[0].Title != "Dark mode toggle" || list[0].Kind != "idea" {
		t.Fatalf("issues = %+v", list)
	}
	path := fmt.Sprintf("/issues/%d", list[0].ID)

	// It is listed with its actions; the text is escaped.
	page := alice.get("/issues")
	if !strings.Contains(page, "Dark mode toggle") || strings.Contains(page, "A switch in <b>Settings</b>") ||
		!strings.Contains(page, "A switch in &lt;b&gt;Settings&lt;/b&gt;") {
		t.Fatal("the issue is not listed safely")
	}
	if !strings.Contains(page, `action="`+path+`"`) || !strings.Contains(page, "Mark as done") {
		t.Fatal("the issue has no actions")
	}

	// Nobody without a session reads or changes the list.
	if s := visitor.getStatus("/issues"); s == 200 {
		t.Fatal("a visitor can read the issues")
	}
	for _, action := range []string{"done", "delete", "reply"} {
		if code, _, _ := visitor.post(path, url.Values{"action": {action}, "reply": {"x"}}); code != http.StatusUnauthorized {
			t.Fatalf("visitor %s = %d", action, code)
		}
	}
	if code, _, _ := alice.post(path, url.Values{"action": {"fly"}}); code != http.StatusBadRequest {
		t.Fatalf("an unknown action = %d", code)
	}

	// A note, saved together with "done".
	if code, _, _ := alice.post(path, url.Values{"action": {"reply"}, "reply": {"Added in the next build."}, "close": {"1"}}); code != http.StatusSeeOther {
		t.Fatalf("note = %d", code)
	}
	got, _ := a.st.IssueByID(list[0].ID)
	if got.Status != store.IssueDone || got.Reply != "Added in the next build." {
		t.Fatalf("after the note = %+v", got)
	}
	if page := alice.get("/issues?show=done"); !strings.Contains(page, "Added in the next build.") || !strings.Contains(page, "Reopen") {
		t.Fatal("the note is not shown with the finished issue")
	}
	if strings.Contains(alice.get("/issues"), "Dark mode toggle") {
		t.Fatal("a done issue is still listed as open")
	}

	// Reopen, then delete.
	alice.post(path, url.Values{"action": {"reopen"}})
	if got, _ := a.st.IssueByID(list[0].ID); got.Status != store.IssueOpen {
		t.Fatal("reopen did not work")
	}
	if code, _, _ := alice.post(path, url.Values{"action": {"delete"}}); code != http.StatusSeeOther {
		t.Fatalf("delete = %d", code)
	}
	if _, err := a.st.IssueByID(list[0].ID); err == nil {
		t.Fatal("issue was not deleted")
	}
	if code, _, _ := alice.post(path, url.Values{"action": {"done"}}); code != http.StatusNotFound {
		t.Fatalf("an issue that is gone = %d", code)
	}

	// The open list has a limit.
	for i := 0; i < store.MaxOpenIssuesPerUser; i++ {
		if _, err := a.st.CreateIssue(alice.id, "alice", "bug", fmt.Sprintf("issue %d", i), ""); err != nil {
			t.Fatal(err)
		}
	}
	if code, _, _ := alice.post("/issues", url.Values{"title": {"one too many"}}); code != http.StatusTooManyRequests {
		t.Fatalf("over the limit = %d", code)
	}
}
