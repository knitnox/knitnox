package store

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

// What a chat keeps beside its messages and its memory:
//
//	note   one short text, kept up to date by the AI and by the owner
//	tasks  a to-do list
//	alarm  a time and a prompt. When it rings, the AI works in the chat with a
//	       fresh context: it sees the note, the open tasks and the prompt, but
//	       none of the earlier messages (engine/alarm.go).
//
// Every chat has a note, tasks and, when one is set, an alarm.

// Limits and fixed values.
const (
	NoteMax        = 6000 // characters of a chat's note
	TaskTitleMax   = 200
	TaskNotesMax   = 2000
	TaskMaxOpen    = 200  // open tasks one chat can hold
	AlarmPromptMax = 2000 // characters of an alarm's prompt

	AlarmMinRepeat = 5           // minutes; the shortest gap of a repeating alarm
	AlarmMaxRepeat = 60 * 24 * 7 // minutes; the longest gap of a repeating alarm (a week)
	AlarmMaxAhead  = 366         // days; how far in the future an alarm can be set
	AlarmDailyMax  = 48          // wake-ups one chat gets per UTC day
	AlarmMaxFails  = 3           // failed wake-ups in a row before the alarm pauses itself

	TaskTodo  = "todo"
	TaskDoing = "doing"
	TaskDone  = "done"

	ByUser = "user"
	ByAI   = "ai"
)

var (
	ErrTaskTitle  = errors.New("a task needs a title")
	ErrTaskDue    = errors.New("the due date must look like 2026-12-31")
	ErrTaskStatus = errors.New("the status must be todo, doing or done")
	ErrTaskFull   = errors.New("this chat has too many open tasks; finish or delete some first")

	ErrAlarmPrompt = errors.New("an alarm needs a prompt: what should be done when it rings")
	ErrAlarmTime   = errors.New("the alarm time must be in the future, at most a year ahead")
)

// ValidTaskStatus reports whether s is a task status.
func ValidTaskStatus(s string) bool { return s == TaskTodo || s == TaskDoing || s == TaskDone }

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func by(who string) string {
	if who == ByAI {
		return ByAI
	}
	return ByUser
}

// ---- note ----

// SetThreadNote replaces a chat's note.
func (s *Store) SetThreadNote(threadID int64, note string) error {
	_, err := s.DB.Exec(`UPDATE threads SET note = ? WHERE id = ?`, clip(strings.TrimSpace(note), NoteMax), threadID)
	return err
}

// ---- tasks ----

// Task is one entry of a chat's to-do list.
type Task struct {
	ID        int64
	ThreadID  int64
	Title     string
	Notes     string
	Status    string
	Due       string // YYYY-MM-DD or ""
	CreatedBy string // ByUser | ByAI
	CreatedAt string
	UpdatedAt string
}

// Open reports whether the task is still to do.
func (t Task) Open() bool { return t.Status != TaskDone }

func cleanDue(due string) (string, error) {
	due = strings.TrimSpace(due)
	if due == "" {
		return "", nil
	}
	if _, err := time.Parse("2006-01-02", due); err != nil {
		return "", ErrTaskDue
	}
	return due, nil
}

func cleanTitle(s string) string { return clip(strings.Join(strings.Fields(s), " "), TaskTitleMax) }

const taskCols = `id, thread_id, title, notes, status, due_date, created_by, created_at, updated_at`

