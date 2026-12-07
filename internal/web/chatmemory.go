package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"knitnox/internal/engine"
	"knitnox/internal/store"
)

// A chat's memory
//
// Every chat has a memory of its own (store/memory.go). These pages show it:
//
//	/t/{id}/memory               the facts the AI saved in this chat, with a search
//	/t/{id}/memory?all=1         the same over all chats
//	/t/{id}/memory/things        the things those facts mention, and the map of how they connect
//	/t/{id}/memory/things/{eid}  one thing
//
// Only the AI writes to a memory. You read it and can delete what is wrong.
// Nothing is added or edited by hand. How the memory is searched (the
// embedding model) is one setting for all chats, under Server → Settings.

const (
	memoryPageSize   = 30  // memories per page of the list
	memorySearchSize = 30  // results shown for a search
	memoryGraphNodes = 30  // things drawn on the map at first / per expansion
	memoryThingRels  = 100 // connections listed on a thing's page
	memoryThingMems  = 50  // memories listed on a thing's page
)

// embedView describes the search quality of a memory for the page.
type embedView struct {
	On       bool // matching by meaning is available
	Model    string
	Provider string
	Pending  int // memories still waiting for a vector
}

// memView is one fact as a page of a chat's memory shows it.
type memView struct {
	store.Memory
	Elsewhere bool // it belongs to another chat than the one whose page this is
}

func memViews(threadID int64, mems []store.Memory) []memView {
	views := make([]memView, len(mems))
	for i := range mems {
		views[i] = memView{mems[i], mems[i].ThreadID != threadID}
	}
	return views
}

// memData is the part of a chat's memory page every tab shows.
func (s *Server) memData(r *http.Request, t *store.Thread, tab string) map[string]any {
	owner := store.ThreadMemory(t)
	ev, key := embedView{}, ""
	if em := s.eng.MemoryEmbedder(owner); em != nil {
		ev, key = embedView{On: true, Model: em.Model, Provider: em.Provider}, em.Key
	}
	stats := s.st.MemoryStats(owner, key)
	if ev.On {
		ev.Pending = stats.Memories - stats.Indexed
	}
	off := s.st.ThreadToolsOff(t.ID)
	return map[string]any{"Tab": tab, "Thread": t, "Stats": stats, "Embed": ev,
		"Base": fmt.Sprintf("/t/%d/memory", t.ID), "Notice": r.URL.Query().Get("done"),
		"MemoryOn": !off[store.ToolMemory], "OthersOn": !off[store.ToolChats]}
}

