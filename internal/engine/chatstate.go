package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"knitnox/internal/store"
)

// A chat's note and tasks
//
// Beside its messages and its memory, every chat keeps one note and a list of
// tasks (store/state.go). The owner edits them in the chat's panel; this file
// gives them to the AI.
//
// The AI is shown the current state on every turn, in a <chat_state> block at
// the end of the newest user message. It is not in the system prompt: that
// would change the start of the prompt whenever a task is ticked off, and
// throw the provider's prompt cache away (see clock.go). The system prompt
// only holds stateNote, which never changes.

// EvState tells open pages that a chat's note, tasks or alarm changed.
const EvState = "state"

const (
	stateTasksShown = 30  // open tasks listed in <chat_state> and in an alarm's prompt
	taskListMax     = 60  // tasks one task_list returns
	taskNoteShown   = 300 // characters of a task's notes in a list
)

const stateNote = "\n\n## This chat's note and tasks\n" +
	"This chat keeps one note and a list of tasks. They belong to this chat and stay when the conversation gets long and its older messages are summarised. " +
	"What they hold right now is given at the end of the newest user message, inside <chat_state> tags. Knitnox adds that block: the user did not type it, and it is left out while there is nothing to show.\n" +
	"- The note is one short text for what should stay true in this chat: decisions, preferences, where things stand. Call note_write to change it. It replaces the whole note, so include everything that should stay. Keep it short, and never put passwords or keys in it.\n" +
	"- Call task_add when the user wants something done later or lists things to do, task_update when a task changes or is finished (status todo, doing or done), and task_delete when it is no longer wanted. task_list also shows finished tasks.\n" +
	"- The user can read and change the note and the tasks in the chat's panel. Say briefly what you changed.\n"

// Today is the calendar day (YYYY-MM-DD) it is right now in loc.
func Today(loc *time.Location) string {
	if loc == nil {
		loc = time.UTC
	}
	return time.Now().In(loc).Format("2006-01-02")
}

// DueWords says when a task is due relative to today, in plain words:
// "today", "tomorrow", "Fri 13 Nov", "3 days late". kind is "" (no date),
// "late", "today" or "later", for colouring.
func DueWords(due, today string) (words, kind string) {
	d, err := time.Parse("2006-01-02", due)
	if err != nil {
		return "", ""
	}
	t, err := time.Parse("2006-01-02", today)
	if err != nil {
		return due, "later"
	}
	days := int(d.Sub(t).Hours() / 24)
	switch {
	case days < -1:
		return fmt.Sprintf("%d days late", -days), "late"
	case days == -1:
		return "1 day late", "late"
	case days == 0:
		return "today", "today"
	case days == 1:
		return "tomorrow", "later"
	case days < 7:
		return d.Format("Monday"), "later"
	case d.Year() == t.Year():
		return d.Format("Mon 2 Jan"), "later"
	}
	return d.Format("2 Jan 2006"), "later"
}

// taskLine is one task in a list for the model.
func taskLine(t store.Task, today string) string {
	line := fmt.Sprintf("- #%d [%s] %s", t.ID, t.Status, t.Title)
	if t.Due != "" {
		words, _ := DueWords(t.Due, today)
		line += fmt.Sprintf(", due %s (%s)", t.Due, words)
	}
	if t.Notes != "" {
		line += ": " + oneLine(t.Notes, taskNoteShown)
	}
	return line
}

// openTasks writes the open tasks of a chat, one per line ("" when there are none).
func (e *Engine) openTasks(threadID int64, loc *time.Location) string {
	tasks, err := e.st.ListTasks(threadID, true, stateTasksShown+1)
	if err != nil || len(tasks) == 0 {
		return ""
	}
	var b strings.Builder
	today := Today(loc)
	for i, t := range tasks {
		if i == stateTasksShown {
			b.WriteString("(There are more open tasks: call task_list to see all.)\n")
			break
		}
		b.WriteString(taskLine(t, today) + "\n")
	}
	return b.String()
}

// chatState is the <chat_state> block for a turn somebody sent: the note, the
// open tasks and the alarm, as far as this run has the tools for them. It is
// "" when there is nothing to show.
func (e *Engine) chatState(tc *turnCtx) string {
	var b strings.Builder
	if tc.stateOn {
		if note := strings.TrimSpace(tc.thread.Note); note != "" {
			b.WriteString("Note:\n" + note + "\n")
		}
		if tasks := e.openTasks(tc.thread.ID, tc.loc); tasks != "" {
			if b.Len() > 0 {
				b.WriteString("\n")
			}
			b.WriteString("Open tasks:\n" + tasks)
		}
	}
	if tc.alarmOn {
		if a, err := e.st.AlarmFor(tc.thread.ID); err == nil && a != nil {
			if b.Len() > 0 {
				b.WriteString("\n")
			}
			b.WriteString("Alarm: " + alarmWords(a, tc.loc) + "\nIts prompt: " + oneLine(a.Prompt, 600) + "\n")
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return "\n\n<chat_state>\n" + b.String() + "</chat_state>"
}

// taskStatus understands the names other tools use for the three statuses.
func taskStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "todo", "to do", "pending", "open":
		return store.TaskTodo
	case "doing", "in_progress", "in progress", "started":
		return store.TaskDoing
	case "done", "completed", "complete", "finished":
		return store.TaskDone
	}
	return s
}