func scanTasks(rows *sql.Rows) ([]Task, error) {
	defer rows.Close()
	var out []Task
	for rows.Next() {
		var t Task
		if err := rows.Scan(&t.ID, &t.ThreadID, &t.Title, &t.Notes, &t.Status, &t.Due, &t.CreatedBy, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// CreateTask adds a task to a chat. who is ByUser or ByAI.
func (s *Store) CreateTask(threadID int64, title, notes, due, who string) (int64, error) {
	title = cleanTitle(title)
	if title == "" {
		return 0, ErrTaskTitle
	}
	due, err := cleanDue(due)
	if err != nil {
		return 0, err
	}
	if open, _ := s.TaskCounts(threadID); open >= TaskMaxOpen {
		return 0, ErrTaskFull
	}
	res, err := s.DB.Exec(`INSERT INTO thread_tasks(thread_id, title, notes, due_date, created_by) VALUES (?, ?, ?, ?, ?)`,
		threadID, title, clip(strings.TrimSpace(notes), TaskNotesMax), due, by(who))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// TaskByID returns one task of a chat.
func (s *Store) TaskByID(threadID, id int64) (*Task, error) {
	rows, err := s.DB.Query(`SELECT `+taskCols+` FROM thread_tasks WHERE id = ? AND thread_id = ?`, id, threadID)
	if err != nil {
		return nil, err
	}
	list, err := scanTasks(rows)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return &list[0], nil
}

// ListTasks returns a chat's tasks: the open ones first (what is being worked
// on, then by due date, then oldest first), then the finished ones, newest
// first. With openOnly the finished ones are left out.
func (s *Store) ListTasks(threadID int64, openOnly bool, limit int) ([]Task, error) {
	where := `thread_id = ?`
	if openOnly {
		where += ` AND status != 'done'`
	}
	rows, err := s.DB.Query(`SELECT `+taskCols+` FROM thread_tasks WHERE `+where+`
		ORDER BY status = 'done', status != 'doing',
		         CASE WHEN status = 'done' THEN '' WHEN due_date = '' THEN '9999' ELSE due_date END,
		         CASE WHEN status = 'done' THEN -id ELSE id END
		LIMIT ?`, threadID, limit)
	if err != nil {
		return nil, err
	}
	return scanTasks(rows)
}

// TaskCounts returns how many tasks of a chat are open and how many are done.
func (s *Store) TaskCounts(threadID int64) (open, done int) {
	s.DB.QueryRow(`SELECT COALESCE(SUM(status != 'done'), 0), COALESCE(SUM(status = 'done'), 0)
		FROM thread_tasks WHERE thread_id = ?`, threadID).Scan(&open, &done)
	return
}

// TaskPatch changes the given fields of a task; nil leaves a field as it is.
type TaskPatch struct {
	Title, Notes, Status, Due *string
}

func (s *Store) UpdateTask(threadID, id int64, p TaskPatch) error {
	t, err := s.TaskByID(threadID, id)
	if err != nil {
		return err
	}
	if p.Title != nil {
		if t.Title = cleanTitle(*p.Title); t.Title == "" {
			return ErrTaskTitle
		}
	}
	if p.Notes != nil {
		t.Notes = clip(strings.TrimSpace(*p.Notes), TaskNotesMax)
	}
	if p.Status != nil {
		if !ValidTaskStatus(*p.Status) {
			return ErrTaskStatus
		}
		t.Status = *p.Status
	}
	if p.Due != nil {
		if t.Due, err = cleanDue(*p.Due); err != nil {
			return err
		}
	}
	_, err = s.DB.Exec(`UPDATE thread_tasks SET title = ?, notes = ?, status = ?, due_date = ?, updated_at = ? WHERE id = ? AND thread_id = ?`,
		t.Title, t.Notes, t.Status, t.Due, Now(), id, threadID)
	return err
}

func (s *Store) DeleteTask(threadID, id int64) error {
	res, err := s.DB.Exec(`DELETE FROM thread_tasks WHERE id = ? AND thread_id = ?`, id, threadID)
	return affected(res, err)
}

// ClearDoneTasks removes a chat's finished tasks and reports how many there were.
func (s *Store) ClearDoneTasks(threadID int64) (int64, error) {
	res, err := s.DB.Exec(`DELETE FROM thread_tasks WHERE thread_id = ? AND status = 'done'`, threadID)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// ---- alarm ----

// Alarm is the alarm of one chat.
type Alarm struct {
	ThreadID      int64
	OwnerUserID   int64  // the chat's owner (filled by DueAlarms and AlarmFor)
	WakeAt        string // UTC
	Prompt        string
	RepeatMinutes int    // 0 = ring once
	SetBy         string // ByUser | ByAI
	Paused        bool
	Fails         int // wake-ups in a row that went wrong
}

// Repeats reports whether the alarm rings again after it rang.
func (a *Alarm) Repeats() bool { return a != nil && a.RepeatMinutes > 0 }

// When is WakeAt as a time.
func (a *Alarm) When() time.Time {
	t, _ := time.Parse("2006-01-02 15:04:05", a.WakeAt)
	return t
}

const alarmCols = `a.thread_id, t.owner_user_id, a.wake_at, a.prompt, a.repeat_minutes, a.set_by, a.paused, a.fails`
const alarmFrom = ` FROM thread_alarms a JOIN threads t ON t.id = a.thread_id `

func scanAlarms(rows *sql.Rows) ([]Alarm, error) {
	defer rows.Close()
	var out []Alarm
	for rows.Next() {
		var a Alarm
		if err := rows.Scan(&a.ThreadID, &a.OwnerUserID, &a.WakeAt, &a.Prompt, &a.RepeatMinutes, &a.SetBy, &a.Paused, &a.Fails); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AlarmFor returns a chat's alarm, or nil when it has none.
func (s *Store) AlarmFor(threadID int64) (*Alarm, error) {
	rows, err := s.DB.Query(`SELECT `+alarmCols+alarmFrom+`WHERE a.thread_id = ?`, threadID)
	if err != nil {
		return nil, err
	}
	list, err := scanAlarms(rows)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// CleanRepeat brings the gap of a repeating alarm into the allowed range.
// 0 (ring once) stays 0.
func CleanRepeat(minutes int) int {
	if minutes <= 0 {
		return 0
	}
	return min(max(minutes, AlarmMinRepeat), AlarmMaxRepeat)
}

// SetAlarm sets a chat's alarm, replacing the one it had. The new alarm is
// not paused and starts with a clean record.
func (s *Store) SetAlarm(threadID int64, at time.Time, prompt string, repeatMinutes int, who string) error {
	prompt = clip(strings.TrimSpace(prompt), AlarmPromptMax)
	if prompt == "" {
		return ErrAlarmPrompt
	}
	now := time.Now()
	if !at.After(now) || at.After(now.AddDate(0, 0, AlarmMaxAhead)) {
		return ErrAlarmTime
	}
	res, err := s.DB.Exec(`INSERT INTO thread_alarms(thread_id, wake_at, prompt, repeat_minutes, set_by)
		SELECT id, ?, ?, ?, ? FROM threads WHERE id = ?
		ON CONFLICT(thread_id) DO UPDATE SET wake_at = excluded.wake_at, prompt = excluded.prompt,
		repeat_minutes = excluded.repeat_minutes, set_by = excluded.set_by, paused = 0, fails = 0, updated_at = ?`,
		FormatTime(at), prompt, CleanRepeat(repeatMinutes), by(who), threadID, Now())
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteAlarm removes a chat's alarm. It reports whether there was one.
func (s *Store) DeleteAlarm(threadID int64) (bool, error) {
	res, err := s.DB.Exec(`DELETE FROM thread_alarms WHERE thread_id = ?`, threadID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// PauseAlarm pauses a chat's alarm or lets it ring again. An alarm that is
// switched back on starts with a clean record, and one whose time has passed
// while it was paused rings at the next tick.
func (s *Store) PauseAlarm(threadID int64, paused bool) error {
	res, err := s.DB.Exec(`UPDATE thread_alarms SET paused = ?, fails = 0, updated_at = ? WHERE thread_id = ?`, b2i(paused), Now(), threadID)
	return affected(res, err)
}

// DueAlarms returns the alarms that should ring now: not paused, time passed,
// and the owner's account is in use.
func (s *Store) DueAlarms(now string) ([]Alarm, error) {
	rows, err := s.DB.Query(`SELECT `+alarmCols+alarmFrom+`WHERE a.paused = 0 AND a.wake_at <= ? ORDER BY a.wake_at LIMIT 200`, now)
	if err != nil {
		return nil, err
	}
	return scanAlarms(rows)
}

// MoveAlarm sets the next time a chat's alarm rings, and nothing else.
func (s *Store) MoveAlarm(threadID int64, at time.Time) error {
	_, err := s.DB.Exec(`UPDATE thread_alarms SET wake_at = ? WHERE thread_id = ?`, FormatTime(at), threadID)
	return err
}

// AlarmResult records how a wake-up of a repeating alarm ended. After
// AlarmMaxFails failures in a row the alarm pauses itself; paused reports
// that this call did it. An alarm that rang once is gone, and nothing happens.
func (s *Store) AlarmResult(threadID int64, ok bool) (paused bool, err error) {
	if ok {
		_, err = s.DB.Exec(`UPDATE thread_alarms SET fails = 0 WHERE thread_id = ? AND fails != 0`, threadID)
		return false, err
	}
	res, err := s.DB.Exec(`UPDATE thread_alarms SET fails = fails + 1, paused = (fails + 1 >= ?), updated_at = ?
		WHERE thread_id = ? AND paused = 0`, AlarmMaxFails, Now(), threadID)
	if err != nil {
		return false, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return false, nil
	}
	err = s.DB.QueryRow(`SELECT paused FROM thread_alarms WHERE thread_id = ?`, threadID).Scan(&paused)
	return paused, err
}

// AlarmRunsToday counts the wake-ups a chat had since midnight UTC.
func (s *Store) AlarmRunsToday(threadID int64) int {
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM runs WHERE thread_id = ? AND kind = 'alarm' AND created_at >= ?`,
		threadID, time.Now().UTC().Format("2006-01-02")+" 00:00:00").Scan(&n)
	return n
}

// ErrThreadBusy is returned when a wake-up cannot start because the chat is working.
var ErrThreadBusy = errors.New("the chat is busy")

// EnqueueAlarmRun queues a wake-up: a run of kind alarm whose one message is
// the alarm's prompt, written in the owner's name. It refuses while the chat
// has a turn queued or running, so a wake-up never cuts into a conversation.
func (s *Store) EnqueueAlarmRun(threadID, ownerID int64, prompt string) (runID int64, err error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var busy int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM runs WHERE thread_id = ? AND status IN ('pending', 'running')`, threadID).Scan(&busy); err != nil {
		return 0, err
	}
	if busy > 0 {
		return 0, ErrThreadBusy
	}
	res, err := tx.Exec(`INSERT INTO runs(thread_id, author_user_id, kind) VALUES (?, ?, 'alarm')`, threadID, ownerID)
	if err != nil {
		return 0, err
	}
	runID, _ = res.LastInsertId()
	if _, err := tx.Exec(`INSERT INTO messages(thread_id, run_id, author_user_id, role, content) VALUES (?, ?, ?, 'user', ?)`,
		threadID, runID, ownerID, prompt); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`UPDATE threads SET updated_at = ? WHERE id = ?`, Now(), threadID); err != nil {
		return 0, err
	}
	return runID, tx.Commit()
}

// ThreadBusy reports whether the thread has a queued or running run.
func (s *Store) ThreadBusy(threadID int64) bool {
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM runs WHERE thread_id = ? AND status IN ('pending', 'running')`, threadID).Scan(&n)
	return n > 0
}

// InsertNotice adds a finished, AI-authored message to a thread without
// starting a turn (used when Knitnox itself has something to say in a chat,
// for example that the alarm paused itself).
func (s *Store) InsertNotice(threadID int64, content string) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := Now()
	res, err := tx.Exec(`INSERT INTO runs(thread_id, status, started_at, finished_at) VALUES (?, 'done', ?, ?)`, threadID, now, now)
	if err != nil {
		return err
	}
	runID, _ := res.LastInsertId()
	if _, err := tx.Exec(`INSERT INTO messages(thread_id, run_id, role, content) VALUES (?, ?, 'assistant', ?)`, threadID, runID, content); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE threads SET updated_at = ? WHERE id = ?`, now, threadID); err != nil {
		return err
	}
	return tx.Commit()
}

// WakeUp is one past alarm wake-up in short form.
type WakeUp struct {
	ID        int64
	Status    string
	Error     string
	CreatedAt string
	Answer    string // the final assistant text
}

// RecentWakeUps returns the newest finished alarm wake-ups of a chat that are
// older than run beforeRun, newest first.
func (s *Store) RecentWakeUps(threadID, beforeRun int64, limit int) ([]WakeUp, error) {
	rows, err := s.DB.Query(`SELECT r.id, r.status, r.error, r.created_at,
		COALESCE((SELECT m.content FROM messages m WHERE m.run_id = r.id AND m.role = 'assistant' AND m.content != ''
			ORDER BY m.id DESC LIMIT 1), '')
		FROM runs r WHERE r.thread_id = ? AND r.kind = 'alarm' AND r.id < ? AND r.status NOT IN ('pending', 'running')
		ORDER BY r.id DESC LIMIT ?`, threadID, beforeRun, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []WakeUp
	for rows.Next() {
		var w WakeUp
		if err := rows.Scan(&w.ID, &w.Status, &w.Error, &w.CreatedAt, &w.Answer); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}
