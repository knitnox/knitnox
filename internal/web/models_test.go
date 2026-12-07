package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"knitnox/internal/store"
)

// Each model has a purpose: chat, embedding, pictures or voice. It is guessed
// from the name under Server → Providers and can be changed there. Pictures in
// a chat and "Read aloud" use the first model of their kind, with nothing to
// choose anywhere else.
func TestModelKinds(t *testing.T) {
	a := newApp(t)
	alice := a.owner()
	visitor := a.visitor()
	visitor.csrf = alice.csrf

	alice.post("/admin/providers", url.Values{"name": {"Main"}, "base_url": {"http://127.0.0.1:9/v1"}, "models": {"gpt-test, dall-e-test, speaker-1"}})
	all, _ := a.st.ListProviders()
	pid := all[0].ID
	kinds := map[string]string{}
	for _, m := range all[0].Models {
		kinds[m.Name] = m.Kind
	}
	if kinds["gpt-test"] != store.ModelChat || kinds["dall-e-test"] != store.ModelImage || kinds["speaker-1"] != store.ModelChat {
		t.Fatalf("guessed kinds = %v", kinds)
	}
	speaker := a.st.ModelIDByName(pid, "speaker-1")
	if code, _ := alice.hx(fmt.Sprintf("/admin/models/%d/kind", speaker), url.Values{"kind": {"voice"}}); code != http.StatusOK {
		t.Fatalf("change kind: %d", code)
	}
	for _, kind := range []string{"hologram", "video"} {
		if code, _ := alice.hx(fmt.Sprintf("/admin/models/%d/kind", speaker), url.Values{"kind": {kind}}); code != http.StatusBadRequest {
			t.Errorf("the kind %q was accepted: %d", kind, code)
		}
	}
	if code, _ := visitor.hx(fmt.Sprintf("/admin/models/%d/kind", speaker), url.Values{"kind": {"chat"}}); code != http.StatusUnauthorized {
		t.Errorf("a visitor changed a model: %d", code)
	}
	if m, _ := a.st.ModelByID(speaker); m.Kind != store.ModelVoice {
		t.Fatalf("speaker-1 is now %q", m.Kind)
	}

	// The voice a voice model speaks with is set on its row.
	if code, _ := alice.hx(fmt.Sprintf("/admin/models/%d/voice", speaker), url.Values{"voice_name": {" onyx "}}); code != http.StatusOK {
		t.Fatalf("set the voice name: %d", code)
	}
	if code, _ := visitor.hx(fmt.Sprintf("/admin/models/%d/voice", speaker), url.Values{"voice_name": {"echo"}}); code != http.StatusUnauthorized {
		t.Errorf("a visitor changed the voice of a model: %d", code)
	}
	if m, _ := a.st.ModelByID(speaker); m.VoiceName != "onyx" {
		t.Fatalf("voice of speaker-1 = %q", m.VoiceName)
	}
	alice.hx(fmt.Sprintf("/admin/providers/%d/models", pid), url.Values{"name": {"reader-2"}, "kind": {"voice"}, "voice_name": {"Kore"}, "vision": {"1"}})
	if m, _ := a.st.ModelByID(a.st.ModelIDByName(pid, "reader-2")); m == nil || m.Kind != store.ModelVoice || m.VoiceName != "Kore" || m.Vision {
		t.Fatalf("voice model added with a voice name = %+v", m)
	}

	// A voice model has a box for its voice name and no "Images" switch; the page says what each model is for.
	providers := alice.get("/admin/providers")
	if !strings.Contains(providers, fmt.Sprintf(`hx-post="/admin/models/%d/voice"`, speaker)) || !strings.Contains(providers, `value="onyx"`) ||
		strings.Contains(providers, fmt.Sprintf(`hx-post="/admin/models/%d/vision"`, speaker)) {
		t.Error("the voice model's row is not: a voice name box, no Images switch")
	}
	if !strings.Contains(providers, `hx-post="/admin/models/`+fmt.Sprint(speaker)+`/kind"`) || !strings.Contains(providers, ">Pictures<") || !strings.Contains(providers, ">Voice<") {
		t.Error("the providers page does not show what each model is for")
	}
	if strings.Contains(providers, ">Video<") || strings.Contains(providers, "Feed") {
		t.Error("the providers page still offers video models or names the Feed")
	}

	// Only the chat model can be picked for a chat.
	if home := alice.get("/"); !strings.Contains(home, "gpt-test") || strings.Contains(home, "dall-e-test") || strings.Contains(home, "speaker-1") {
		t.Fatal("the chat's model list is not exactly the chat models")
	}

	// The first model of a kind, in the order of the list (by name), is the
	// one that is used; the next takes over when it is switched off.
	reader := a.st.ModelIDByName(pid, "reader-2")
	if m, _, _ := a.st.MediaModel(store.ModelVoice); m == nil || m.Name != "reader-2" {
		t.Fatalf("the voice model = %+v", m)
	}
	if code, _ := alice.hx(fmt.Sprintf("/admin/models/%d/toggle", reader), url.Values{}); code != http.StatusOK {
		t.Fatalf("switch a model off: %d", code)
	}
	if m, _, _ := a.st.MediaModel(store.ModelVoice); m == nil || m.Name != "speaker-1" || m.VoiceName != "onyx" {
		t.Fatalf("the voice model after switching the first off = %+v", m)
	}

	// The Tools menu of a chat offers pictures now that a picture model exists.
	tid, _ := a.st.CreateThread(alice.id, 0)
	if page := alice.get(fmt.Sprintf("/t/%d", tid)); !strings.Contains(page, "Make a picture and show it in the chat") || strings.Contains(page, "No picture model yet") {
		t.Error("the Tools menu does not offer pictures although a picture model is set up")
	}
	if code, _, _ := alice.hxPost(fmt.Sprintf("/t/%d/tools", tid), url.Values{"key": {store.ToolPictures}, "on": {"0"}}); code != http.StatusOK || !a.st.ThreadToolsOff(tid)[store.ToolPictures] {
		t.Fatalf("pictures off for one chat: %d", code)
	}
}

