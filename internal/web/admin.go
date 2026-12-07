package web

import (
	"net/http"
	"strings"
	"time"

	"knitnox/internal/netguard"
	"knitnox/internal/store"
)

// The Server pages (/admin): what the whole of this Knitnox runs on.
//
//	/admin           the providers and their models
//	/admin/usage     what was used, and the token budget
//	/admin/settings  limits, memory, backups
//
// The provider handlers are in settings.go.

// ---- usage ----

func (s *Server) adminUsage(w http.ResponseWriter, r *http.Request) {
	rng := r.URL.Query().Get("range")
	now := time.Now().UTC()
	var since time.Time
	switch rng {
	case "today":
		since = store.PeriodStart("daily", now)
	case "7d":
		since = now.AddDate(0, 0, -7)
	case "all":
		since = time.Time{}
	default:
		rng = "30d"
		since = now.AddDate(0, 0, -30)
	}
	byModel, err := s.st.ModelUsageReport(since)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	var total store.UsageRow
	for _, m := range byModel {
		total.Requests += m.Requests
		total.PromptTokens += m.PromptTokens
		total.CompletionTokens += m.CompletionTokens
		total.Cost += m.Cost
	}
	u := currentUser(r)
	q, _ := s.st.QuotaFor(u.ID)
	used, _ := s.st.UsedTokens(u.ID, q.Period)
	s.render(w, r, "admin", map[string]any{
		"Tab": "usage", "Range": rng, "ByModel": byModel, "Total": total,
		"Ranges": []string{"today", "7d", "30d", "all"}, "Running": s.eng.RunningCount(),
		"Quota": q, "Used": used, "Saved": r.URL.Query().Get("saved") == "1",
	})
}

// adminBudget saves the token budget: how many tokens may be used in a day
// or a month before the AI stops answering (0 = no limit). It is a guard
// against a bill that runs away, for example from an alarm that rings often.
func (s *Server) adminBudget(w http.ResponseWriter, r *http.Request) {
	period := "monthly"
	if r.FormValue("period") == "daily" {
		period = "daily"
	}
	q := store.Quota{Period: period, TokenLimit: max(formInt(r, "token_limit", 0), 0)}
	if err := s.st.SetQuota(currentUser(r).ID, q); err != nil {
		s.serverError(w, r, err)
		return
	}
	http.Redirect(w, r, "/admin/usage?saved=1", http.StatusSeeOther)
}

// ---- settings ----

func (s *Server) adminSettings(w http.ResponseWriter, r *http.Request) {
	st, err := s.st.LoadSettings()
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	models, _ := s.st.AllModelOptions()
	providers, _ := s.st.ListProviders() // for the memory embedding model
	s.render(w, r, "admin", map[string]any{"Tab": "settings", "S": st, "Models": models, "Providers": providers, "Backup": s.backupStatus(st),
		"Saved": r.URL.Query().Get("saved") == "1"})
}

func (s *Server) adminSettingsSave(w http.ResponseWriter, r *http.Request) {
	clamp := func(name string, def, lo, hi int64) int {
		return int(min(max(formInt(r, name, def), lo), hi))
	}
	d := store.DefaultSettings()
	st := store.Settings{
		QueueMax:               clamp("queue_max", int64(d.QueueMax), 1, 100),
		AgentMaxSteps:          clamp("agent_max_steps", int64(d.AgentMaxSteps), 1, 50),
		ToolMaxRetries:         clamp("tool_max_retries", int64(d.ToolMaxRetries), 0, 10),
		LLMMaxRetries:          clamp("llm_max_retries", int64(d.LLMMaxRetries), 0, 10),
		CompactionPairs:        clamp("compaction_pairs", int64(d.CompactionPairs), 0, 10000),
		CompactionKeep:         clamp("compaction_keep", int64(d.CompactionKeep), 1, 1000),
		CompactionContextRatio: min(max(formFloat(r, "compaction_context_ratio"), 0), 0.95),
		CompactionModelID:      formInt(r, "compaction_model_id", 0),
		SystemPrompt:           strings.TrimSpace(r.FormValue("system_prompt")),
		MaxParallelRuns:        clamp("max_parallel_runs", int64(d.MaxParallelRuns), 0, 1000),
		ApprovalTimeoutMin:     clamp("approval_timeout_min", int64(d.ApprovalTimeoutMin), 1, 1440),
		LLMIdleSeconds:         clamp("llm_idle_seconds", int64(d.LLMIdleSeconds), 0, 3600),
		RunMaxMinutes:          clamp("run_max_minutes", int64(d.RunMaxMinutes), 0, 1440),
		BackupEveryHours:       clamp("backup_every_hours", int64(d.BackupEveryHours), 0, 720),
		BackupKeep:             clamp("backup_keep", int64(d.BackupKeep), 1, 365),
		UsageKeepDays:          clamp("usage_keep_days", int64(d.UsageKeepDays), 0, 36500),
		AlarmRunsKeep:          clamp("alarm_runs_keep", int64(d.AlarmRunsKeep), 0, 100000),
		BlockPrivateURLs:       r.FormValue("block_private_urls") == "1",
		EmbedProviderID:        formInt(r, "embed_provider_id", 0),
		EmbedModel:             strings.TrimSpace(r.FormValue("embed_model")),
		EmbedDimensions:        clamp("embed_dimensions", 0, 0, 8192),
		FeedMediaDaily:         clamp("feed_media_daily", int64(d.FeedMediaDaily), 0, 10000),
		ShareLinks:             r.FormValue("share_links") == "1",
	}
	if _, err := s.st.ProviderByID(st.EmbedProviderID); err != nil {
		st.EmbedProviderID = 0
	}
	if st.AlarmRunsKeep > 0 && st.AlarmRunsKeep < 20 {
		st.AlarmRunsKeep = 20 // the digest of earlier wake-ups needs some history
	}
	if err := s.st.SaveSettings(st); err != nil {
		s.serverError(w, r, err)
		return
	}
	netguard.SetBlockPrivate(st.BlockPrivateURLs)
	http.Redirect(w, r, "/admin/settings?saved=1", http.StatusSeeOther)
}
