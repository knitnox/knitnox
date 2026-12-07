package web

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"knitnox/internal/store"
)

// The first screen of the Feed is the posts: writing a post, the settings and
// the explanations are one click away, not on the page.
func TestFeedFirstScreenIsThePosts(t *testing.T) {
	a := newApp(t)
	alice := a.owner()
	a.st.CreateFeedPost(alice.id, store.FeedPostInput{Body: "A first post."}, store.FeedActor{})
	page := alice.get("/feed")
	for _, want := range []string{`id="add" method="post" action="/feed" data-reset hidden`, `data-toggle="#add"`, "A first post.", `href="/feed/settings"`, ">Posts<"} {
		if !strings.Contains(page, want) {
			t.Errorf("the feed is missing %q", want)
		}
	}
	for _, not := range []string{"<h2>AI access</h2>", "How the Feed works</h2>", "Your feed is empty", "Add my own model"} {
		if strings.Contains(page, not) {
			t.Errorf("the feed's first screen still shows %q", not)
		}
	}
	settings := alice.get("/feed/settings")
	for _, want := range []string{"<h2>AI access</h2>", "<h2>More settings</h2>", "Pictures, voice and video", "How the Feed works", `action="/feed/settings/models"`, "Automatic (no such model is set up yet)", `href="/feed"`} {
		if !strings.Contains(settings, want) {
			t.Errorf("feed settings is missing %q", want)
		}
	}
}

