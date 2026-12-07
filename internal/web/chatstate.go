package web

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"knitnox/internal/engine"
	"knitnox/internal/store"
)

// What a chat keeps beside its messages: a note, tasks and an alarm. They live
// in the chat's panel:
//
//	GET  /t/{id}/chips           open tasks and the alarm, for the top of the chat
//	POST /t/{id}/note            save the note
//	POST /t/{id}/tasks           add a task
//	POST /t/{id}/tasks/{tid}     action = done | todo | doing | save | delete
//	POST /t/{id}/tasks/clear     remove the finished tasks
//	POST /t/{id}/alarm           set the alarm (time, prompt, repeat)
//	POST /t/{id}/alarm/pause     pause it, or let it ring again
//	POST /t/{id}/alarm/run       ring now, on top of its own times
//	POST /t/{id}/alarm/off       remove it
//
// The AI changes the same things with its own tools (engine/chatstate.go,
// engine/alarm.go). Every change answers with the panel drawn again and tells
// the other open pages of the chat (engine.EvState).

const (
	instructionsMax = 8000 // characters of a chat's instructions
	panelDoneTasks  = 30   // finished tasks listed in the panel
)

// taskView is a task with its due date in words.
type taskView struct {
	store.Task
	DueWords string // "today", "tomorrow", "3 days late"
	DueKind  string // "" | late | today | later
}

// alarmView is a chat's alarm in the viewer's own time.
type alarmView struct {
	Prompt   string
	Paused   bool
	Repeat   int    // minutes, 0 = once
	Every    string // "every day"; "" = once
	When     string // "Tue 8 Dec, 09:00"
	WhenFull string
	Input    string // the same moment for a datetime-local box
	ByAI     bool   // the AI set it
	Waiting  bool   // its time has come; it rings as soon as the chat is free
}

// State is "on" or "paused", as the sidebar marks it.
func (a *alarmView) State() string {
	switch {
	case a == nil:
		return ""
	case a.Paused:
		return store.AlarmPaused
	}
	return store.AlarmOn
}

const inputTime = "2006-01-02T15:04" // what a datetime-local box sends and takes

// alarmView returns the alarm of t as u sees it, or nil when it has none.
func (s *Server) alarmView(t *store.Thread, u *store.User) *alarmView {
	a, err := s.st.AlarmFor(t.ID)
	if err != nil || a == nil {
		return nil
	}
	at := a.When().In(u.Location())
	return &alarmView{Prompt: a.Prompt, Paused: a.Paused, Repeat: a.RepeatMinutes, Every: engine.RepeatWords(a.RepeatMinutes),
		When: at.Format("Mon 2 Jan, 15:04"), WhenFull: at.Format("Monday 2 January 2006, 15:04"), Input: at.Format(inputTime),
		ByAI: a.SetBy == store.ByAI, Waiting: !a.Paused && !a.When().After(time.Now())}
}

// repeatOption is one choice of how often an alarm rings.
type repeatOption struct {
	Minutes  int
	Label    string
	Selected bool
}

// The choices offered in the panel. The AI may set any gap between
// store.AlarmMinRepeat and store.AlarmMaxRepeat; such a gap is shown as one more choice.
var repeatChoices = []int{0, 15, 30, 60, 120, 240, 480, 720, 1440, 2880, 10080}

// alarmForm is what the "set the alarm" form starts with.
type alarmForm struct {
	At, Min, Max string // datetime-local values in the viewer's time
	Prompt       string
	Zone         string
	Repeats      []repeatOption
}

func newAlarmForm(a *alarmView, u *store.User) alarmForm {
	now := time.Now().In(u.Location())
	f := alarmForm{Min: now.Format(inputTime), Max: now.AddDate(0, 0, store.AlarmMaxAhead).Format(inputTime), Zone: u.Location().String()}
	// A new alarm starts at the next full hour that is at least half an hour away.
	f.At = now.Add(90 * time.Minute).Truncate(time.Hour).Format(inputTime)
	cur := 0
	if a != nil {
		f.Prompt, cur = a.Prompt, a.Repeat
		if a.Input > f.Min { // still ahead: keep the time
			f.At = a.Input
		}
	}
	known := false
	for _, m := range repeatChoices {
		label := "Once"
		if m > 0 {
			label = strings.ToUpper(engine.RepeatWords(m)[:1]) + engine.RepeatWords(m)[1:]
		}
		f.Repeats = append(f.Repeats, repeatOption{m, label, m == cur})
		known = known || m == cur
	}
	if !known {
		w := engine.RepeatWords(cur)
		f.Repeats = append(f.Repeats, repeatOption{cur, strings.ToUpper(w[:1]) + w[1:], true})
	}
	return f
}

