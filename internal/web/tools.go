package web

import (
	"fmt"
	"net/http"
	"strings"

	"knitnox/internal/store"
)

// The Tools menu next to "Attach"
//
// It lists what the AI may use in one chat and lets you switch any of it off
// for that chat: what the chat keeps (its memory, its note and tasks, its
// alarm), a look into the memory of the other chats, the Feed and pictures,
// and each tool server.
//
// It can only narrow: something that was never turned on is shown greyed out
// with a link to where that is done. Switches are rows in thread_tools_off;
// engine.openTools reads them at the start of every run.

// toolRow is one line of the menu.
type toolRow struct {
	Key   string
	Name  string
	Hint  string // one short line under the name
	On    bool   // used in this chat
	Ready bool   // set up, so it can be switched; false = greyed out with Setup
	Setup string // where to turn it on ("" = nowhere)
}

// toolRows builds the menu for a chat. t is nil on the home screen, where the
// chat does not exist yet and everything set up is on.
func (s *Server) toolRows(owner *store.User, t *store.Thread) []toolRow {
	off := map[string]bool{}
	if t != nil {
		off = s.st.ThreadToolsOff(t.ID)
	}
	var rows []toolRow
	own := func(key, name, hint string) { // something every chat has: it can only be switched off
		rows = append(rows, toolRow{Key: key, Name: name, Hint: hint, Ready: true, On: !off[key]})
	}
	account := func(key, name, hint string, enabled bool, setup, how string) { // something that must be set up first
		r := toolRow{Key: key, Name: name, Hint: hint}
		if enabled {
			r.Ready, r.On = true, !off[key]
		} else {
			r.Hint, r.Setup = how, setup
		}
		rows = append(rows, r)
	}
	picture, _ := s.eng.CanMakeInChat(owner.ID)
	own(store.ToolMemory, "Memory", "Save facts in this chat and look them up later")
	own(store.ToolChats, "Memory of your other chats", "Also look into what your other chats remember (read only)")
	own(store.ToolTasks, "Note and tasks", "Keep this chat's note and its to-do list")
	own(store.ToolAlarm, "Alarm", "Let the AI set this chat's alarm, to work again later")
	account(store.ToolFeed, "Feed", "Post to your feed and read your posts", s.st.FeedEnabled(owner.ID), "/feed/settings", "Off for your account. Turn it on under Feed → Settings")
	account(store.ToolPictures, "Pictures", "Make a picture and show it in the chat", picture, "/feed/settings", "No picture model yet. Choose one under Feed → Settings")

	var servers []store.MCPServer
	if t != nil {
		servers, _ = s.st.ThreadMCPServers(t)
	} else if all, err := s.st.ListMCPServers(owner.ID); err == nil {
		for _, srv := range all {
			if srv.Enabled {
				servers = append(servers, srv)
			}
		}
	}
	for _, srv := range servers {
		hint := "Tool server · runs its tools by itself"
		if srv.Asks() {
			hint = "Tool server · asks you before each tool"
		}
		key := store.ToolServerKey(srv.ID)
		rows = append(rows, toolRow{Key: key, Name: srv.Name, Hint: hint, Ready: true, On: !off[key]})
	}
	return rows
}

// toolsData is what the menu template needs.
func (s *Server) toolsData(owner *store.User, t *store.Thread) map[string]any {
	rows := s.toolRows(owner, t)
	offCount, servers := 0, 0
	for _, r := range rows {
		if r.Ready && !r.On {
			offCount++
		}
		if strings.HasPrefix(r.Key, "mcp:") {
			servers++
		}
	}
	data := map[string]any{"Tools": rows, "ToolsOff": offCount, "ToolServers": servers}
	if t != nil {
		data["Thread"] = t
		// Tool descriptions sit at the very start of what the provider reads, so a
		// change makes it read (and bill) the whole conversation again once.
		data["ToolsMidChat"] = s.st.LastRunID(t.ID) > 0
	}
	return data
}

// threadToolSet switches one row of the Tools menu for a chat and answers
// with the menu drawn again.
func (s *Server) threadToolSet(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadThread(w, r)
	if !ok {
		return
	}
	owner := currentUser(r)
	key, on := r.FormValue("key"), r.FormValue("on") == "1"
	found := false
	for _, row := range s.toolRows(owner, t) {
		if row.Key == key && row.Ready {
			found = true
		}
	}
	if !found {
		s.errorPage(w, r, http.StatusBadRequest, "That tool is not set up for this chat.")
		return
	}
	if err := s.st.SetThreadTool(t.ID, key, on); err != nil {
		s.serverError(w, r, err)
		return
	}
	if !isHX(r) {
		back(w, r, fmt.Sprintf("/t/%d", t.ID))
		return
	}
	data := s.toolsData(owner, t)
	data["Changed"] = true
	s.renderPartial(w, r, "chat", "tools-body", data)
}

// newThreadTools stores the Tools menu of the home screen for a chat that was
// just created: every row that was set up but left unticked is switched off.
func (s *Server) newThreadTools(r *http.Request, threadID int64) {
	if r.FormValue("tools_menu") != "1" { // a form without the menu: leave everything on
		return
	}
	ticked := map[string]bool{}
	for _, k := range r.Form["tool_on"] {
		ticked[k] = true
	}
	for _, row := range s.toolRows(currentUser(r), nil) {
		if row.Ready && !ticked[row.Key] {
			if err := s.st.SetThreadTool(threadID, row.Key, false); err != nil {
				s.log.Warn("could not switch a tool off for the new chat", "thread", threadID, "tool", row.Key, "err", err)
			}
		}
	}
}