// addStateTools gives a run the note and the task list of its chat.
func (e *Engine) addStateTools(ts *toolset, tc *turnCtx) {
	threadID := tc.thread.ID
	changed := func() { e.hub.Publish(threadID, EvState, nil) }

	ts.addLocal("note_write", fmt.Sprintf("Replace this chat's note with new text (at most %d characters). The note is shown to you on every turn, so keep it short and current. An empty text clears it.", store.NoteMax),
		`{"type":"object","properties":{"text":{"type":"string","description":"The whole new note"}},"required":["text"]}`,
		func(_ context.Context, raw json.RawMessage) string {
			var in struct {
				Text *string `json:"text"`
				Note *string `json:"note"`
			}
			if msg := parseArgs(raw, &in); msg != "" {
				return msg
			}
			if in.Text == nil {
				in.Text = in.Note
			}
			if in.Text == nil {
				return "Error: text is required."
			}
			if n := len([]rune(strings.TrimSpace(*in.Text))); n > store.NoteMax {
				return fmt.Sprintf("Error: the note would have %d characters; it takes at most %d. Shorten it: keep what still matters and move lasting facts to memory.", n, store.NoteMax)
			}
			if err := e.st.SetThreadNote(threadID, *in.Text); err != nil {
				return "Error: " + err.Error()
			}
			tc.thread.Note = strings.TrimSpace(*in.Text)
			changed()
			if tc.thread.Note == "" {
				return "The note is empty now."
			}
			return "The note is saved."
		})

	ts.addLocal("task_add", "Add a task to this chat's task list.",
		`{"type":"object","properties":{"title":{"type":"string","description":"What is to be done, in a few words"},"notes":{"type":"string","description":"Optional details"},"due":{"type":"string","description":"Optional day it is due, as YYYY-MM-DD"}},"required":["title"]}`,
		func(_ context.Context, raw json.RawMessage) string {
			var in struct {
				Title string `json:"title"`
				Notes string `json:"notes"`
				Due   string `json:"due"`
			}
			if msg := parseArgs(raw, &in); msg != "" {
				return msg
			}
			id, err := e.st.CreateTask(threadID, in.Title, in.Notes, in.Due, store.ByAI)
			if err != nil {
				return "Error: " + err.Error()
			}
			changed()
			return fmt.Sprintf("Added as task #%d.", id)
		})

	ts.addLocal("task_update", "Change a task of this chat: its status (todo, doing, done), title, notes or due day. Fields you leave out stay as they are.",
		`{"type":"object","properties":{"id":{"type":"integer"},"status":{"type":"string","enum":["todo","doing","done"]},"title":{"type":"string"},"notes":{"type":"string"},"due":{"type":"string","description":"YYYY-MM-DD, or an empty text for no day"}},"required":["id"]}`,
		func(_ context.Context, raw json.RawMessage) string {
			var in struct {
				ID     int64   `json:"id"`
				Status *string `json:"status"`
				Title  *string `json:"title"`
				Notes  *string `json:"notes"`
				Due    *string `json:"due"`
			}
			if msg := parseArgs(raw, &in); msg != "" {
				return msg
			}
			if in.Status != nil {
				s := taskStatus(*in.Status)
				in.Status = &s
			}
			err := e.st.UpdateTask(threadID, in.ID, store.TaskPatch{Title: in.Title, Notes: in.Notes, Status: in.Status, Due: in.Due})
			if errors.Is(err, store.ErrNotFound) {
				return fmt.Sprintf("Error: this chat has no task #%d.", in.ID)
			}
			if err != nil {
				return "Error: " + err.Error()
			}
			changed()
			t, err := e.st.TaskByID(threadID, in.ID)
			if err != nil {
				return fmt.Sprintf("Task #%d updated.", in.ID)
			}
			return "Updated: " + strings.TrimPrefix(taskLine(*t, Today(tc.loc)), "- ")
		})

	ts.addLocal("task_delete", "Remove a task from this chat's list for good. For a task that was done, use task_update with status done instead.",
		`{"type":"object","properties":{"id":{"type":"integer"}},"required":["id"]}`,
		func(_ context.Context, raw json.RawMessage) string {
			var in struct {
				ID int64 `json:"id"`
			}
			if msg := parseArgs(raw, &in); msg != "" {
				return msg
			}
			if err := e.st.DeleteTask(threadID, in.ID); err != nil {
				if errors.Is(err, store.ErrNotFound) {
					return fmt.Sprintf("Error: this chat has no task #%d.", in.ID)
				}
				return "Error: " + err.Error()
			}
			changed()
			return fmt.Sprintf("Task #%d deleted.", in.ID)
		})

	ts.addLocal("task_list", "List this chat's tasks with their notes. The open ones are already shown to you; use this to see finished tasks or to look again after changes.",
		`{"type":"object","properties":{"include_done":{"type":"boolean","description":"Also list finished tasks"}}}`,
		func(_ context.Context, raw json.RawMessage) string {
			var in struct {
				IncludeDone bool `json:"include_done"`
			}
			if msg := parseArgs(raw, &in); msg != "" {
				return msg
			}
			tasks, err := e.st.ListTasks(threadID, !in.IncludeDone, taskListMax)
			if err != nil {
				return "Error: " + err.Error()
			}
			if len(tasks) == 0 {
				if in.IncludeDone {
					return "This chat has no tasks."
				}
				return "This chat has no open tasks."
			}
			today := Today(tc.loc)
			lines := make([]string, 0, len(tasks))
			for _, t := range tasks {
				lines = append(lines, taskLine(t, today))
			}
			return clipOutput(strings.Join(lines, "\n"))
		})
}