// stateData adds what the panel shows of a chat's note, tasks, memory and alarm.
func (s *Server) stateData(data map[string]any, t *store.Thread, u *store.User) {
	today := engine.Today(u.Location())
	open, done := s.st.TaskCounts(t.ID)
	var openTasks, doneTasks []taskView
	list, _ := s.st.ListTasks(t.ID, false, store.TaskMaxOpen+panelDoneTasks)
	for _, k := range list {
		v := taskView{Task: k}
		if k.Open() {
			v.DueWords, v.DueKind = engine.DueWords(k.Due, today)
			openTasks = append(openTasks, v)
		} else if len(doneTasks) < panelDoneTasks {
			doneTasks = append(doneTasks, v)
		}
	}
	data["Tasks"], data["DoneTasks"], data["OpenCount"], data["DoneCount"] = openTasks, doneTasks, open, done
	data["Today"] = today
	data["NoteMax"], data["InstructionsMax"] = store.NoteMax, instructionsMax
	data["MemoryCount"] = s.st.MemoryStats(store.ThreadMemory(t), "").Memories
	off := s.st.ThreadToolsOff(t.ID)
	data["StateOff"], data["MemoryOff"], data["AlarmToolOff"] = off[store.ToolTasks], off[store.ToolMemory], off[store.ToolAlarm]
	data["AlarmForm"] = newAlarmForm(s.alarmView(t, u), u)
	data["AlarmDailyMax"] = store.AlarmDailyMax
}

// threadChips answers the small facts at the top of a chat (open tasks, the
// alarm) drawn again, after one of them changed.
func (s *Server) threadChips(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadThread(w, r)
	if !ok {
		return
	}
	data := map[string]any{"Thread": t}
	data["OpenTasks"], _ = s.st.TaskCounts(t.ID)
	data["Alarm"] = s.alarmView(t, currentUser(r))
	w.Header().Set("Cache-Control", "no-store")
	s.renderPartial(w, r, "chat", "chat-chips", data)
}

// exportState is what a chat keeps beside its messages, for the JSON export.
func (s *Server) exportState(t *store.Thread) map[string]any {
	out := map[string]any{"instructions": t.Instructions, "note": t.Note}
	type task struct {
		Title  string `json:"title"`
		Notes  string `json:"notes,omitempty"`
		Status string `json:"status"`
		Due    string `json:"due,omitempty"`
		By     string `json:"created_by"`
		At     string `json:"created_at"`
	}
	tasks := []task{}
	list, _ := s.st.ListTasks(t.ID, false, 2000)
	for _, k := range list {
		tasks = append(tasks, task{k.Title, k.Notes, k.Status, k.Due, k.CreatedBy, k.CreatedAt})
	}
	out["tasks"] = tasks
	if a, _ := s.st.AlarmFor(t.ID); a != nil {
		out["alarm"] = map[string]any{"wake_at": a.WakeAt, "prompt": a.Prompt, "repeat_minutes": a.RepeatMinutes, "paused": a.Paused}
	}
	type memory struct {
		Content string `json:"content"`
		At      string `json:"updated_at"`
	}
	mems := []memory{}
	owner := store.ThreadMemory(t)
	for before := int64(0); len(mems) < 5000; {
		page, err := s.st.ListMemories(owner, "", before, 200)
		if err != nil || len(page) == 0 {
			break
		}
		for _, m := range page {
			mems = append(mems, memory{m.Content, m.UpdatedAt})
		}
		before = page[len(page)-1].ID
	}
	out["memories"] = mems
	return out
}

// stateChanged tells the open pages of a chat that its note, tasks or alarm
// changed, and answers with the panel drawn again.
func (s *Server) stateChanged(w http.ResponseWriter, r *http.Request, t *store.Thread) {
	s.hub.Publish(t.ID, engine.EvState, nil)
	if !isHX(r) {
		back(w, r, fmt.Sprintf("/t/%d", t.ID))
		return
	}
	fresh, err := s.st.ThreadByID(t.ID) // the note may have changed
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	s.renderPanel(w, r, fresh)
}

// stateError answers a mistake in a form of the panel in plain words.
func (s *Server) stateError(w http.ResponseWriter, r *http.Request, err error) {
	for _, known := range []error{store.ErrTaskTitle, store.ErrTaskDue, store.ErrTaskStatus, store.ErrTaskFull,
		store.ErrAlarmPrompt, store.ErrAlarmTime} {
		if errors.Is(err, known) {
			msg := err.Error()
			s.errorPage(w, r, http.StatusBadRequest, strings.ToUpper(msg[:1])+msg[1:]+".")
			return
		}
	}
	if errors.Is(err, store.ErrNotFound) {
		s.errorPage(w, r, http.StatusNotFound, "That is not in this chat (any more). Close the panel and open it again.")
		return
	}
	s.serverError(w, r, err)
}

