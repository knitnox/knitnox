package store

import (
	"database/sql"
	"encoding/binary"
	"errors"
	"math"
	"strings"
)

// Memory. A memory is one short fact. It can be "about" things (entities:
// people, places, projects) and can state connections between them (relations:
// Sam -works at-> Acme Bakery). Every row belongs to one chat (MemOwner), and
// every query here filters by it. A chat may also read, never change, the
// memory of the other chats (AllChats).

// Limits applied wherever a memory is created or edited.
const (
	MemoryMaxLen       = 2000 // characters of one memory
	MemoryMaxAbout     = 12   // things one memory can be about
	MemoryMaxRelations = 12   // connections one memory can state
	memoryNameMax      = 80
	memoryPredicateMax = 60
)

// Who saved a memory.
const (
	MemoryFromUser = "user"
	MemoryFromAI   = "ai"
)

// ErrEmptyMemory is returned when a memory has no text.
var ErrEmptyMemory = errors.New("a memory needs some text")

// MemOwner says whose memory is meant. Every chat has one of its own: its rows
// carry the chat's id in thread_id and the id of the chat's owner in user_id.
// ThreadID 0 means "every chat": that is only for reading, and nothing can be
// saved to it.
type MemOwner struct {
	UserID   int64
	ThreadID int64
}

// ThreadMemory is the memory of one chat.
func ThreadMemory(t *Thread) MemOwner { return MemOwner{UserID: t.OwnerUserID, ThreadID: t.ID} }

// AllChats is the memory of all chats together, for reading.
func AllChats(userID int64) MemOwner { return MemOwner{UserID: userID} }

// Wide reports whether o spans several chats (see AllChats).
func (o MemOwner) Wide() bool { return o.ThreadID == 0 }

// cond is the SQL that limits rows to o; a is the table alias with its dot
// ("m.") or "". It always takes two arguments: o.UserID and o.arg().
func (o MemOwner) cond(a string) string {
	if o.Wide() {
		return a + `user_id = ? AND ` + a + `thread_id IN (SELECT id FROM threads WHERE owner_user_id = ?)`
	}
	return a + `user_id = ? AND ` + a + `thread_id = ?`
}

func (o MemOwner) arg() int64 {
	if o.Wide() {
		return o.UserID
	}
	return o.ThreadID
}

// ErrReadOnlyMemory is returned when something is saved to several chats at once.
var ErrReadOnlyMemory = errors.New("a memory is saved to one chat")

// Owner is the memory this row belongs to.
func (m *Memory) Owner() MemOwner { return MemOwner{UserID: m.UserID, ThreadID: m.ThreadID} }

// Memory is one remembered fact with the things it is about.
type Memory struct {
	ID             int64
	UserID         int64
	ThreadID       int64 // the chat whose memory this is
	ThreadTitle    string
	Content        string
	Source         string // user | ai
	SourceThreadID int64  // chat it was saved in (0 = none, or the chat is gone)
	SourceTitle    string
	Indexed        bool // has a vector for smart search
	CreatedAt      string
	UpdatedAt      string
	Entities       []MemoryEntity
	Relations      []MemoryRelation
	Snippet        string // search results only: plain text with [[ ]] around matches
}

// MemoryEntity is a thing memories talk about.
type MemoryEntity struct {
	ID       int64
	ThreadID int64 // the chat whose memory it is in
	Name     string
	Memories int // memories about it
	Links    int // connections to other things
}

// MemoryRelation is one connection: Subject -Predicate-> Object.
type MemoryRelation struct {
	ID        int64
	MemoryID  int64
	SubjectID int64
	Subject   string
	Predicate string
	ObjectID  int64
	Object    string
}

// RelationInput is a connection as typed by a person or sent by the AI.
type RelationInput struct {
	Subject   string `json:"subject"`
	Predicate string `json:"relation"`
	Object    string `json:"object"`
}

// MemoryInput is what is needed to create or replace a memory.
type MemoryInput struct {
	Content   string
	About     []string
	Relations []RelationInput
	Source    string // MemoryFromUser (default) or MemoryFromAI; ignored on update
	ThreadID  int64  // chat it was saved in; ignored on update
}

