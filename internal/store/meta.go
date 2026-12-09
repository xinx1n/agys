package store

import (
	"database/sql"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// SessionMeta stores user-managed sidecar annotations for a conversation.
type SessionMeta struct {
	ConversationID  string
	SectionOverride string
	Alias           string
	Note            string
	Pinned          bool
	OverrideDir     string
	Tags            []string
	UpdatedAt       time.Time
}

// TagCount summarizes a tag and how many sessions use it.
type TagCount struct {
	Tag   string
	Count int
}

// Store manages ~/.config/agys/meta.db.
type Store struct {
	db *sql.DB
}

// Open opens or initializes meta.db inside configDir.
func Open(configDir string) (*Store, error) {
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		return nil, err
	}
	dbPath := filepath.Join(configDir, "meta.db")
	u := url.URL{
		Scheme: "file",
		Path:   filepath.ToSlash(dbPath),
	}
	q := u.Query()
	q.Set("_journal_mode", "WAL")
	q.Set("_busy_timeout", "3000")
	u.RawQuery = q.Encode()

	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying SQLite connection.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *Store) migrate() error {
	const ddl = `
	CREATE TABLE IF NOT EXISTS session_meta (
		conversation_id TEXT PRIMARY KEY,
		section_override TEXT NOT NULL DEFAULT '',
		alias TEXT NOT NULL DEFAULT '',
		note TEXT NOT NULL DEFAULT '',
		pinned INTEGER NOT NULL DEFAULT 0,
		override_dir TEXT NOT NULL DEFAULT '',
		updated_at TEXT NOT NULL DEFAULT ''
	);
	CREATE TABLE IF NOT EXISTS session_tags (
		conversation_id TEXT NOT NULL,
		tag TEXT NOT NULL,
		created_at TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (conversation_id, tag)
	);
	CREATE INDEX IF NOT EXISTS idx_session_tags_tag ON session_tags(tag);
	CREATE TABLE IF NOT EXISTS ui_state (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL DEFAULT ''
	);
	`
	if _, err := s.db.Exec(ddl); err != nil {
		return err
	}

	// Migrate legacy workspace_override column if present.
	rows, err := s.db.Query(`PRAGMA table_info(session_meta)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	hasWorkspaceCol, hasSectionCol := false, false
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err == nil {
			if name == "workspace_override" {
				hasWorkspaceCol = true
			}
			if name == "section_override" {
				hasSectionCol = true
			}
		}
	}
	if hasWorkspaceCol && !hasSectionCol {
		if _, err := s.db.Exec(`ALTER TABLE session_meta RENAME COLUMN workspace_override TO section_override`); err != nil {
			return err
		}
	}
	return nil
}

// LoadAll returns a map of conversation_id -> SessionMeta including tags.
func (s *Store) LoadAll() (map[string]SessionMeta, error) {
	out := make(map[string]SessionMeta)
	if s == nil || s.db == nil {
		return out, nil
	}

	rows, err := s.db.Query(`
		SELECT conversation_id, section_override, alias, note, pinned, override_dir, updated_at
		FROM session_meta`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var m SessionMeta
		var pinned int
		var updatedStr string
		if err := rows.Scan(&m.ConversationID, &m.SectionOverride, &m.Alias, &m.Note, &pinned, &m.OverrideDir, &updatedStr); err != nil {
			return nil, err
		}
		m.Pinned = pinned != 0
		if updatedStr != "" {
			if t, err := time.Parse(time.RFC3339, updatedStr); err == nil {
				m.UpdatedAt = t
			}
		}
		out[m.ConversationID] = m
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	tagRows, err := s.db.Query(`SELECT conversation_id, tag FROM session_tags ORDER BY tag ASC`)
	if err != nil {
		return nil, err
	}
	defer tagRows.Close()

	for tagRows.Next() {
		var id, tag string
		if err := tagRows.Scan(&id, &tag); err != nil {
			return nil, err
		}
		m := out[id]
		m.ConversationID = id
		m.Tags = append(m.Tags, tag)
		out[id] = m
	}
	return out, tagRows.Err()
}

// ListAllTags returns all distinct tags sorted by count desc then name asc.
func (s *Store) ListAllTags() ([]TagCount, error) {
	rows, err := s.db.Query(`
		SELECT tag, COUNT(*) as cnt
		FROM session_tags
		GROUP BY tag
		ORDER BY cnt DESC, tag ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []TagCount
	for rows.Next() {
		var tc TagCount
		if err := rows.Scan(&tc.Tag, &tc.Count); err != nil {
			return nil, err
		}
		out = append(out, tc)
	}
	return out, rows.Err()
}

// ListTagsForSessions counts tags only across conversation IDs present in validIDs.
func (s *Store) ListTagsForSessions(validIDs map[string]bool) ([]TagCount, error) {
	if s == nil || s.db == nil {
		return nil, nil
	}
	if validIDs == nil {
		return s.ListAllTags()
	}

	rows, err := s.db.Query(`SELECT conversation_id, tag FROM session_tags`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := make(map[string]int)
	for rows.Next() {
		var id, tag string
		if err := rows.Scan(&id, &tag); err != nil {
			return nil, err
		}
		if validIDs[id] {
			counts[tag]++
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]TagCount, 0, len(counts))
	for tag, cnt := range counts {
		out = append(out, TagCount{Tag: tag, Count: cnt})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Tag < out[j].Tag
	})
	return out, nil
}

// DeleteSession removes all sidecar metadata and tags for a deleted conversation.
func (s *Store) DeleteSession(id string) error {
	if s == nil || s.db == nil || strings.TrimSpace(id) == "" {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM session_tags WHERE conversation_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM session_meta WHERE conversation_id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// PruneOrphans removes sidecar metadata and tags whose conversation_id is not in validIDs.
func (s *Store) PruneOrphans(validIDs map[string]bool) (int, error) {
	if s == nil || s.db == nil || validIDs == nil {
		return 0, nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	orphans := make(map[string]bool)
	for _, q := range []string{`SELECT DISTINCT conversation_id FROM session_meta`, `SELECT DISTINCT conversation_id FROM session_tags`} {
		rows, err := tx.Query(q)
		if err != nil {
			return 0, err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err == nil && !validIDs[id] {
				orphans[id] = true
			}
		}
		rows.Close()
	}

	for id := range orphans {
		if _, err := tx.Exec(`DELETE FROM session_tags WHERE conversation_id = ?`, id); err != nil {
			return 0, err
		}
		if _, err := tx.Exec(`DELETE FROM session_meta WHERE conversation_id = ?`, id); err != nil {
			return 0, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return len(orphans), nil
}

func (s *Store) ensureRow(id string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.Exec(`
		INSERT INTO session_meta (conversation_id, updated_at)
		VALUES (?, ?)
		ON CONFLICT(conversation_id) DO NOTHING`, id, now)
	return err
}

// TogglePin flips pinned state and returns the new value.
func (s *Store) TogglePin(id string) (bool, error) {
	if err := s.ensureRow(id); err != nil {
		return false, err
	}
	var current int
	if err := s.db.QueryRow(`SELECT pinned FROM session_meta WHERE conversation_id = ?`, id).Scan(&current); err != nil {
		return false, err
	}
	next := 1
	if current != 0 {
		next = 0
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.Exec(`UPDATE session_meta SET pinned = ?, updated_at = ? WHERE conversation_id = ?`, next, now, id)
	return next != 0, err
}

// SetSectionOverride sets (or clears when sectionID == "") manual section override.
func (s *Store) SetSectionOverride(id, sectionID string) error {
	if err := s.ensureRow(id); err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.Exec(`UPDATE session_meta SET section_override = ?, updated_at = ? WHERE conversation_id = ?`, strings.TrimSpace(sectionID), now, id)
	return err
}

// SetAlias updates the user-defined display alias.
func (s *Store) SetAlias(id, alias string) error {
	if err := s.ensureRow(id); err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.Exec(`UPDATE session_meta SET alias = ?, updated_at = ? WHERE conversation_id = ?`, strings.TrimSpace(alias), now, id)
	return err
}

// SetNote updates the user-defined note.
func (s *Store) SetNote(id, note string) error {
	if err := s.ensureRow(id); err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.Exec(`UPDATE session_meta SET note = ?, updated_at = ? WHERE conversation_id = ?`, strings.TrimSpace(note), now, id)
	return err
}

// SetOverrideDir sets (or clears when dir == "") the logical directory override.
func (s *Store) SetOverrideDir(id, dir string) error {
	if err := s.ensureRow(id); err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.Exec(`UPDATE session_meta SET override_dir = ?, updated_at = ? WHERE conversation_id = ?`, strings.TrimSpace(dir), now, id)
	return err
}

// AddTag attaches a tag (normalized without leading '#') to a conversation.
func (s *Store) AddTag(id, tag string) error {
	tag = normalizeTag(tag)
	if tag == "" {
		return nil
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err := s.db.Exec(`
		INSERT INTO session_tags (conversation_id, tag, created_at)
		VALUES (?, ?, ?)
		ON CONFLICT(conversation_id, tag) DO NOTHING`, id, tag, now)
	return err
}

// RemoveTag detaches a tag from a conversation.
func (s *Store) RemoveTag(id, tag string) error {
	tag = normalizeTag(tag)
	if tag == "" {
		return nil
	}
	_, err := s.db.Exec(`DELETE FROM session_tags WHERE conversation_id = ? AND tag = ?`, id, tag)
	return err
}

// SetTags replaces all tags on a conversation.
func (s *Store) SetTags(id string, tags []string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM session_tags WHERE conversation_id = ?`, id); err != nil {
		return err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	seen := make(map[string]bool)
	cleaned := make([]string, 0, len(tags))
	for _, t := range tags {
		nt := normalizeTag(t)
		if nt == "" || seen[nt] {
			continue
		}
		seen[nt] = true
		cleaned = append(cleaned, nt)
	}
	sort.Strings(cleaned)
	for _, t := range cleaned {
		if _, err := tx.Exec(`INSERT INTO session_tags (conversation_id, tag, created_at) VALUES (?, ?, ?)`, id, t, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func normalizeTag(t string) string {
	t = strings.TrimSpace(t)
	t = strings.TrimPrefix(t, "#")
	return strings.TrimSpace(t)
}

// GetUIState reads a persisted UI state value by key.
func (s *Store) GetUIState(key string) (string, bool, error) {
	if s == nil || s.db == nil {
		return "", false, nil
	}
	var val string
	err := s.db.QueryRow(`SELECT value FROM ui_state WHERE key = ?`, key).Scan(&val)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return val, true, nil
}

// SetUIState persists a UI state key-value pair.
func (s *Store) SetUIState(key, value string) error {
	if s == nil || s.db == nil {
		return nil
	}
	_, err := s.db.Exec(`
		INSERT INTO ui_state (key, value)
		VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// LoadCollapsedGroups returns the set of collapsed project group keys.
func (s *Store) LoadCollapsedGroups() (map[string]bool, error) {
	out := make(map[string]bool)
	raw, ok, err := s.GetUIState("collapsed_groups")
	if err != nil || !ok || strings.TrimSpace(raw) == "" {
		return out, err
	}
	var keys []string
	if err := json.Unmarshal([]byte(raw), &keys); err != nil {
		return out, nil
	}
	for _, k := range keys {
		out[k] = true
	}
	return out, nil
}

// SaveCollapsedGroups persists the set of collapsed project group keys.
func (s *Store) SaveCollapsedGroups(collapsed map[string]bool) error {
	keys := make([]string, 0, len(collapsed))
	for k, v := range collapsed {
		if v {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	data, err := json.Marshal(keys)
	if err != nil {
		return err
	}
	return s.SetUIState("collapsed_groups", string(data))
}
