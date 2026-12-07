package store

import (
	"context"
	"errors"
	"time"
)

// Housekeeping: rows that would otherwise grow for ever. The hourly clean-up
// calls these with the limits from Server → Settings; 0 always means "keep".

// PruneUsage deletes usage rows older than keepDays. Quotas only look at the
// current day or month, so they are not affected; the "all time" usage report
// then starts at the oldest row kept.
func (s *Store) PruneUsage(keepDays int) (int64, error) {
	if keepDays <= 0 {
		return 0, nil
	}
	res, err := s.DB.Exec(`DELETE FROM usage_log WHERE created_at < ?`, FormatTime(time.Now().AddDate(0, 0, -keepDays)))
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// PruneAlarmRuns keeps the newest keep finished alarm wake-ups of every chat
// and deletes the older ones with their messages. A wake-up starts fresh and
// what it must carry over lives in the chat's note, tasks and memory, so
// nothing it needs is lost. Turns a person sent are never touched.
func (s *Store) PruneAlarmRuns(keep int) (int64, error) {
	if keep <= 0 {
		return 0, nil
	}
	res, err := s.DB.Exec(`DELETE FROM runs
		WHERE kind = 'alarm'
		  AND status NOT IN ('pending', 'running')
		  AND id NOT IN (SELECT r2.id FROM runs r2 WHERE r2.thread_id = runs.thread_id AND r2.kind = 'alarm'
		                     AND r2.status NOT IN ('pending', 'running') ORDER BY r2.id DESC LIMIT ?)`, keep)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// Optimize lets SQLite refresh the statistics its query planner uses and
// folds the write-ahead log back into the database file, so neither drifts
// over months of running.
func (s *Store) Optimize() error {
	if _, err := s.DB.Exec(`PRAGMA optimize`); err != nil {
		return err
	}
	_, err := s.DB.Exec(`PRAGMA wal_checkpoint(TRUNCATE)`)
	return err
}

// Ping reports whether the database answers (the health check).
func (s *Store) Ping(ctx context.Context) error {
	var one int
	return s.DB.QueryRowContext(ctx, `SELECT 1`).Scan(&one)
}

// ErrOwnerExists is returned when an account is made while there already is one.
var ErrOwnerExists = errors.New("this Knitnox already has its account")

// CreateOwner makes the one account of this Knitnox. It only works while
// there is none: the check is part of the same statement, so two browsers
// setting up at the same moment cannot both get an account.
func (s *Store) CreateOwner(username, passwordHash string) (int64, error) {
	res, err := s.DB.Exec(`INSERT INTO users(username, password_hash, role)
		SELECT ?, ?, 'admin' WHERE NOT EXISTS (SELECT 1 FROM users)`, username, passwordHash)
	if err != nil {
		return 0, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return 0, ErrOwnerExists
	}
	return res.LastInsertId()
}