func cleanName(s string) string {
	return clip(strings.Join(strings.Fields(s), " "), memoryNameMax)
}

// cleanPredicate turns "WORKS_AT" and " works  at " into "works at".
func cleanPredicate(s string) string {
	s = strings.ToLower(strings.ReplaceAll(s, "_", " "))
	return clip(strings.Join(strings.Fields(s), " "), memoryPredicateMax)
}

func (in *MemoryInput) normalize() {
	in.Content = clip(strings.TrimSpace(in.Content), MemoryMaxLen)
	seen := map[string]bool{}
	var about []string
	for _, a := range in.About {
		a = cleanName(a)
		if k := strings.ToLower(a); a != "" && !seen[k] && len(about) < MemoryMaxAbout {
			seen[k] = true
			about = append(about, a)
		}
	}
	in.About = about
	seenRel := map[string]bool{}
	var rels []RelationInput
	for _, r := range in.Relations {
		r = RelationInput{cleanName(r.Subject), cleanPredicate(r.Predicate), cleanName(r.Object)}
		if r.Subject == "" || r.Predicate == "" || r.Object == "" || strings.EqualFold(r.Subject, r.Object) {
			continue
		}
		k := strings.ToLower(r.Subject + "\x00" + r.Predicate + "\x00" + r.Object)
		if !seenRel[k] && len(rels) < MemoryMaxRelations {
			seenRel[k] = true
			rels = append(rels, r)
		}
	}
	in.Relations = rels
}

// entityID returns the id of the user's entity with this name, creating it if needed.
func entityID(tx *sql.Tx, o MemOwner, name string) (int64, error) {
	key := strings.ToLower(name)
	if _, err := tx.Exec(`INSERT INTO memory_entities(user_id, thread_id, name, name_key) VALUES (?, ?, ?, ?)
		ON CONFLICT(user_id, thread_id, name_key) DO NOTHING`, o.UserID, o.ThreadID, name, key); err != nil {
		return 0, err
	}
	var id int64
	err := tx.QueryRow(`SELECT id FROM memory_entities WHERE `+o.cond("")+` AND name_key = ?`, o.UserID, o.arg(), key).Scan(&id)
	return id, err
}

// linkMemory replaces what a memory is about and the connections it states,
// refreshes its search row and drops things no memory mentions any more.
func linkMemory(tx *sql.Tx, o MemOwner, memoryID int64, in MemoryInput) error {
	if _, err := tx.Exec(`DELETE FROM memory_relations WHERE memory_id = ?`, memoryID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM memory_mentions WHERE memory_id = ?`, memoryID); err != nil {
		return err
	}
	ids := map[string]int64{}
	resolve := func(name string) (int64, error) {
		k := strings.ToLower(name)
		if id, ok := ids[k]; ok {
			return id, nil
		}
		id, err := entityID(tx, o, name)
		if err != nil {
			return 0, err
		}
		ids[k] = id
		if _, err := tx.Exec(`INSERT OR IGNORE INTO memory_mentions(memory_id, entity_id) VALUES (?, ?)`, memoryID, id); err != nil {
			return 0, err
		}
		return id, nil
	}
	for _, name := range in.About {
		if _, err := resolve(name); err != nil {
			return err
		}
	}
	for _, r := range in.Relations {
		sid, err := resolve(r.Subject)
		if err != nil {
			return err
		}
		oid, err := resolve(r.Object)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO memory_relations(user_id, thread_id, memory_id, subject_id, predicate, object_id)
			VALUES (?, ?, ?, ?, ?, ?)`, o.UserID, o.ThreadID, memoryID, sid, r.Predicate, oid); err != nil {
			return err
		}
	}
	if err := refreshMemoryFTS(tx, memoryID); err != nil {
		return err
	}
	return dropOrphanEntities(tx, o)
}

func dropOrphanEntities(tx *sql.Tx, o MemOwner) error {
	_, err := tx.Exec(`DELETE FROM memory_entities WHERE `+o.cond("")+`
		AND id NOT IN (SELECT entity_id FROM memory_mentions)`, o.UserID, o.arg())
	return err
}

