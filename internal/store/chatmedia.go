package store

import "errors"

// KindAudio is an answer read aloud by a voice model.
const KindAudio = "audio"

func (a *Attachment) IsAudio() bool { return a.Kind == KindAudio }

// AllowedAudioTypes maps the recording types kept to file extensions.
var AllowedAudioTypes = map[string]string{
	"audio/mpeg": ".mp3", "audio/mp3": ".mp3", "audio/wav": ".wav", "audio/x-wav": ".wav", "audio/wave": ".wav",
	"audio/ogg": ".ogg", "audio/opus": ".opus", "audio/aac": ".aac", "audio/flac": ".flac", "audio/mp4": ".m4a",
}

// AddMadeAttachment links a file an AI model made (already written with
// SaveUpload) to a message. Such a file counts toward the daily limit for
// pictures and recordings. (made = 2; 1 is on old rows, from a time when a
// file made with a personal API key did not count.)
func (s *Store) AddMadeAttachment(threadID, messageID, userID int64, a NewAttachment) (int64, error) {
	res, err := s.DB.Exec(`INSERT INTO attachments(thread_id, message_id, user_id, file_name, orig_name, mime, size, kind, text, made)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, '', 2)`, threadID, messageID, userID, a.FileName, a.OrigName, a.Mime, a.Size, a.Kind)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// MadeMediaSince counts the pictures and recordings made in chats since a time.
func (s *Store) MadeMediaSince(userID int64, since string) int {
	var n int
	s.DB.QueryRow(`SELECT COUNT(*) FROM attachments WHERE user_id = ? AND made = 2 AND created_at >= ?`, userID, since).Scan(&n)
	return n
}

// MediaModel returns the model that makes pictures (ModelImage) or reads
// aloud (ModelVoice), with its provider: the first enabled model of that kind
// in the order of Server → Providers (provider name, then model name).
// nil, nil, nil = there is none.
func (s *Store) MediaModel(kind string) (*Model, *Provider, error) {
	opts, err := s.KindModelOptions(kind)
	if err != nil || len(opts) == 0 {
		return nil, nil, err
	}
	m, err := s.ModelByID(opts[0].ModelID)
	if err != nil {
		return nil, nil, err
	}
	p, err := s.ProviderByID(m.ProviderID)
	if err != nil {
		return nil, nil, err
	}
	return m, p, nil
}

// MessageAudio returns the recording of a message, if one was made.
func (s *Store) MessageAudio(messageID int64) (*Attachment, error) {
	a, err := scanAttachment(s.DB.QueryRow(`SELECT `+attCols+` FROM attachments WHERE message_id = ? AND kind = ? ORDER BY id LIMIT 1`, messageID, KindAudio))
	return a, notFound(err)
}

// ThreadMessage returns one message of a thread.
func (s *Store) ThreadMessage(threadID, messageID int64) (*Message, error) {
	rows, err := s.DB.Query(msgSelect+` WHERE m.id = ? AND m.thread_id = ?`, messageID, threadID)
	if err != nil {
		return nil, err
	}
	msgs, err := scanMessages(rows)
	if err != nil {
		return nil, err
	}
	if len(msgs) == 0 {
		return nil, ErrNotFound
	}
	return &msgs[0], nil
}

// ErrNoMediaModel is returned when no model of the needed kind is set up.
var ErrNoMediaModel = errors.New("no model is set up for this")