func (s *Server) chatMemory(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadThread(w, r)
	if !ok {
		return
	}
	u := currentUser(r)
	owner := store.ThreadMemory(t)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if rs := []rune(q); len(rs) > 200 {
		q = string(rs[:200])
	}
	data := s.memData(r, t, "memory")
	data["Query"] = q
	// All chats can be looked through at once, as a chat's AI can.
	all := r.URL.Query().Get("all") == "1"
	scope, params := owner, url.Values{}
	if all {
		scope = store.AllChats(u.ID)
		params.Set("all", "1")
		data["AllStats"] = s.st.MemoryStats(scope, "")
	}
	data["All"] = all

	var mems []store.Memory
	var err error
	if q != "" {
		var smart bool
		mems, smart, err = s.eng.SearchMemory(r.Context(), scope, q, memorySearchSize)
		data["Smart"] = smart
	} else {
		before, _ := parseInt(r.URL.Query().Get("before"))
		mems, err = s.st.ListMemories(scope, "", before, memoryPageSize+1)
		if len(mems) > memoryPageSize {
			mems = mems[:memoryPageSize]
			params.Set("before", fmt.Sprint(mems[len(mems)-1].ID))
			data["Older"] = fmt.Sprintf("/t/%d/memory?%s", t.ID, params.Encode())
		}
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	data["Memories"] = memViews(t.ID, mems)
	s.render(w, r, "memory", data)
}

// The things and connections of a chat's memory. Nothing here changes
// anything: the AI names the things and keeps the names tidy.

func (s *Server) chatMemoryThings(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadThread(w, r)
	if !ok {
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if rs := []rune(q); len(rs) > 80 {
		q = string(rs[:80])
	}
	things, err := s.st.ListEntities(store.ThreadMemory(t), q, 300)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	data := s.memData(r, t, "things")
	data["Query"], data["Things"] = q, things
	s.render(w, r, "memory", data)
}

func (s *Server) chatMemoryThing(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadThread(w, r)
	if !ok {
		return
	}
	owner := store.ThreadMemory(t)
	thing, err := s.st.EntityByID(owner, pathID(r, "eid"))
	if err != nil {
		s.errorPage(w, r, http.StatusNotFound, "That thing is not in this chat's memory (any more).")
		return
	}
	rels, relTotal, err := s.st.EntityRelations(owner, []int64{thing.ID}, memoryThingRels, 0)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	mems, memTotal, err := s.st.EntityMemories(owner, []int64{thing.ID}, memoryThingMems)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	data := s.memData(r, t, "thing")
	data["Thing"], data["Relations"], data["RelTotal"] = thing, rels, relTotal
	data["Memories"], data["MemTotal"] = memViews(t.ID, mems), memTotal
	s.render(w, r, "memory", data)
}

// chatMemoryGraph answers the map on those pages: a small part of the graph as JSON.
func (s *Server) chatMemoryGraph(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadThread(w, r)
	if !ok {
		return
	}
	s.writeMemoryGraph(w, r, store.ThreadMemory(t))
}

// writeMemoryGraph sends the part of o's graph around ?focus= (0 = overview).
// The caller has already checked that the reader may see o's memory.
func (s *Server) writeMemoryGraph(w http.ResponseWriter, r *http.Request, o store.MemOwner) {
	focus, _ := parseInt(r.URL.Query().Get("focus"))
	g, err := s.st.MemoryGraphAround(o, focus, memoryGraphNodes)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	type node struct {
		ID       int64  `json:"id"`
		Name     string `json:"name"`
		Memories int    `json:"memories"`
		Links    int    `json:"links"`
	}
	type edge struct {
		S int64  `json:"s"`
		T int64  `json:"t"`
		P string `json:"p"`
	}
	out := struct {
		Nodes []node `json:"nodes"`
		Edges []edge `json:"edges"`
		More  bool   `json:"more"`
	}{Nodes: []node{}, Edges: []edge{}, More: g.More}
	for _, n := range g.Nodes {
		out.Nodes = append(out.Nodes, node{n.ID, n.Name, n.Memories, n.Links})
	}
	for _, e := range g.Edges {
		out.Edges = append(out.Edges, edge{e.SubjectID, e.ObjectID, e.Predicate})
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	json.NewEncoder(w).Encode(out)
}

func (s *Server) chatMemoryDelete(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadThread(w, r)
	if !ok {
		return
	}
	owner := store.ThreadMemory(t)
	m, err := s.st.MemoryByID(owner, pathID(r, "mid"))
	if err != nil {
		s.errorPage(w, r, http.StatusNotFound, "That memory is not in this chat (any more).")
		return
	}
	if err := s.st.DeleteMemory(owner, m.ID); err != nil && !errors.Is(err, store.ErrNotFound) {
		s.serverError(w, r, err)
		return
	}
	if isHX(r) || isFetch(r) {
		w.WriteHeader(http.StatusOK) // the card is swapped for nothing
		return
	}
	back(w, r, fmt.Sprintf("/t/%d/memory", t.ID))
}

// chatMemoryClear wipes everything one chat remembers.
func (s *Server) chatMemoryClear(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadThread(w, r)
	if !ok {
		return
	}
	if err := s.st.DeleteAllMemories(store.ThreadMemory(t)); err != nil {
		s.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/t/%d/memory?done=wiped", t.ID), http.StatusSeeOther)
}

// testEmbedding tries an embedding model and writes one line about the result.
func testEmbedding(ctx context.Context, w http.ResponseWriter, p *store.Provider, model string, dims int) {
	if !p.Enabled {
		fmt.Fprint(w, "This provider is disabled. Enable it first.")
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	em := &engine.Embedder{BaseURL: p.BaseURL, APIKey: p.APIKey, Model: model, Dimensions: dims}
	n, err := em.Test(ctx)
	if err != nil {
		fmt.Fprintf(w, "It did not work: %s", templateEscape(preview(err.Error(), 300)))
		return
	}
	fmt.Fprintf(w, "It works. %s answers with %d numbers per text.", templateEscape(model), n)
}

// adminEmbedTest tries the embedding model typed into Server → Settings.
func (s *Server) adminEmbedTest(w http.ResponseWriter, r *http.Request) {
	pid := formInt(r, "embed_provider_id", 0)
	model := strings.TrimSpace(r.FormValue("embed_model"))
	if pid == 0 || model == "" {
		fmt.Fprint(w, "Pick a provider and type a model name first.")
		return
	}
	p, err := s.st.ProviderByID(pid)
	if err != nil {
		fmt.Fprint(w, "Pick one of the providers.")
		return
	}
	testEmbedding(r.Context(), w, p, model, int(min(max(formInt(r, "embed_dimensions", 0), 0), 8192)))
}
