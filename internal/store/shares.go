package store

import "database/sql"

// The read-only link of a chat (thread_shares): anyone who has the address can
// read the chat up to the moment the link was last updated, without an
// account. Nobody but the owner can ever write in a chat.

// ThreadShare is the read-only link of a chat.
type ThreadShare struct {
	ThreadID  int64
	Token     string
	UntilRun  int64 // the link shows the chat up to and including this run
	ShowTools bool  // also show tool calls and what the tools answered
	CreatedAt string
	UpdatedAt string
}

const shareCols = `thread_id, token, until_run, show_tools, created_at, updated_at`

func scanShare(row *sql.Row) (*ThreadShare, error) {
	sh := &ThreadShare{}
	err := row.Scan(&sh.ThreadID, &sh.Token, &sh.UntilRun, &sh.ShowTools, &sh.CreatedAt, &sh.UpdatedAt)
	return sh, notFound(err)
}

// ShareOf returns a chat's link, or ErrNotFound when it has none.
func (s *Store) ShareOf(threadID int64) (*ThreadShare, error) {
	return scanShare(s.DB.QueryRow(`SELECT `+shareCols+` FROM thread_shares WHERE thread_id = ?`, threadID))
}

// ShareByToken finds the link someone opened.
func (s *Store) ShareByToken(token string) (*ThreadShare, error) {
	if token == "" {
		return nil, ErrNotFound
	}
	return scanShare(s.DB.QueryRow(`SELECT `+shareCols+` FROM thread_shares WHERE token = ?`, token))
}

// lastFinishedRun is the newest run of a chat that is over, whatever its outcome.
func (s *Store) lastFinishedRun(threadID int64) int64 {
	var id int64
	s.DB.QueryRow(`SELECT COALESCE(MAX(id), 0) FROM runs WHERE thread_id = ?
		AND status IN ('done', 'failed', 'cancelled', 'interrupted')`, threadID).Scan(&id)
	return id
}

// SaveShare makes the link of a chat, or brings an existing one up to date:
// the link then shows the chat as it is now. The address stays the same.
func (s *Store) SaveShare(threadID int64, showTools bool) (*ThreadShare, error) {
	until := s.lastFinishedRun(threadID)
	res, err := s.DB.Exec(`INSERT INTO thread_shares(thread_id, token, until_run, show_tools)
		SELECT id, ?, ?, ? FROM threads WHERE id = ?
		ON CONFLICT(thread_id) DO UPDATE SET until_run = excluded.until_run, show_tools = excluded.show_tools, updated_at = ?`,
		randomToken()[:32], until, b2i(showTools), threadID, Now())
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, ErrNotFound
	}
	return s.ShareOf(threadID)
}

// DeleteShare stops a link from working.
func (s *Store) DeleteShare(threadID int64) error {
	_, err := s.DB.Exec(`DELETE FROM thread_shares WHERE thread_id = ?`, threadID)
	return err
}

// SharedMessages returns what a link shows: the chat up to the run it was
// last updated at, newest messages last, at most limit of them.
func (s *Store) SharedMessages(sh *ThreadShare, limit int) ([]Message, error) {
	where := ` WHERE m.thread_id = ? AND m.run_id <= ?`
	if !sh.ShowTools {
		where += ` AND m.role IN ('user', 'assistant')`
	}
	rows, err := s.DB.Query(`SELECT * FROM (`+msgSelect+where+` ORDER BY m.run_id DESC, m.id DESC LIMIT ?)
		ORDER BY run_id, id`, sh.ThreadID, sh.UntilRun, limit)
	if err != nil {
		return nil, err
	}
	return scanMessages(rows)
}

// SharedAttachment reports whether a file belongs to a message the link shows.
func (s *Store) SharedAttachment(sh *ThreadShare, attachmentID int64) bool {
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM attachments a JOIN messages m ON m.id = a.message_id
		WHERE a.id = ? AND m.thread_id = ? AND m.run_id <= ?`, attachmentID, sh.ThreadID, sh.UntilRun).Scan(&n)
	return n > 0
}