// refreshMemoryFTS rewrites the word-search row of one memory.
func refreshMemoryFTS(tx *sql.Tx, memoryID int64) error {
	var content, about string
	if err := tx.QueryRow(`SELECT m.content, COALESCE((SELECT group_concat(e.name, ' · ') FROM memory_mentions mm
		JOIN memory_entities e ON e.id = mm.entity_id WHERE mm.memory_id = m.id), '')
		FROM memories m WHERE m.id = ?`, memoryID).Scan(&content, &about); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM memories_fts WHERE rowid = ?`, memoryID); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO memories_fts(rowid, content, about) VALUES (?, ?, ?)`, memoryID, content, about)
	return err
}

// CreateMemory saves a new memory in o.
func (s *Store) CreateMemory(o MemOwner, in MemoryInput) (int64, error) {
	in.normalize()
	if in.Content == "" {
		return 0, ErrEmptyMemory
	}
	if o.Wide() {
		return 0, ErrReadOnlyMemory
	}
	source := MemoryFromUser
	if in.Source == MemoryFromAI {
		source = MemoryFromAI
	}
	var thread any
	if in.ThreadID > 0 {
		thread = in.ThreadID
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`INSERT INTO memories(user_id, thread_id, content, source, source_thread_id) VALUES (?, ?, ?, ?, ?)`,
		o.UserID, o.ThreadID, in.Content, source, thread)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	if err := linkMemory(tx, o, id, in); err != nil {
		return 0, err
	}
	return id, tx.Commit()
}

