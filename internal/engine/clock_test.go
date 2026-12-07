package engine

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"knitnox/internal/store"
)

func TestTimeStamps(t *testing.T) {
	now := time.Date(2026, 11, 11, 13, 5, 0, 0, time.UTC)
	dhaka, err := time.LoadLocation("Asia/Dhaka")
	if err != nil {
		t.Fatal("time zone data is missing from the binary:", err)
	}
	if got := timeStamp(now, nil); got != "[Wed, 11 Nov 2026, 13:05]" {
		t.Errorf("stamp in UTC = %q", got)
	}
	if got := messageStamp("2026-11-11 20:30:00", dhaka); got != "[Thu, 12 Nov 2026, 02:30]" { // already tomorrow further east
		t.Errorf("stamp in Dhaka = %q", got)
	}
	if got := messageStamp("not a time", dhaka); got != "" {
		t.Errorf("stamp of a broken time = %q", got)
	}
	if got := clockLine(now, dhaka); got != "Wednesday, 11 November 2026, 19:05 (Asia/Dhaka, UTC+06:00)" {
		t.Errorf("clock in Dhaka = %q", got)
	}
	if got := clockGuide(dhaka); !strings.Contains(got, "the user's time zone (Asia/Dhaka)") {
		t.Errorf("guide = %q", got)
	}
	// Without a zone the stamps are in UTC; this used to panic.
	if got := clockGuide(nil); !strings.Contains(got, "it was sent, in UTC.") {
		t.Errorf("guide without a zone = %q", got)
	}
}

var stampRe = regexp.MustCompile(`^\[\w{3}, \d{1,2} \w{3} \d{4}, \d\d:\d\d\]\n`)

// Every user message carries the time it was sent; the system prompt carries
// none, so the start of the prompt is identical from one turn to the next
// (which is what provider-side prompt caching needs).
func TestRunsAreToldTheTimeWithoutBreakingThePromptCache(t *testing.T) {
	type msg struct{ Role, Content string }
	var mu sync.Mutex
	var calls [][]msg
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []msg `json:"messages"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		mu.Lock()
		calls = append(calls, req.Messages)
		mu.Unlock()
		w.Header().Set("Content-Type", "text/event-stream")
		w.Write([]byte("data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\ndata: [DONE]\n\n"))
	}))
	t.Cleanup(srv.Close)
	f := setup(t, srv.URL)
	last := func() []msg {
		mu.Lock()
		defer mu.Unlock()
		return calls[len(calls)-1]
	}

	if err := f.st.SetTimezone(f.owner, "Not/AZone", true); err != store.ErrBadTimezone {
		t.Fatalf("a made-up zone was accepted: %v", err)
	}
	if err := f.st.SetTimezone(f.owner, "Asia/Dhaka", true); err != nil {
		t.Fatal(err)
	}
	tid, _ := f.st.CreateThread(f.owner, f.modelID)
	waitRun(t, f.st, mustSubmit(t, f, tid, f.owner, "first"))
	first := last()
	waitRun(t, f.st, mustSubmit(t, f, tid, f.owner, "what day is tomorrow?"))
	second := last()

	// system, user "first", assistant "ok", user question: no extra messages.
	if len(first) != 2 || len(second) != 4 {
		t.Fatalf("sent %d then %d messages: %+v", len(first), len(second), second)
	}
	sys := second[0].Content
	if !strings.Contains(sys, "the user's time zone (Asia/Dhaka)") {
		t.Errorf("the system prompt does not explain the time stamps: %q", sys)
	}
	if strings.Contains(sys, "Current date") || regexp.MustCompile(`\b20\d\d\b|\d\d:\d\d`).MatchString(sys) {
		t.Errorf("the system prompt contains a date or time, which would change it between turns: %q", sys)
	}
	for _, i := range []int{1, 3} {
		if second[i].Role != "user" || !stampRe.MatchString(second[i].Content) {
			t.Errorf("user message %d has no time stamp: %q", i, second[i].Content)
		}
	}
	if !strings.HasSuffix(second[3].Content, "]\nwhat day is tomorrow?") {
		t.Errorf("newest message = %q", second[3].Content)
	}
	want := timeStamp(time.Now(), f.st.MustLocation(f.owner))
	if got := second[3].Content[:len(want)]; got != want && got != timeStamp(time.Now().Add(-time.Minute), f.st.MustLocation(f.owner)) {
		t.Errorf("newest stamp = %q, want now (%q)", got, want)
	}
	// The cache test: everything the first turn sent is an unchanged prefix of the second.
	for i := range first {
		if first[i] != second[i] {
			t.Errorf("message %d changed between turns:\n was %q\n now %q", i, first[i].Content, second[i].Content)
		}
	}

	// A wake-up by the chat's alarm starts fresh: its prompt states the owner's date and time.
	if err := f.eng.SetAlarm(tid, time.Now().Add(time.Hour), "go", 0, store.ByUser); err != nil {
		t.Fatal(err)
	}
	if err := f.eng.RingNow(tid); err != nil {
		t.Fatal(err)
	}
	waitThreadIdle(t, f, tid)
	woke := last()
	if sys := woke[0].Content; !strings.Contains(sys, "Current date and time for alice: ") || !strings.Contains(sys, "(Asia/Dhaka, UTC+06:00)") {
		t.Errorf("the wake-up's prompt has no local time: %q", sys)
	}
	if stampRe.MatchString(woke[len(woke)-1].Content) {
		t.Errorf("the alarm's prompt is stamped as well: %q", woke[len(woke)-1].Content)
	}
}