// The daily limit for pictures and recordings is a server setting; the Feed's
// pages and its settings are gone.
func TestMediaLimitSetting(t *testing.T) {
	a := newApp(t)
	alice := a.owner()

	page := alice.get("/admin/settings")
	for _, want := range []string{"Pictures and voice", `name="media_daily"`, `value="20"`} {
		if !strings.Contains(page, want) {
			t.Errorf("the server settings lack %q", want)
		}
	}
	for _, gone := range []string{"feed_media_daily", "Feed", "videos"} {
		if strings.Contains(page, gone) {
			t.Errorf("the server settings still say %q", gone)
		}
	}
	alice.post("/admin/settings", url.Values{"media_daily": {"3"}, "queue_max": {"7"}, "max_parallel_runs": {"3"}, "approval_timeout_min": {"5"}})
	if st, _ := a.st.LoadSettings(); st.MediaDaily != 3 {
		t.Fatalf("the daily limit = %d", st.MediaDaily)
	}
	if page := alice.get("/admin/settings"); !strings.Contains(page, `name="media_daily" type="number" min="0" max="10000" value="3"`) {
		t.Error("the saved limit is not shown")
	}

	for _, path := range []string{"/feed", "/feed/settings", "/feed/more", "/feed/p/1", "/feed/p/1/media", "/feed/p/1/picture.svg", "/feed/events"} {
		if code := alice.getStatus(path); code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, code)
		}
	}
	for _, path := range []string{"/feed", "/feed/settings", "/feed/settings/models", "/feed/p/1/delete"} {
		if code, _, _ := alice.post(path, url.Values{"body": {"x"}, "enabled": {"1"}}); code != http.StatusNotFound && code != http.StatusMethodNotAllowed {
			t.Errorf("POST %s = %d, want it gone", path, code)
		}
	}
	for _, p := range []string{"/", "/settings", "/help/guide"} {
		if strings.Contains(alice.get(p), `href="/feed`) {
			t.Errorf("%s still links to the Feed", p)
		}
	}
}