// ---- note ----

func (s *Server) noteSave(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadThread(w, r)
	if !ok {
		return
	}
	note := strings.TrimSpace(strings.ReplaceAll(r.FormValue("note"), "\r\n", "\n"))
	if rs := []rune(note); len(rs) > store.NoteMax {
		s.errorPage(w, r, http.StatusBadRequest, fmt.Sprintf("The note is too long: %d characters, and it can hold %d. Move the details into tasks or shorten it.", len(rs), store.NoteMax))
		return
	}
	if err := s.st.SetThreadNote(t.ID, note); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.stateChanged(w, r, t)
}

// ---- tasks ----

func (s *Server) taskCreate(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadThread(w, r)
	if !ok {
		return
	}
	if _, err := s.st.CreateTask(t.ID, r.FormValue("title"), r.FormValue("notes"), strings.TrimSpace(r.FormValue("due")), store.ByUser); err != nil {
		s.stateError(w, r, err)
		return
	}
	s.stateChanged(w, r, t)
}

func (s *Server) taskAction(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadThread(w, r)
	if !ok {
		return
	}
	id := pathID(r, "tid")
	var err error
	switch action := r.FormValue("action"); action {
	case store.TaskDone, store.TaskTodo, store.TaskDoing:
		err = s.st.UpdateTask(t.ID, id, store.TaskPatch{Status: &action})
	case "save":
		title, notes, due := r.FormValue("title"), r.FormValue("notes"), strings.TrimSpace(r.FormValue("due"))
		err = s.st.UpdateTask(t.ID, id, store.TaskPatch{Title: &title, Notes: &notes, Due: &due})
	case "delete":
		err = s.st.DeleteTask(t.ID, id)
	default:
		s.errorPage(w, r, http.StatusBadRequest, "Unknown action.")
		return
	}
	if err != nil {
		s.stateError(w, r, err)
		return
	}
	s.stateChanged(w, r, t)
}

func (s *Server) tasksClearDone(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadThread(w, r)
	if !ok {
		return
	}
	if _, err := s.st.ClearDoneTasks(t.ID); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.stateChanged(w, r, t)
}

// ---- alarm ----

func (s *Server) alarmSave(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadThread(w, r)
	if !ok {
		return
	}
	u := currentUser(r)
	at, err := time.ParseInLocation(inputTime, strings.TrimSpace(r.FormValue("at")), u.Location())
	if err != nil {
		s.errorPage(w, r, http.StatusBadRequest, "Choose the date and time the alarm should ring.")
		return
	}
	prompt := strings.TrimSpace(r.FormValue("prompt"))
	if rs := []rune(prompt); len(rs) > store.AlarmPromptMax {
		s.errorPage(w, r, http.StatusBadRequest, fmt.Sprintf("The prompt is too long: %d characters, and it can hold %d. Put the details into the chat's note.", len(rs), store.AlarmPromptMax))
		return
	}
	if err := s.eng.SetAlarm(t.ID, at, prompt, int(formInt(r, "repeat", 0)), store.ByUser); err != nil {
		s.stateError(w, r, err)
		return
	}
	s.stateChanged(w, r, t)
}

func (s *Server) alarmOff(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadThread(w, r)
	if !ok {
		return
	}
	if _, err := s.st.DeleteAlarm(t.ID); err != nil {
		s.serverError(w, r, err)
		return
	}
	s.stateChanged(w, r, t)
}

func (s *Server) alarmPause(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadThread(w, r)
	if !ok {
		return
	}
	if err := s.st.PauseAlarm(t.ID, r.FormValue("paused") == "1"); err != nil {
		s.stateError(w, r, err)
		return
	}
	s.stateChanged(w, r, t)
}

// alarmRun rings the alarm now. The wake-up shows up in the chat like any
// other; when the alarm rings by itself next stays as it is.
func (s *Server) alarmRun(w http.ResponseWriter, r *http.Request) {
	t, ok := s.loadThread(w, r)
	if !ok {
		return
	}
	switch err := s.eng.RingNow(t.ID); {
	case errors.Is(err, store.ErrThreadBusy):
		s.errorPage(w, r, http.StatusConflict, "The chat is working on something right now. Try again when it has finished.")
	case errors.Is(err, engine.ErrNoAlarm):
		s.errorPage(w, r, http.StatusBadRequest, "This chat has no alarm. Set one first.")
	case err != nil:
		s.serverError(w, r, err)
	case isHX(r):
		w.Header().Set("HX-Trigger", "close-panel") // the wake-up is in the chat: show it
		w.WriteHeader(http.StatusNoContent)
	default:
		back(w, r, fmt.Sprintf("/t/%d", t.ID))
	}
}
