package store

import (
	"database/sql"
	"errors"
)

type Thread struct {
	ID                int64
	OwnerUserID       int64
	Title             string
	ModelID           sql.NullInt64
	Summary           string
	CompactedUntilRun int64
	Instructions      string // chat-specific custom instructions
	Note              string // the chat's note: kept up to date by the AI and the owner (state.go)
	UpdatedAt         string
	CreatedAt         string
}

type ThreadListItem struct {
	ID        int64
	Title     string
	UpdatedAt string
	Pinned    bool
	Archived  bool
	Alarm     string // "" = no alarm, AlarmOn or AlarmPaused
}

// What the chat list shows about a chat's alarm.
const (
	AlarmOn     = "on"
	AlarmPaused = "paused"
)

// CreateThread makes a chat.
func (s *Store) CreateThread(ownerID int64, modelID int64) (int64, error) {
	var mid any
	if modelID > 0 {
		mid = modelID
	}
	res, err := s.DB.Exec(`INSERT INTO threads(owner_user_id, model_id) VALUES (?, ?)`, ownerID, mid)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) ThreadByID(id int64) (*Thread, error) {
	t := &Thread{}
	err := s.DB.QueryRow(`SELECT id, owner_user_id, title, model_id, summary, compacted_until_run, instructions, note, updated_at, created_at
		FROM threads WHERE id = ?`, id).
		Scan(&t.ID, &t.OwnerUserID, &t.Title, &t.ModelID, &t.Summary, &t.CompactedUntilRun, &t.Instructions, &t.Note, &t.UpdatedAt, &t.CreatedAt)
	return t, notFound(err)
}

// ListThreadsForUser returns the owner's chats, pinned first, then by activity.
// Archived chats are included (flagged) so the sidebar can tuck them away.
func (s *Store) ListThreadsForUser(userID int64) ([]ThreadListItem, error) {
	rows, err := s.DB.Query(`SELECT t.id, t.title, t.updated_at, t.pinned, t.archived,
		COALESCE((SELECT CASE WHEN a.paused = 1 THEN 'paused' ELSE 'on' END FROM thread_alarms a WHERE a.thread_id = t.id), '')
		FROM threads t WHERE t.owner_user_id = ?
		ORDER BY t.archived, t.pinned DESC, t.updated_at DESC, t.id DESC LIMIT 300`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ThreadListItem
	for rows.Next() {
		var t ThreadListItem
		if err := rows.Scan(&t.ID, &t.Title, &t.UpdatedAt, &t.Pinned, &t.Archived, &t.Alarm); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// SetThreadFlag pins or archives a chat.
func (s *Store) SetThreadFlag(threadID int64, flag string, on bool) error {
	if flag != "pinned" && flag != "archived" {
		return errors.New("unknown flag")
	}
	_, err := s.DB.Exec(`UPDATE threads SET `+flag+` = ? WHERE id = ?`, b2i(on), threadID)
	return err
}

// ThreadFlags returns a chat's pinned/archived flags.
func (s *Store) ThreadFlags(threadID int64) (pinned, archived bool) {
	s.DB.QueryRow(`SELECT pinned, archived FROM threads WHERE id = ?`, threadID).Scan(&pinned, &archived)
	return
}

// SetThreadInstructions saves chat-specific instructions.
func (s *Store) SetThreadInstructions(id int64, text string) error {
	_, err := s.DB.Exec(`UPDATE threads SET instructions = ? WHERE id = ?`, text, id)
	return err
}

func (s *Store) UpdateThreadSettings(id int64, title string, modelID int64, instructions string) error {
	var mid any
	if modelID > 0 {
		mid = modelID
	}
	_, err := s.DB.Exec(`UPDATE threads SET title = ?, model_id = ?, instructions = ?, updated_at = ? WHERE id = ?`,
		title, mid, instructions, Now(), id)
	return err
}

func (s *Store) SetThreadTitle(id int64, title string) error {
	_, err := s.DB.Exec(`UPDATE threads SET title = ? WHERE id = ?`, title, id)
	return err
}

func (s *Store) TouchThread(id int64) error {
	_, err := s.DB.Exec(`UPDATE threads SET updated_at = ? WHERE id = ?`, Now(), id)
	return err
}

func (s *Store) DeleteThread(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM threads WHERE id = ?`, id)
	return err
}

func (s *Store) SetSummary(threadID int64, summary string, untilRun int64) error {
	_, err := s.DB.Exec(`UPDATE threads SET summary = ?, compacted_until_run = ? WHERE id = ?`, summary, untilRun, threadID)
	return err
}
