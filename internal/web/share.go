package web

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"knitnox/internal/store"
)

// A chat's own tool servers and its read-only link
//
//	/t/{id}/mcp          a chat's own tool servers
//	/t/{id}/share        the read-only link of a chat
//	/s/{token}           what that link shows; the only chat page that needs no account

const sharedMaxLoad = 2000 // messages a read-only link shows at most

// serverEmbedModel is the embedding model set under Server → Settings ("" = none).
func (s *Server) serverEmbedModel() string {
	st, err := s.st.LoadSettings()
	if err != nil || st.EmbedProviderID == 0 {
		return ""
	}
	return st.EmbedModel
}

// ---- a chat's own tool servers ----
//
// A tool server can belong to one chat: it is used there and nowhere else, on
// top of the servers from Settings.

func (s *Server) threadMCPCreate(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadThread(w, r)
	if !ok {
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	u := strings.TrimSpace(r.FormValue("url"))
	if name == "" || !validURL(u) {
		s.flash(w, r, "Name and a valid http(s) URL are required. Only remote (HTTP) MCP servers are supported.")
		return
	}
	if err := s.st.CreateThreadMCPServer(t, name, u, strings.TrimSpace(r.FormValue("headers")), r.FormValue("approval")); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.renderPanel(w, r, t)
}

// threadMCPAction enables or disables, switches the approval mode of, or
// deletes one of the chat's own tool servers.
func (s *Server) threadMCPAction(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadThread(w, r)
	if !ok {
		return
	}
	srv, err := s.st.ThreadServer(t.ID, pathID(r, "sid"))
	if err != nil {
		s.flash(w, r, "That server no longer exists.")
		return
	}
	switch r.FormValue("action") {
	case "toggle":
		err = s.st.ToggleMCPServer(srv.UserID, srv.ID)
	case "approval":
		mode := store.ApprovalAsk
		if srv.Asks() {
			mode = store.ApprovalAuto
		}
		err = s.st.SetMCPApproval(srv.UserID, srv.ID, mode)
	case "delete":
		err = s.st.DeleteMCPServer(srv.UserID, srv.ID)
	default:
		err = errors.New("unknown action")
	}
	if err != nil {
		s.flash(w, r, "Could not update the server: "+err.Error())
		return
	}
	s.renderPanel(w, r, t)
}

// ---- the read-only link of a chat ----

// shareLinksOn reports whether read-only links are allowed (Server → Settings).
func (s *Server) shareLinksOn() bool {
	st, err := s.st.LoadSettings()
	return err == nil && st.ShareLinks
}

// shareSave makes the link, or brings it up to date with the chat as it is now.
func (s *Server) shareSave(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadThread(w, r)
	if !ok {
		return
	}
	if !s.shareLinksOn() {
		s.errorPage(w, r, http.StatusForbidden, "Read-only links are turned off on this server.")
		return
	}
	if _, err := s.st.SaveShare(t.ID, r.FormValue("show_tools") == "1"); err != nil {
		s.serverError(w, r, err)
		return
	}
	if !isHX(r) {
		back(w, r, fmt.Sprintf("/t/%d", t.ID))
		return
	}
	s.renderPanel(w, r, t)
}

func (s *Server) shareStop(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadThread(w, r)
	if !ok {
		return
	}
	if err := s.st.DeleteShare(t.ID); err != nil {
		s.serverError(w, r, err)
		return
	}
	if !isHX(r) {
		back(w, r, fmt.Sprintf("/t/%d", t.ID))
		return
	}
	s.renderPanel(w, r, t)
}

// sharedMsg is one message as a read-only link shows it.
type sharedMsg struct {
	store.Message
	Calls  []callView
	Images []store.Attachment
	Files  []store.Attachment
}

// loadShare finds the link in the path. An unknown or stopped link is "not
// found", with nothing that tells the two apart.
func (s *Server) loadShare(r *http.Request) (*store.ThreadShare, *store.Thread, bool) {
	if !s.shareLinksOn() { // links are turned off: none of them works
		return nil, nil, false
	}
	sh, err := s.st.ShareByToken(r.PathValue("tok"))
	if err != nil {
		return nil, nil, false
	}
	t, err := s.st.ThreadByID(sh.ThreadID)
	if err != nil {
		return nil, nil, false
	}
	return sh, t, true
}

// sharedPage shows a chat to anyone who has its link. It needs no account and
// offers nothing to send: the page is a copy to read. It shows the chat as it
// was when the link was last updated, and tool calls only if that was chosen.
func (s *Server) sharedPage(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Robots-Tag", "noindex, nofollow")
	h.Set("Cache-Control", "no-store")
	sh, t, ok := s.loadShare(r)
	if !ok {
		w.WriteHeader(http.StatusNotFound)
		s.render(w, r, "shared", map[string]any{"Gone": true})
		return
	}
	msgs, err := s.st.SharedMessages(sh, sharedMaxLoad)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var ids []int64
	for _, m := range msgs {
		if m.Role != "tool" {
			ids = append(ids, m.ID)
		}
	}
	atts, _ := s.st.AttachmentsByMessage(ids)
	views := make([]sharedMsg, 0, len(msgs))
	for _, m := range msgs {
		if m.Status == store.MsgStreaming {
			continue
		}
		v := sharedMsg{Message: m}
		for _, a := range atts[m.ID] {
			switch {
			case a.IsImage():
				v.Images = append(v.Images, a)
			case a.IsAudio(): // recordings are made for one listener; not part of the copy
			default:
				v.Files = append(v.Files, a)
			}
		}
		if sh.ShowTools && m.ToolCalls != "" {
			var calls []struct {
				Function struct{ Name, Arguments string } `json:"function"`
			}
			json.Unmarshal([]byte(m.ToolCalls), &calls)
			for _, c := range calls {
				v.Calls = append(v.Calls, callView{Name: c.Function.Name, Args: c.Function.Arguments})
			}
		}
		if m.Role == "assistant" && strings.TrimSpace(m.Content) == "" && len(v.Calls) == 0 && len(v.Images) == 0 {
			continue // a step that only called tools, and tools are not shown
		}
		views = append(views, v)
	}
	owner := ""
	if u, err := s.st.UserByID(t.OwnerUserID); err == nil {
		owner = u.Username
	}
	s.render(w, r, "shared", map[string]any{"Title": t.Title, "Owner": owner, "Share": sh, "Messages": views})
}

// sharedFile serves a file of a message the link shows.
func (s *Server) sharedFile(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	sh, _, ok := s.loadShare(r)
	id := pathID(r, "aid")
	if !ok || !s.st.SharedAttachment(sh, id) {
		http.NotFound(w, r)
		return
	}
	a, err := s.st.AttachmentByID(id)
	if err != nil || a.IsAudio() {
		http.NotFound(w, r)
		return
	}
	s.sendAttachment(w, r, a, "private, max-age=3600")
}

// sendAttachment streams a stored file. Documents are sent as downloads with
// a safe content type so an uploaded HTML file can't run.
func (s *Server) sendAttachment(w http.ResponseWriter, r *http.Request, a *store.Attachment, cache string) {
	f, err := os.Open(s.st.AttachmentPath(a))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, _ := f.Stat()
	w.Header().Set("Cache-Control", cache)
	if a.IsImage() || a.IsAudio() {
		w.Header().Set("Content-Type", a.Mime)
		w.Header().Set("Content-Disposition", "inline")
	} else {
		ct := a.Mime
		if ct == "text/html" || ct == "text/xml" || ct == "application/xml" {
			ct = "text/plain"
		}
		w.Header().Set("Content-Type", ct+"; charset=utf-8")
		w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", safeFileName(a.OrigName)))
	}
	http.ServeContent(w, r, "", info.ModTime(), f)
}
