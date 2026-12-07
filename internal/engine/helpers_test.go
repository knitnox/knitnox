package engine

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"knitnox/internal/store"
)

// llmRequest is what a scripted model sees of each call.
type llmRequest struct {
	System   string
	Messages int
	LastRole string
	Last     string   // the last message, without its time stamp
	LastUser string   // the last message a user (or the alarm) wrote, without its time stamp
	All      []string // every message after the system prompt, as "role: content"
	Tools    []string
}

func (r llmRequest) hasTool(name string) bool {
	for _, t := range r.Tools {
		if t == name {
			return true
		}
	}
	return false
}

// said reports whether any message after the system prompt contains text.
func (r llmRequest) said(text string) bool {
	for _, m := range r.All {
		if strings.Contains(m, text) {
			return true
		}
	}
	return false
}

// scriptLLM is an OpenAI-compatible endpoint driven by a function: it returns
// either text, or a tool name plus JSON arguments to call. Every request is recorded.
func scriptLLM(t *testing.T, script func(llmRequest) (text, tool, args string)) (*httptest.Server, func() []llmRequest) {
	var mu sync.Mutex
	var seen []llmRequest
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
			Tools []struct {
				Function struct{ Name string } `json:"function"`
			} `json:"tools"`
		}
		json.NewDecoder(r.Body).Decode(&req)
		in := llmRequest{Messages: len(req.Messages)}
		if len(req.Messages) > 0 {
			in.System = req.Messages[0].Content
			in.LastRole = req.Messages[len(req.Messages)-1].Role
			in.Last = unstamp(req.Messages[len(req.Messages)-1].Content)
			for _, m := range req.Messages[1:] {
				in.All = append(in.All, m.Role+": "+unstamp(m.Content))
				if m.Role == "user" {
					in.LastUser = unstamp(m.Content)
				}
			}
		}
		for _, tool := range req.Tools {
			in.Tools = append(in.Tools, tool.Function.Name)
		}
		mu.Lock()
		seen = append(seen, in)
		mu.Unlock()

		text, tool, args := script(in)
		w.Header().Set("Content-Type", "text/event-stream")
		send := func(v any) {
			b, _ := json.Marshal(v)
			fmt.Fprintf(w, "data: %s\n\n", b)
		}
		if tool != "" {
			send(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"tool_calls": []any{
				map[string]any{"index": 0, "id": "c1", "type": "function", "function": map[string]any{"name": tool, "arguments": args}},
			}}, "finish_reason": "tool_calls"}}})
		} else {
			send(map[string]any{"choices": []any{map[string]any{"delta": map[string]any{"content": text}}}})
		}
		send(map[string]any{"choices": []any{}, "usage": map[string]any{"prompt_tokens": 10, "completion_tokens": 5}})
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	return srv, func() []llmRequest {
		mu.Lock()
		defer mu.Unlock()
		return append([]llmRequest(nil), seen...)
	}
}

// waitThreadIdle waits for the newest run of a chat to end and returns it.
func waitThreadIdle(t *testing.T, f *fixture, threadID int64) *store.Run {
	t.Helper()
	return waitRun(t, f.st, f.st.LastRunID(threadID))
}

// newChat makes a personal chat of the fixture's owner with the fixture's model.
func newChat(t *testing.T, f *fixture) *store.Thread {
	t.Helper()
	id, err := f.st.CreateThread(f.owner, f.modelID)
	if err != nil {
		t.Fatal(err)
	}
	return mustThread(t, f.st, id)
}

// mediaProvider is a fake provider with the picture and voice endpoints.
type mediaProvider struct {
	*httptest.Server
	mu      sync.Mutex
	prompts []string // what the image endpoint was asked for, in order
}

func newMediaProvider(t *testing.T) *mediaProvider {
	mp := &mediaProvider{}
	var pic bytes.Buffer
	png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 40, 30)))
	fail := func(w http.ResponseWriter, prompt string) bool {
		if strings.Contains(prompt, "fail") {
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"error":{"message":"content policy says no"}}`)
			return true
		}
		return false
	}
	body := func(r *http.Request) map[string]any {
		var m map[string]any
		json.NewDecoder(r.Body).Decode(&m)
		return m
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /images/generations", func(w http.ResponseWriter, r *http.Request) {
		prompt, _ := body(r)["prompt"].(string)
		if fail(w, prompt) {
			return
		}
		mp.mu.Lock()
		mp.prompts = append(mp.prompts, prompt)
		mp.mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"b64_json": base64.StdEncoding.EncodeToString(pic.Bytes())}}})
	})
	mux.HandleFunc("POST /audio/speech", func(w http.ResponseWriter, r *http.Request) {
		in := body(r)
		if text, _ := in["input"].(string); fail(w, text) {
			return
		}
		w.Header().Set("Content-Type", "audio/mpeg")
		fmt.Fprintf(w, "ID3 voice=%v", in["voice"])
	})
	mp.Server = httptest.NewServer(mux)
	t.Cleanup(mp.Close)
	return mp
}

// sharedProvider is the id of the fixture's provider.
func sharedProvider(t *testing.T, f *fixture) int64 {
	ps, err := f.st.ListProviders()
	if err != nil || len(ps) == 0 {
		t.Fatal("no provider", err)
	}
	return ps[0].ID
}