// UpdateMemory replaces the text, the things and the connections of a memory.
// When the text changes its vector is dropped, so it gets indexed again.
func (s *Store) UpdateMemory(o MemOwner, id int64, in MemoryInput) error {
	in.normalize()
	if in.Content == "" {
		return ErrEmptyMemory
	}
	if o.Wide() {
		return ErrReadOnlyMemory
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var old string
	if err := tx.QueryRow(`SELECT content FROM memories WHERE id = ? AND `+o.cond(""), id, o.UserID, o.arg()).Scan(&old); err != nil {
		return notFound(err)
	}
	if old != in.Content {
		if _, err := tx.Exec(`UPDATE memories SET content = ?, embedding = NULL, embed_key = '', updated_at = ? WHERE id = ?`,
			in.Content, Now(), id); err != nil {
			return err
		}
	} else if _, err := tx.Exec(`UPDATE memories SET updated_at = ? WHERE id = ?`, Now(), id); err != nil {
		return err
	}
	if err := linkMemory(tx, o, id, in); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) DeleteMemory(o MemOwner, id int64) error {
	if o.Wide() {
		return ErrReadOnlyMemory
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.Exec(`DELETE FROM memories WHERE id = ? AND `+o.cond(""), id, o.UserID, o.arg())
	if err := affected(res, err); err != nil {
		return err
	}
	if err := dropOrphanEntities(tx, o); err != nil {
		return err
	}
	return tx.Commit()
}

// DeleteAllMemories wipes the whole memory of one chat.
func (s *Store) DeleteAllMemories(o MemOwner) error {
	if o.Wide() {
		return ErrReadOnlyMemory
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM memories WHERE `+o.cond(""), o.UserID, o.arg()); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM memory_entities WHERE `+o.cond(""), o.UserID, o.arg()); err != nil {
		return err
	}
	return tx.Commit()
}

// affected turns "no row changed" into ErrNotFound.
func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

const memoryCols = `m.id, m.user_id, m.thread_id, COALESCE(ot.title, ''), m.content, m.source, COALESCE(m.source_thread_id, 0), COALESCE(t.title, ''),
	m.embedding IS NOT NULL, m.created_at, m.updated_at`
const memoryFrom = ` FROM memories m LEFT JOIN threads ot ON ot.id = m.thread_id LEFT JOIN threads t ON t.id = m.source_thread_id `

func scanMemories(rows *sql.Rows) ([]Memory, error) {
	defer rows.Close()
	var out []Memory
	for rows.Next() {
		var m Memory
		if err := rows.Scan(&m.ID, &m.UserID, &m.ThreadID, &m.ThreadTitle, &m.Content, &m.Source, &m.SourceThreadID, &m.SourceTitle,
			&m.Indexed, &m.CreatedAt, &m.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// placeholders returns "?, ?, ?" and the ids as arguments.
func placeholders(ids []int64) (string, []any) {
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	return strings.TrimSuffix(strings.Repeat("?, ", len(ids)), ", "), args
}

// attachLinks fills Entities and Relations of each memory with two queries.
func (s *Store) attachLinks(mems []Memory) error {
	if len(mems) == 0 {
		return nil
	}
	at := map[int64]int{}
	ids := make([]int64, len(mems))
	for i, m := range mems {
		at[m.ID], ids[i] = i, m.ID
	}
	in, args := placeholders(ids)
	rows, err := s.DB.Query(`SELECT mm.memory_id, e.id, e.name FROM memory_mentions mm
		JOIN memory_entities e ON e.id = mm.entity_id WHERE mm.memory_id IN (`+in+`) ORDER BY e.name`, args...)
	if err != nil {
		return err
	}
	for rows.Next() {
		var mid int64
		var e MemoryEntity
		if err := rows.Scan(&mid, &e.ID, &e.Name); err != nil {
			rows.Close()
			return err
		}
		mems[at[mid]].Entities = append(mems[at[mid]].Entities, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	rels, err := s.queryRelations(`r.memory_id IN (`+in+`) ORDER BY r.id`, args...)
	if err != nil {
		return err
	}
	for _, r := range rels {
		mems[at[r.MemoryID]].Relations = append(mems[at[r.MemoryID]].Relations, r)
	}
	return nil
}

func (s *Store) queryRelations(where string, args ...any) ([]MemoryRelation, error) {
	rows, err := s.DB.Query(`SELECT r.id, r.memory_id, r.subject_id, su.name, r.predicate, r.object_id, ob.name
		FROM memory_relations r JOIN memory_entities su ON su.id = r.subject_id
		JOIN memory_entities ob ON ob.id = r.object_id WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MemoryRelation
	for rows.Next() {
		var r MemoryRelation
		if err := rows.Scan(&r.ID, &r.MemoryID, &r.SubjectID, &r.Subject, &r.Predicate, &r.ObjectID, &r.Object); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) listMemories(where string, args ...any) ([]Memory, error) {
	rows, err := s.DB.Query(`SELECT `+memoryCols+memoryFrom+`WHERE `+where, args...)
	if err != nil {
		return nil, err
	}
	mems, err := scanMemories(rows)
	if err != nil {
		return nil, err
	}
	return mems, s.attachLinks(mems)
}

// MemoryByID returns one of the user's memories with its links.
func (s *Store) MemoryByID(o MemOwner, id int64) (*Memory, error) {
	mems, err := s.listMemories(`m.id = ? AND `+o.cond("m."), id, o.UserID, o.arg())
	if err != nil {
		return nil, err
	}
	if len(mems) == 0 {
		return nil, ErrNotFound
	}
	return &mems[0], nil
}

// ListMemories returns a page of memories, newest first. filter is "" (all),
// "ai" or "user"; before > 0 continues after that id.
func (s *Store) ListMemories(o MemOwner, filter string, before int64, limit int) ([]Memory, error) {
	where, args := o.cond("m."), []any{o.UserID, o.arg()}
	switch filter {
	case MemoryFromAI, MemoryFromUser:
		where += ` AND m.source = ?`
		args = append(args, filter)
	}
	if before > 0 {
		where += ` AND m.id < ?`
		args = append(args, before)
	}
	return s.listMemories(where+` ORDER BY m.id DESC LIMIT ?`, append(args, limit)...)
}

// MemoriesByIDs returns the user's memories with these ids, in the given order.
func (s *Store) MemoriesByIDs(o MemOwner, ids []int64) ([]Memory, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	in, args := placeholders(ids)
	mems, err := s.listMemories(o.cond("m.")+` AND m.id IN (`+in+`)`, append([]any{o.UserID, o.arg()}, args...)...)
	if err != nil {
		return nil, err
	}
	byID := map[int64]Memory{}
	for _, m := range mems {
		byID[m.ID] = m
	}
	out := make([]Memory, 0, len(ids))
	for _, id := range ids {
		if m, ok := byID[id]; ok {
			out = append(out, m)
		}
	}
	return out, nil
}

// MemoryIDByContent returns the id of a memory with exactly this text
// (ignoring letter case), or 0. It stops the AI saving the same fact twice.
func (s *Store) MemoryIDByContent(o MemOwner, content string) int64 {
	var id int64
	s.DB.QueryRow(`SELECT id FROM memories WHERE `+o.cond("")+` AND lower(content) = lower(?) LIMIT 1`,
		o.UserID, o.arg(), clip(strings.TrimSpace(content), MemoryMaxLen)).Scan(&id)
	return id
}

// MemoryStats are the numbers shown at the top of a chat's memory page.
type MemoryStats struct {
	Memories, Entities, Relations int
	Indexed                       int // memories with a vector from the current embedding model
}

func (s *Store) MemoryStats(o MemOwner, embedKey string) MemoryStats {
	var st MemoryStats
	s.DB.QueryRow(`SELECT COUNT(*),
		COALESCE(SUM(embedding IS NOT NULL AND embed_key = ? AND ? != ''), 0)
		FROM memories WHERE `+o.cond(""), embedKey, embedKey, o.UserID, o.arg()).Scan(&st.Memories, &st.Indexed)
	s.DB.QueryRow(`SELECT COUNT(*) FROM memory_entities WHERE `+o.cond(""), o.UserID, o.arg()).Scan(&st.Entities)
	s.DB.QueryRow(`SELECT COUNT(*) FROM memory_relations WHERE `+o.cond(""), o.UserID, o.arg()).Scan(&st.Relations)
	return st
}

// ---- word search ----

// Words too common to help find a memory.
var memoryStopWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`a an and are as at be by did do does for from had has have how i in is it me my of on or
		that the their they this to was we were what when where which who whom whose why will with you your about`) {
		memoryStopWords[w] = true
	}
}

// ftsAny turns free text into an FTS5 query matching any of its words (as
// prefixes). Ranking then puts memories with more of the words first.
func ftsAny(q string) string {
	var terms, all []string
	for _, w := range strings.Fields(q) {
		w = strings.Trim(strings.ReplaceAll(w, `"`, ""), `.,;:!?()[]{}'`)
		if w == "" {
			continue
		}
		term := `"` + w + `"*`
		all = append(all, term)
		if !memoryStopWords[strings.ToLower(w)] {
			terms = append(terms, term)
		}
	}
	if len(terms) == 0 {
		terms = all
	}
	return strings.Join(terms, " OR ")
}

// MemoryHit is one word-search result, best first.
type MemoryHit struct {
	ID      int64
	Snippet string // plain text with [[ ]] around matches
}

// SearchMemoryText finds the user's memories containing any word of q, in the
// text or in the names of the things it is about.
func (s *Store) SearchMemoryText(o MemOwner, q string, limit int) ([]MemoryHit, error) {
	fq := ftsAny(q)
	if fq == "" {
		return nil, nil
	}
	rows, err := s.DB.Query(`SELECT m.id, snippet(memories_fts, 0, '[[', ']]', '…', 28)
		FROM memories_fts JOIN memories m ON m.id = memories_fts.rowid
		WHERE memories_fts MATCH ? AND `+o.cond("m.")+`
		ORDER BY bm25(memories_fts), m.id DESC LIMIT ?`, fq, o.UserID, o.arg(), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MemoryHit
	for rows.Next() {
		var h MemoryHit
		if err := rows.Scan(&h.ID, &h.Snippet); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// ---- vectors (smart search) ----

// MemoryVector is one memory's embedding.
type MemoryVector struct {
	ID  int64
	Vec []float32
}

// EncodeVector stores float32s as little-endian bytes.
func EncodeVector(v []float32) []byte {
	b := make([]byte, 4*len(v))
	for i, f := range v {
		binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(f))
	}
	return b
}

func DecodeVector(b []byte) []float32 {
	v := make([]float32, len(b)/4)
	for i := range v {
		v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
	}
	return v
}

// MemoryVectors loads every vector of the user made by the model embedKey.
func (s *Store) MemoryVectors(o MemOwner, embedKey string) ([]MemoryVector, error) {
	rows, err := s.DB.Query(`SELECT id, embedding FROM memories
		WHERE `+o.cond("")+` AND embed_key = ? AND embedding IS NOT NULL`, o.UserID, o.arg(), embedKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MemoryVector
	for rows.Next() {
		var id int64
		var b []byte
		if err := rows.Scan(&id, &b); err != nil {
			return nil, err
		}
		out = append(out, MemoryVector{id, DecodeVector(b)})
	}
	return out, rows.Err()
}

// MemoriesToEmbed returns memories after afterID that have no vector from embedKey yet.
func (s *Store) MemoriesToEmbed(o MemOwner, embedKey string, afterID int64, limit int) ([]Memory, error) {
	rows, err := s.DB.Query(`SELECT id, content FROM memories
		WHERE `+o.cond("")+` AND id > ? AND (embedding IS NULL OR embed_key != ?) ORDER BY id LIMIT ?`, o.UserID, o.arg(), afterID, embedKey, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Memory
	for rows.Next() {
		var m Memory
		if err := rows.Scan(&m.ID, &m.Content); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// SetMemoryEmbedding stores a vector, unless the text changed while it was made.
func (s *Store) SetMemoryEmbedding(o MemOwner, id int64, content, embedKey string, vec []float32) error {
	_, err := s.DB.Exec(`UPDATE memories SET embedding = ?, embed_key = ? WHERE id = ? AND `+o.cond("")+` AND content = ?`,
		EncodeVector(vec), embedKey, id, o.UserID, o.arg(), content)
	return err
}

// ---- things and connections ----

const entityCols = `e.id, e.thread_id, e.name,
	(SELECT COUNT(*) FROM memory_mentions mm WHERE mm.entity_id = e.id),
	(SELECT COUNT(*) FROM memory_relations r WHERE r.subject_id = e.id OR r.object_id = e.id)`

func scanEntities(rows *sql.Rows) ([]MemoryEntity, error) {
	defer rows.Close()
	var out []MemoryEntity
	for rows.Next() {
		var e MemoryEntity
		if err := rows.Scan(&e.ID, &e.ThreadID, &e.Name, &e.Memories, &e.Links); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// ListEntities returns the user's things, the most connected first. q filters by name.
func (s *Store) ListEntities(o MemOwner, q string, limit int) ([]MemoryEntity, error) {
	where, args := o.cond("e."), []any{o.UserID, o.arg()}
	if q = strings.ToLower(strings.TrimSpace(q)); q != "" {
		where += ` AND e.name_key LIKE ? ESCAPE '\'`
		args = append(args, "%"+likeEscaper.Replace(q)+"%")
	}
	rows, err := s.DB.Query(`SELECT `+entityCols+` FROM memory_entities e WHERE `+where+`
		ORDER BY 5 DESC, 4 DESC, e.name LIMIT ?`, append(args, limit)...)
	if err != nil {
		return nil, err
	}
	return scanEntities(rows)
}

func (s *Store) EntityByID(o MemOwner, id int64) (*MemoryEntity, error) {
	rows, err := s.DB.Query(`SELECT `+entityCols+` FROM memory_entities e WHERE e.id = ? AND `+o.cond("e."), id, o.UserID, o.arg())
	if err != nil {
		return nil, err
	}
	list, err := scanEntities(rows)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, ErrNotFound
	}
	return &list[0], nil
}

// EntityByName finds a thing by its exact name (any letter case) or, failing
// that, the best-known thing whose name contains the text.
func (s *Store) EntityByName(o MemOwner, name string) (*MemoryEntity, error) {
	name = cleanName(name)
	if name == "" {
		return nil, ErrNotFound
	}
	var id int64
	err := s.DB.QueryRow(`SELECT id FROM memory_entities WHERE `+o.cond("")+` AND name_key = ?`, o.UserID, o.arg(), strings.ToLower(name)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		list, lerr := s.ListEntities(o, name, 1)
		if lerr != nil {
			return nil, lerr
		}
		if len(list) == 0 {
			return nil, ErrNotFound
		}
		return &list[0], nil
	}
	if err != nil {
		return nil, err
	}
	return s.EntityByID(o, id)
}

// EntitiesNamed returns every thing in o that goes by this name. In one chat
// that is one thing; across a person's chats (AllChats) it is the thing of
// that name in each chat that has one. The name is matched like EntityByName.
func (s *Store) EntitiesNamed(o MemOwner, name string) ([]MemoryEntity, error) {
	first, err := s.EntityByName(o, name)
	if err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(`SELECT `+entityCols+` FROM memory_entities e WHERE `+o.cond("e.")+` AND e.name_key = ? ORDER BY e.id`,
		o.UserID, o.arg(), strings.ToLower(first.Name))
	if err != nil {
		return nil, err
	}
	return scanEntities(rows)
}

// EntityRelations returns a page of the connections of one thing (or of the
// same thing in several chats: ids) and how many there are.
func (s *Store) EntityRelations(o MemOwner, ids []int64, limit, offset int) ([]MemoryRelation, int, error) {
	if len(ids) == 0 {
		return nil, 0, nil
	}
	in, idArgs := placeholders(ids)
	args := append(append([]any{o.UserID, o.arg()}, idArgs...), idArgs...)
	var total int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM memory_relations WHERE `+o.cond("")+` AND (subject_id IN (`+in+`) OR object_id IN (`+in+`))`,
		args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rels, err := s.queryRelations(o.cond("r.")+` AND (r.subject_id IN (`+in+`) OR r.object_id IN (`+in+`)) ORDER BY r.id DESC LIMIT ? OFFSET ?`,
		append(args, limit, max(offset, 0))...)
	return rels, total, err
}

// EntityMemories returns the newest memories about a thing (ids as in
// EntityRelations) and how many there are.
func (s *Store) EntityMemories(o MemOwner, ids []int64, limit int) ([]Memory, int, error) {
	if len(ids) == 0 {
		return nil, 0, nil
	}
	in, idArgs := placeholders(ids)
	args := append([]any{o.UserID, o.arg()}, idArgs...)
	var total int
	if err := s.DB.QueryRow(`SELECT COUNT(DISTINCT m.id) FROM memory_mentions mm JOIN memories m ON m.id = mm.memory_id
		WHERE `+o.cond("m.")+` AND mm.entity_id IN (`+in+`)`, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	mems, err := s.listMemories(o.cond("m.")+` AND m.id IN (SELECT memory_id FROM memory_mentions WHERE entity_id IN (`+in+`))
		ORDER BY m.id DESC LIMIT ?`, append(args, limit)...)
	return mems, total, err
}

// RenameEntity renames a thing. If another thing already has the new name the
// two are merged, which is how duplicates ("Sam", "Sam B.") are cleaned up.
// It returns the id that holds the name afterwards.
func (s *Store) RenameEntity(o MemOwner, id int64, name string) (int64, error) {
	name = cleanName(name)
	if name == "" {
		return 0, errors.New("a name is required")
	}
	key := strings.ToLower(name)
	tx, err := s.DB.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var n int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM memory_entities WHERE id = ? AND `+o.cond(""), id, o.UserID, o.arg()).Scan(&n); err != nil || n == 0 {
		return 0, ErrNotFound
	}
	var other int64
	err = tx.QueryRow(`SELECT id FROM memory_entities WHERE `+o.cond("")+` AND name_key = ? AND id != ?`, o.UserID, o.arg(), key, id).Scan(&other)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	keep := id
	if other > 0 { // merge id into other
		keep = other
		steps := []struct {
			q    string
			args []any
		}{
			{`INSERT OR IGNORE INTO memory_mentions(memory_id, entity_id) SELECT memory_id, ? FROM memory_mentions WHERE entity_id = ?`, []any{other, id}},
			{`UPDATE memory_relations SET subject_id = ? WHERE subject_id = ?`, []any{other, id}},
			{`UPDATE memory_relations SET object_id = ? WHERE object_id = ?`, []any{other, id}},
			{`DELETE FROM memory_relations WHERE subject_id = object_id AND subject_id = ?`, []any{other}},
			{`DELETE FROM memory_entities WHERE id = ?`, []any{id}}, // its remaining mentions go with it
		}
		for _, st := range steps {
			if _, err := tx.Exec(st.q, st.args...); err != nil {
				return 0, err
			}
		}
	} else if _, err := tx.Exec(`UPDATE memory_entities SET name = ?, name_key = ? WHERE id = ?`, name, key, id); err != nil {
		return 0, err
	}
	// The names are part of the word search; refresh the memories about it.
	rows, err := tx.Query(`SELECT memory_id FROM memory_mentions WHERE entity_id = ?`, keep)
	if err != nil {
		return 0, err
	}
	var mids []int64
	for rows.Next() {
		var mid int64
		if err := rows.Scan(&mid); err != nil {
			rows.Close()
			return 0, err
		}
		mids = append(mids, mid)
	}
	rows.Close()
	for _, mid := range mids {
		if err := refreshMemoryFTS(tx, mid); err != nil {
			return 0, err
		}
	}
	return keep, tx.Commit()
}

// MemoryGraph is a small part of the user's things and connections, sized for
// a screen (or for an AI's context), never the whole graph.
type MemoryGraph struct {
	Nodes []MemoryEntity
	Edges []MemoryRelation
	More  bool // there is more than was returned
}

// MemoryGraphAround returns the picture drawn on the Memory page. With
// focus == 0 it is the most connected things and the links between them;
// otherwise it is one thing and its direct neighbours. limit caps the nodes.
func (s *Store) MemoryGraphAround(o MemOwner, focus int64, limit int) (*MemoryGraph, error) {
	g := &MemoryGraph{}
	if focus == 0 {
		nodes, err := s.ListEntities(o, "", limit+1)
		if err != nil {
			return nil, err
		}
		if len(nodes) > limit {
			nodes, g.More = nodes[:limit], true
		}
		g.Nodes = nodes
		if len(nodes) == 0 {
			return g, nil
		}
		ids := make([]int64, len(nodes))
		for i, n := range nodes {
			ids[i] = n.ID
		}
		in, args := placeholders(ids)
		all := append(append([]any{o.UserID, o.arg()}, args...), args...)
		g.Edges, err = s.queryRelations(o.cond("r.")+` AND r.subject_id IN (`+in+`) AND r.object_id IN (`+in+`)
			GROUP BY r.subject_id, r.predicate, r.object_id ORDER BY r.id DESC LIMIT 400`, all...)
		return g, err
	}
	center, err := s.EntityByID(o, focus)
	if err != nil {
		return nil, err
	}
	edges, err := s.queryRelations(o.cond("r.")+` AND (r.subject_id = ? OR r.object_id = ?)
		GROUP BY r.subject_id, r.predicate, r.object_id ORDER BY r.id DESC LIMIT ?`, o.UserID, o.arg(), focus, focus, limit+1)
	if err != nil {
		return nil, err
	}
	if len(edges) > limit {
		edges, g.More = edges[:limit], true
	}
	g.Edges = edges
	g.Nodes = []MemoryEntity{*center}
	seen := map[int64]bool{focus: true}
	var ids []int64
	for _, e := range edges {
		for _, id := range []int64{e.SubjectID, e.ObjectID} {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	if len(ids) > 0 {
		in, args := placeholders(ids)
		rows, err := s.DB.Query(`SELECT `+entityCols+` FROM memory_entities e WHERE `+o.cond("e.")+` AND e.id IN (`+in+`)`,
			append([]any{o.UserID, o.arg()}, args...)...)
		if err != nil {
			return nil, err
		}
		more, err := scanEntities(rows)
		if err != nil {
			return nil, err
		}
		g.Nodes = append(g.Nodes, more...)
	}
	return g, nil
}
