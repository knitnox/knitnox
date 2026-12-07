package web

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"knitnox/internal/store"
)

// Feed settings (/feed/settings): whether the AI may post ("AI access"), and
// under "More settings" how long posts are kept and which models make the
// pictures, voice and video on posts. The models are the ones under
// Server → Providers.

// feedModelPick is one of the three model choices on the Feed settings page.
type feedModelPick struct {
	Kind    string // image | voice | video
	Field   string // form field
	Label   string
	Hint    string
	Chosen  int64 // 0 = the first model of that kind, -1 = off, else a model id
	Server  string
	Options []store.ModelOption
	Working bool // a model will be used as things stand
}

func (s *Server) feedSettingsPage(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	fm := s.st.FeedModelsFor(u.ID)
	picks := []feedModelPick{
		{Kind: store.MediaImage, Field: "image_model_id", Label: "Pictures", Hint: "Draws a picture from a description, such as “a loaf of bread on a wooden table”.", Chosen: fm.Image},
		{Kind: store.MediaVoice, Field: "voice_model_id", Label: "Voice", Hint: "Reads a post aloud, so you can listen instead of read.", Chosen: fm.Voice},
		{Kind: store.MediaVideo, Field: "video_model_id", Label: "Video", Hint: "Makes a short video from a description. This is slow (minutes) and usually the most expensive.", Chosen: fm.Video},
	}
	kinds := s.eng.FeedMediaKinds(u.ID)
	for i := range picks {
		p := &picks[i]
		p.Options, _ = s.st.KindModelOptions(p.Kind)
		if len(p.Options) > 0 {
			p.Server = p.Options[0].ModelName
		}
		p.Working = kinds[p.Kind]
	}
	st, _ := s.st.LoadSettings()
	s.render(w, r, "feed", map[string]any{
		"Tab": "settings", "On": s.st.FeedEnabled(u.ID), "BinDays": store.FeedBinDays,
		"Notice": r.URL.Query().Get("done"), "Picks": picks, "VoiceName": fm.VoiceName,
		"MediaDaily": st.FeedMediaDaily, "AlarmDaily": store.FeedAlarmDaily,
		"BinCount": s.st.CountFeed(u.ID, store.FeedFilter{View: store.FeedViewBin}),
		"KeepDays": s.st.FeedKeepDays(u.ID), "KeepChoices": store.FeedKeepChoices,
	})
}

// feedModelsSave stores which models make the media for the feed.
func (s *Server) feedModelsSave(w http.ResponseWriter, r *http.Request) {
	u := currentUser(r)
	pick := func(field, kind string) int64 {
		v := formInt(r, field, 0)
		if v <= 0 {
			return max(v, -1)
		}
		opts, _ := s.st.KindModelOptions(kind)
		for _, o := range opts {
			if o.ModelID == v {
				return v
			}
		}
		return 0 // no such model (any more): the first one of that kind
	}
	fm := store.FeedModels{Image: pick("image_model_id", store.MediaImage), Voice: pick("voice_model_id", store.MediaVoice),
		Video: pick("video_model_id", store.MediaVideo), VoiceName: r.FormValue("voice_name")}
	if err := s.st.SaveFeedModels(u.ID, fm); err != nil {
		s.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/feed/settings?done=models#models", http.StatusSeeOther)
}

// feedMedia serves the picture, recording or video of a post the viewer may
// see. The file came from an AI provider, so it is handed out under a policy
// that lets it do nothing but be shown or played.
func (s *Server) feedMedia(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.FeedPostVisible(currentUser(r).ID, pathID(r, "id"), s.feedPublicOn())
	if err != nil || p.MediaStatus != store.MediaReady || p.MediaFile == "" {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(s.st.FeedMediaPath(p))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	h := w.Header()
	h.Set("Content-Type", p.MediaMime)
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "private, max-age=86400")
	http.ServeContent(w, r, "", time.Time{}, f) // answers range requests, which players need to seek
}

// ---- what a model is for (Server → Providers) ----

func (s *Server) adminModelKind(w http.ResponseWriter, r *http.Request) {
	kind := r.FormValue("kind")
	if !store.ValidModelKind(kind) {
		s.errorPage(w, r, http.StatusBadRequest, "Unknown kind of model.")
		return
	}
	s.modelAction(w, r, func(id int64) error { return s.st.SetModelKind(id, kind) })
}

// adminModelVoice sets the voice a voice model speaks with, unless another
// one is chosen in Feed settings.
func (s *Server) adminModelVoice(w http.ResponseWriter, r *http.Request) {
	name := r.FormValue("voice_name")
	s.modelAction(w, r, func(id int64) error { return s.st.SetModelVoiceName(id, name) })
}

// modelKindWords is what the kinds are called on the page.
var modelKindWords = map[string]string{store.ModelChat: "Chat", store.ModelEmbedding: "Embedding (memory search)",
	store.ModelImage: "Pictures", store.ModelVoice: "Voice", store.ModelVideo: "Video"}

func modelKindLabel(kind string) string {
	if w := modelKindWords[kind]; w != "" {
		return w
	}
	return fmt.Sprint(kind)
}