// Each model has a purpose. Picture, voice and video models are added under
// Server → Providers and chosen on the Feed settings page.
func TestFeedModelsAndKinds(t *testing.T) {
	a := newApp(t)
	alice := a.owner()
	visitor := a.visitor()
	visitor.csrf = alice.csrf

	// A chat model and a picture model; the kind is guessed from the name and can be changed.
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
	if code, _ := alice.hx(fmt.Sprintf("/admin/models/%d/kind", speaker), url.Values{"kind": {"hologram"}}); code != http.StatusBadRequest {
		t.Errorf("an unknown kind was accepted: %d", code)
	}
	if code, _ := visitor.hx(fmt.Sprintf("/admin/models/%d/kind", speaker), url.Values{"kind": {"chat"}}); code != http.StatusUnauthorized {
		t.Errorf("a visitor changed a model: %d", code)
	}
	if code, _ := alice.hx(fmt.Sprintf("/settings/models/%d/kind", speaker), url.Values{"kind": {"chat"}}); code != http.StatusNotFound && code != http.StatusMethodNotAllowed {
		t.Errorf("the old address for personal models still answers: %d", code)
	}
	if m, _ := a.st.ModelByID(speaker); m.Kind != store.ModelVoice {
		t.Fatalf("speaker-1 is now %q", m.Kind)
	}
	// The voice the voice model speaks with; the Feed's own voice name wins over it.
	if code, _ := alice.hx(fmt.Sprintf("/admin/models/%d/voice", speaker), url.Values{"voice_name": {" onyx "}}); code != http.StatusOK {
		t.Fatalf("set the voice name: %d", code)
	}
	if code, _ := visitor.hx(fmt.Sprintf("/admin/models/%d/voice", speaker), url.Values{"voice_name": {"echo"}}); code != http.StatusUnauthorized {
		t.Errorf("a visitor changed the voice of a model: %d", code)
	}
	m, _ := a.st.ModelByID(speaker)
	if m.VoiceName != "onyx" || a.st.VoiceNameFor(alice.id, m) != "onyx" {
		t.Fatalf("voice of speaker-1 = %q, in the Feed %q", m.VoiceName, a.st.VoiceNameFor(alice.id, m))
	}
	a.st.SaveFeedModels(alice.id, store.FeedModels{VoiceName: "shimmer"})
	if got := a.st.VoiceNameFor(alice.id, m); got != "shimmer" {
		t.Errorf("the Feed's own voice does not win: %q", got)
	}
	a.st.SaveFeedModels(alice.id, store.FeedModels{})
	alice.hx(fmt.Sprintf("/admin/providers/%d/models", pid), url.Values{"name": {"reader-2"}, "kind": {"voice"}, "voice_name": {"Kore"}, "vision": {"1"}})
	if m, _ := a.st.ModelByID(a.st.ModelIDByName(pid, "reader-2")); m == nil || m.Kind != store.ModelVoice || m.VoiceName != "Kore" || m.Vision {
		t.Fatalf("voice model added with a voice name = %+v", m)
	}
	a.st.DeleteModel(a.st.ModelIDByName(pid, "reader-2"))
	// A voice model has a box for its voice name and no "Images" switch; no name is filled in.
	providers := alice.get("/admin/providers")
	if !strings.Contains(providers, fmt.Sprintf(`hx-post="/admin/models/%d/voice"`, speaker)) || !strings.Contains(providers, `value="onyx"`) ||
		strings.Contains(providers, fmt.Sprintf(`hx-post="/admin/models/%d/vision"`, speaker)) {
		t.Error("the voice model's row is not: a voice name box, no Images switch")
	}
	if fs := alice.get("/feed/settings"); strings.Contains(fs, "alloy\"") || !strings.Contains(fs, `name="voice_name" value=""`) {
		t.Error("the Feed's voice name box is not empty")
	}
	alice.hx(fmt.Sprintf("/admin/providers/%d/models", pid), url.Values{"name": {"clip-maker"}, "kind": {"video"}})
	clip := a.st.ModelIDByName(pid, "clip-maker")
	if m, _ := a.st.ModelByID(clip); m == nil || m.Kind != store.ModelVideo || m.Vision {
		t.Fatalf("model added with a kind = %+v", m)
	}
	// Only the chat model can be picked for a chat.
	if home := alice.get("/"); !strings.Contains(home, "gpt-test") || strings.Contains(home, "dall-e-test") || strings.Contains(home, "speaker-1") || strings.Contains(home, "clip-maker") {
		t.Fatal("the chat's model list is not exactly the chat models")
	}
	if !strings.Contains(providers, `hx-post="/admin/models/`+fmt.Sprint(speaker)+`/kind"`) || !strings.Contains(providers, ">Pictures<") {
		t.Error("the providers page does not show what each model is for")
	}

	// Feed settings: each kind is chosen automatically until the owner picks a model or turns the kind off.
	page := alice.get("/feed/settings")
	for _, want := range []string{"Automatic: dall-e-test", "Automatic: speaker-1", "Automatic: clip-maker", ">Ready<", `href="/admin/providers"`} {
		if !strings.Contains(page, want) {
			t.Errorf("feed settings is missing %q", want)
		}
	}
	for _, gone := range []string{"Add my own model", "data-quick-provider", "(your own)", "The server's model"} {
		if strings.Contains(page, gone) {
			t.Errorf("feed settings still shows %q", gone)
		}
	}
	if !strings.Contains(alice.get("/feed"), `name="media" value="image"`) {
		t.Error("the composer does not offer a picture although a picture model is set up")
	}
	if code, _, _ := alice.post("/feed/settings/models/add", url.Values{"kind": {"image"}, "model": {"my-painter"}, "base_url": {"https://api.example.com/v1/"}, "api_key": {"sk-x"}}); code != http.StatusNotFound && code != http.StatusMethodNotAllowed {
		t.Errorf("the quick form for a personal model still answers: %d", code)
	}
	if all, _ := a.st.ListProviders(); len(all) != 1 {
		t.Fatalf("%d providers, want 1", len(all))
	}

	// Saving the choices: a chosen model, automatic, off. A model of another kind is not taken.
	painter := a.st.ModelIDByName(pid, "dall-e-test")
	alice.post("/feed/settings/models", url.Values{"image_model_id": {fmt.Sprint(painter)}, "voice_model_id": {"0"}, "video_model_id": {"-1"}, "voice_name": {"nova"}})
	if fm := a.st.FeedModelsFor(alice.id); fm.Image != painter || fm.Voice != 0 || fm.Video != -1 || fm.VoiceName != "nova" {
		t.Fatalf("saved choices = %+v", fm)
	}
	if !strings.Contains(alice.get("/feed/settings"), "Off: never make videos") || strings.Contains(alice.get("/feed"), `name="media" value="video"`) {
		t.Error("a kind that is turned off is still offered")
	}
	alice.post("/feed/settings/models", url.Values{"image_model_id": {fmt.Sprint(clip)}})
	if fm := a.st.FeedModelsFor(alice.id); fm.Image == clip {
		t.Fatalf("a video model was chosen for pictures: %+v", fm)
	}

	// Asking for a picture while pictures are off says what to do, and posts nothing.
	a.st.SaveFeedModels(alice.id, store.FeedModels{Image: -1})
	if code, msg := alice.hx("/feed", url.Values{"body": {"x"}, "media": {"image"}, "media_prompt": {"a tree"}}); code != http.StatusBadRequest || !strings.Contains(msg, "Feed settings") {
		t.Fatalf("picture without a model: %d %s", code, msg)
	}
	if n := a.st.CountFeed(alice.id, store.FeedFilter{View: store.FeedViewMine}); n != 0 {
		t.Errorf("a post was saved although its picture was refused: %d", n)
	}
}
