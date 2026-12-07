package web

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"knitnox/internal/engine"
	"knitnox/internal/store"
)

// What a person can be notified about. Each kind has a switch under
// Settings → Notifications; all are on until switched off. Every notification
// opens the exact place it is about: the chat, at the answer or the approval.
const (
	pushReply    = "reply"    // an answer in one of your chats is ready, or failed
	pushApproval = "approval" // a tool waits for your yes or no
	pushAlarm    = "agent"    // a chat woke up by its alarm and finished, or could not (the key is from when agents did this, so an earlier choice still counts)
)

type pushKindView struct {
	Key, Label, Hint string
	On               bool
}

var pushKinds = []pushKindView{
	{Key: pushReply, Label: "Answers in my chats", Hint: "An answer is ready, or it failed, after you left the chat."},
	{Key: pushApproval, Label: "Tool approvals", Hint: "The AI wants to run a tool and waits for your yes or no."},
	{Key: pushAlarm, Label: "Alarms", Hint: "A chat woke up by its alarm and finished its work, or could not finish it."},
}

// The kinds that are switched off are kept as one line of text, "reply,agent".
func pushOffKey(userID int64) string { return "push_off:" + strconv.FormatInt(userID, 10) }

func (s *Server) pushWanted(userID int64, kind string) bool {
	for _, off := range strings.Split(s.st.GetValue(pushOffKey(userID)), ",") {
		if off == kind {
			return false
		}
	}
	return true
}

func (s *Server) pushKindViews(userID int64) []pushKindView {
	out := make([]pushKindView, len(pushKinds))
	for i, k := range pushKinds {
		k.On = s.pushWanted(userID, k.Key)
		out[i] = k
	}
	return out
}

// pushKindsSave keeps which kinds of notification the person wants.
func (s *Server) pushKindsSave(w http.ResponseWriter, r *http.Request) {
	r.ParseForm()
	on := map[string]bool{}
	for _, k := range r.Form["kind"] {
		on[k] = true
	}
	var off []string
	for _, k := range pushKinds {
		if !on[k.Key] {
			off = append(off, k.Key)
		}
	}
	if err := s.st.SetValue(pushOffKey(currentUser(r).ID), strings.Join(off, ",")); err != nil {
		s.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/settings#notifications", http.StatusSeeOther)
}

// pushKind sends a notification of one kind, unless the person switched that kind off.
func (s *Server) pushKind(userID int64, kind string, p pushPayload) {
	if s.pushWanted(userID, kind) {
		s.sendPush(userID, p)
	}
}

// onRunFinished notifies the author when a reply finishes while they are away.
// It opens the chat at the answer.
func (s *Server) onRunFinished(ev engine.RunEvent) {
	if ev.AuthorID == 0 || s.isWatching(ev.ThreadID, ev.AuthorID) {
		return
	}
	t, err := s.st.ThreadByID(ev.ThreadID)
	if err != nil {
		return
	}
	kind := pushReply
	if ev.Alarm {
		kind = pushAlarm
	}
	p := pushPayload{Title: t.Title, URL: fmt.Sprintf("/t/%d", ev.ThreadID), Tag: fmt.Sprintf("run-%d", ev.ThreadID)}
	switch ev.Status {
	case store.RunDone:
		p.Body = "Your reply is ready."
		if ev.Alarm {
			p.Body = "The alarm rang and the work is done."
		}
		if msgs, err := s.st.RunMessages(ev.RunID); err == nil {
			for i := len(msgs) - 1; i >= 0; i-- {
				if msgs[i].Role == "assistant" && msgs[i].Content != "" {
					p.Body = preview(msgs[i].Content, 120)
					p.URL += fmt.Sprintf("#m%d", msgs[i].ID)
					break
				}
			}
		}
	case store.RunFailed:
		p.Body = "The reply failed: " + preview(ev.Error, 100)
		if ev.Alarm {
			p.Body = "The alarm rang, but the work could not be finished: " + preview(ev.Error, 100)
		}
	default:
		return
	}
	s.pushKind(ev.AuthorID, kind, p)
}

// onApproval asks you to approve a tool call, if you are away. It opens the
// chat at the question.
func (s *Server) onApproval(ev engine.ApprovalEvent) {
	t, err := s.st.ThreadByID(ev.ThreadID)
	if err != nil {
		return
	}
	if s.isWatching(ev.ThreadID, ev.UserID) {
		return
	}
	s.pushKind(ev.UserID, pushApproval, pushPayload{
		Title: "Tool approval needed · " + t.Title,
		Body:  fmt.Sprintf("Knitnox wants to run %s on %s. Open the chat to allow or deny it.", ev.ToolName, ev.ServerName),
		URL:   fmt.Sprintf("/t/%d#approval-%d", ev.ThreadID, ev.ApprovalID), Tag: fmt.Sprintf("approval-%d", ev.ApprovalID),
	})
}
