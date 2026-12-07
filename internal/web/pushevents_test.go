package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"knitnox/internal/engine"
	"knitnox/internal/hub"
	"knitnox/internal/store"
)

// Notifications for the Feed and for a chat that worked by its alarm: when the
// owner is told, what the notification opens, and the switches under Settings → Notifications.
func TestPushFeedAndAlarm(t *testing.T) {
	a := newApp(t)
	alice := a.owner()
	a.st.SavePushSubscription(alice.id, "https://push.example/1", "key", "auth") // a device that takes notifications
	var mu sync.Mutex
	var got []string
	a.web.pushSink = func(uid int64, p pushPayload) {
		mu.Lock()
		defer mu.Unlock()
		got = append(got, fmt.Sprintf("%d|%s|%s|%s", uid, p.Title, p.Body, p.URL))
	}
	sent := func() string {
		mu.Lock()
		defer mu.Unlock()
		out := strings.Join(got, "\n")
		got = nil
		return out
	}

	// The AI posts to alice's feed from a chat she has left: she is told, and the notification opens the Feed at the post.
	chat, err := a.st.CreateThread(alice.id, 0)
	if err != nil {
		t.Fatal(err)
	}
	ai := store.FeedActor{Kind: store.FeedByAI, ThreadID: chat}
	id, err := a.st.CreateFeedPost(alice.id, store.FeedPostInput{Body: "Three new invoices came in."}, ai)
	if err != nil {
		t.Fatal(err)
	}
	a.web.onFeedPost(engine.FeedEvent{UserID: alice.id, PostID: id, By: ai})
	if want := fmt.Sprintf("%d|New post in your feed|Three new invoices came in.|/feed#fp-%d", alice.id, id); sent() != want {
		t.Fatalf("the AI's post: want %q", want)
	}
	// Not while her Feed is open, not while she is in the chat that posted, and not for a post she wrote herself.
	stop := a.web.watchThread(hub.FeedUser(alice.id), alice.id)
	a.web.onFeedPost(engine.FeedEvent{UserID: alice.id, PostID: id, By: ai})
	stop()
	stop = a.web.watchThread(chat, alice.id)
	a.web.onFeedPost(engine.FeedEvent{UserID: alice.id, PostID: id, By: ai})
	stop()
	a.web.onFeedPost(engine.FeedEvent{UserID: alice.id, PostID: id, By: store.FeedActor{Kind: store.FeedByUser}})
	if s := sent(); s != "" {
		t.Fatalf("told about a post she can see or wrote: %q", s)
	}

	// The chat's alarm rang and the work is done, or could not be done: the owner is told, and it opens the chat.
	a.st.UpdateThreadSettings(chat, "Inbox watch", 0, "")
	a.web.onRunFinished(engine.RunEvent{ThreadID: chat, RunID: 999, AuthorID: alice.id, Status: store.RunDone, Alarm: true})
	if want := fmt.Sprintf("%d|Inbox watch|The alarm rang and the work is done.|/t/%d", alice.id, chat); sent() != want {
		t.Fatalf("a finished wake-up: want %q", want)
	}
	a.web.onRunFinished(engine.RunEvent{ThreadID: chat, RunID: 999, AuthorID: alice.id, Status: store.RunFailed, Error: "no model", Alarm: true})
	if want := fmt.Sprintf("%d|Inbox watch|The alarm rang, but the work could not be finished: no model|/t/%d", alice.id, chat); sent() != want {
		t.Fatalf("a failed wake-up: want %q", want)
	}
	a.web.onRunFinished(engine.RunEvent{ThreadID: chat, RunID: 999, AuthorID: alice.id, Status: store.RunDone})
	if want := fmt.Sprintf("%d|Inbox watch|Your reply is ready.|/t/%d", alice.id, chat); sent() != want {
		t.Fatalf("a finished answer: want %q", want)
	}
	stop = a.web.watchThread(chat, alice.id)
	a.web.onRunFinished(engine.RunEvent{ThreadID: chat, RunID: 999, AuthorID: alice.id, Status: store.RunDone, Alarm: true})
	stop()
	if s := sent(); s != "" {
		t.Fatalf("told about a wake-up she watched: %q", s)
	}

	// The switches: every kind is on at first; alice switches Feed and Alarms off.
	page := alice.get("/settings")
	for _, k := range pushKinds {
		if !strings.Contains(page, fmt.Sprintf(`name="kind" value="%s" checked`, k.Key)) {
			t.Errorf("the %q switch is not on at first", k.Key)
		}
	}
	if strings.Contains(page, "Plan Book") || strings.Contains(page, "My agents") {
		t.Error("the notification switches still name the Plan Book or agents")
	}
	if code, _, _ := alice.post("/settings/push/kinds", url.Values{"kind": {pushReply, pushApproval}}); code != http.StatusSeeOther {
		t.Fatalf("save the switches: %d", code)
	}
	if a.web.pushWanted(alice.id, pushFeed) || a.web.pushWanted(alice.id, pushAlarm) || !a.web.pushWanted(alice.id, pushReply) || !a.web.pushWanted(alice.id, pushApproval) {
		t.Fatal("the switches were not kept as chosen")
	}
	a.web.onFeedPost(engine.FeedEvent{UserID: alice.id, PostID: id, By: ai})
	a.web.onRunFinished(engine.RunEvent{ThreadID: chat, RunID: 999, AuthorID: alice.id, Status: store.RunDone, Alarm: true})
	if s := sent(); s != "" {
		t.Fatalf("told about kinds that are switched off: %q", s)
	}
	a.web.onRunFinished(engine.RunEvent{ThreadID: chat, RunID: 999, AuthorID: alice.id, Status: store.RunDone})
	if s := sent(); !strings.Contains(s, "Your reply is ready.") {
		t.Fatalf("an answer in a chat is still wanted: %q", s)
	}
	if page := alice.get("/settings"); strings.Contains(page, fmt.Sprintf(`name="kind" value="%s" checked`, pushFeed)) {
		t.Error("the Feed switch still shows as on")
	}
}
