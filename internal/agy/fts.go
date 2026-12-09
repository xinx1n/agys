package agy

import (
	"database/sql"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/xinx1n/agys/internal/i18n"
)

// FTSHit represents a full-text match from conversations_fts with a centered excerpt.
type FTSHit struct {
	ConversationID string
	Field          string
	Snippet        string
	MatchedTerm    string
}

// SearchFullText searches conversations_fts across title, workspace, user_body, and agent_body.
// Because conversations_fts uses unicode61 (which does not segment CJK words), it uses
// parameterized LIKE matching for reliable CJK + ASCII substring search.
func SearchFullText(dbPath, query string, limit int) (map[string]FTSHit, error) {
	terms := splitTerms(query)
	if len(terms) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = 200
	}

	db, err := OpenReadOnly(dbPath)
	if err != nil {
		return nil, err
	}
	defer db.Close()

	var whereClauses []string
	var args []any
	for _, term := range terms {
		likePattern := "%" + escapeLike(strings.ToLower(term)) + "%"
		whereClauses = append(whereClauses, `(
			LOWER(COALESCE(title,'')) LIKE ? ESCAPE '\' OR
			LOWER(COALESCE(workspace,'')) LIKE ? ESCAPE '\' OR
			LOWER(COALESCE(user_body,'')) LIKE ? ESCAPE '\' OR
			LOWER(COALESCE(agent_body,'')) LIKE ? ESCAPE '\'
		)`)
		args = append(args, likePattern, likePattern, likePattern, likePattern)
	}
	args = append(args, limit)

	sqlStr := fmt.Sprintf(`
		SELECT
			conversation_id,
			COALESCE(title, ''),
			COALESCE(workspace, ''),
			COALESCE(user_body, ''),
			COALESCE(agent_body, '')
		FROM conversations_fts
		WHERE %s
		ORDER BY last_modified_time DESC
		LIMIT ?`, strings.Join(whereClauses, " AND "))

	rows, err := db.Query(sqlStr, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	hits := make(map[string]FTSHit)
	primaryTerm := terms[0]
	for rows.Next() {
		var id, title, ws, userBody, agentBody string
		if err := rows.Scan(&id, &title, &ws, &userBody, &agentBody); err != nil {
			return nil, err
		}
		if _, exists := hits[id]; exists {
			continue
		}
		field, snippet := pickBestSnippet(primaryTerm, title, ws, userBody, agentBody)
		hits[id] = FTSHit{
			ConversationID: id,
			Field:          field,
			Snippet:        snippet,
			MatchedTerm:    primaryTerm,
		}
	}
	return hits, rows.Err()
}

// FetchPromptExcerpt returns the first non-empty user prompt chunk for a conversation.
func FetchPromptExcerpt(dbPath, conversationID string) (string, error) {
	db, err := OpenReadOnly(dbPath)
	if err != nil {
		return "", err
	}
	defer db.Close()

	var userBody string
	err = db.QueryRow(`
		SELECT COALESCE(user_body, '')
		FROM conversations_fts
		WHERE conversation_id = ? AND TRIM(COALESCE(user_body, '')) != ''
		ORDER BY chunk_index ASC
		LIMIT 1`, conversationID).Scan(&userBody)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return cleanExcerpt(userBody, 360), nil
}

func splitTerms(q string) []string {
	fields := strings.Fields(strings.TrimSpace(q))
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

func pickBestSnippet(term, title, ws, userBody, agentBody string) (string, string) {
	candidates := []struct {
		name string
		text string
	}{
		{i18n.T("User", "用户消息"), userBody},
		{i18n.T("Assistant", "助手回复"), agentBody},
		{i18n.T("Title", "标题"), title},
		{i18n.T("Dir", "目录"), ws},
	}
	lowerTerm := strings.ToLower(term)
	for _, c := range candidates {
		if c.text == "" {
			continue
		}
		if idx := strings.Index(strings.ToLower(c.text), lowerTerm); idx >= 0 {
			return c.name, extractRuneWindow(c.text, idx, len(term), 55, 85)
		}
	}
	return i18n.T("Body", "正文"), cleanExcerpt(userBody, 140)
}

func extractRuneWindow(text string, byteIdx, matchByteLen, beforeRunes, afterRunes int) string {
	// Normalize newlines/tabs for compact preview.
	if byteIdx < 0 || byteIdx > len(text) {
		return cleanExcerpt(text, beforeRunes+afterRunes)
	}
	prefix := text[:byteIdx]
	rest := text[byteIdx:]
	if !utf8.ValidString(prefix) {
		return cleanExcerpt(text, beforeRunes+afterRunes)
	}

	prefixRunes := []rune(prefix)
	start := 0
	if len(prefixRunes) > beforeRunes {
		start = len(prefixRunes) - beforeRunes
	}

	restRunes := []rune(rest)
	matchRunes := utf8.RuneCountInString(text[byteIdx:min(len(text), byteIdx+matchByteLen)])
	end := min(len(restRunes), matchRunes+afterRunes)

	var sb strings.Builder
	if start > 0 {
		sb.WriteString("...")
	}
	sb.WriteString(string(prefixRunes[start:]))
	sb.WriteString(string(restRunes[:end]))
	if end < len(restRunes) {
		sb.WriteString("...")
	}
	return normalizeSpaces(sb.String())
}

func cleanExcerpt(text string, maxRunes int) string {
	text = normalizeSpaces(text)
	runes := []rune(text)
	if len(runes) <= maxRunes {
		return text
	}
	return string(runes[:maxRunes]) + "..."
}

func normalizeSpaces(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	return strings.TrimSpace(strings.Join(strings.Fields(s), " "))
}
