package agy

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/xinx1n/agys/internal/i18n"
)

// FormatPbtxtTitle formats title as a protobuf text-format field (`title:"..."`)
// keeping UTF-8 characters verbatim while escaping control characters, quotes, and backslashes.
func FormatPbtxtTitle(title string) string {
	var sb strings.Builder
	sb.WriteString(`title:"`)
	for _, r := range title {
		switch r {
		case '\\':
			sb.WriteString(`\\`)
		case '"':
			sb.WriteString(`\"`)
		case '\n':
			sb.WriteString(`\n`)
		case '\r':
			sb.WriteString(`\r`)
		case '\t':
			sb.WriteString(`\t`)
		default:
			sb.WriteRune(r)
		}
	}
	sb.WriteByte('"')
	return sb.String()
}

// UpsertAnnotationTitle sets or updates `title:"..."` inside an annotations/*.pbtxt file
// while preserving any other fields in the file.
func UpsertAnnotationTitle(pbtxtPath, newTitle string) error {
	formatted := FormatPbtxtTitle(newTitle)

	data, err := os.ReadFile(pbtxtPath)
	if errors.Is(err, os.ErrNotExist) {
		return writeFileAtomic(pbtxtPath, []byte(formatted+"\n"), 0o644)
	}
	if err != nil {
		return err
	}

	content := string(data)
	var updated string
	if pbtxtTitleRe.MatchString(content) {
		// Use ReplaceAllStringFunc so '$' in newTitle is treated literally.
		updated = pbtxtTitleRe.ReplaceAllStringFunc(content, func(string) string {
			return formatted
		})
	} else if strings.TrimSpace(content) == "" {
		updated = formatted + "\n"
	} else {
		updated = formatted + "  " + strings.TrimLeft(content, " \t")
	}
	return writeFileAtomic(pbtxtPath, []byte(updated), 0o644)
}

// RenameConversation natively renames a CLI conversation across annotations/<id>.pbtxt,
// conversation_summaries.db (title, raw_summary, conversations_fts), and jetbox_summaries_proto.pb.
func RenameConversation(cliHome, id, newTitle string) error {
	newTitle = strings.TrimSpace(newTitle)
	if newTitle == "" {
		return errors.New(i18n.T("new title cannot be empty", "新标题不能为空"))
	}
	if strings.TrimSpace(id) == "" {
		return errors.New(i18n.T("session ID cannot be empty", "会话 ID 不能为空"))
	}

	annoPath := filepath.Join(cliHome, "annotations", id+".pbtxt")
	if err := UpsertAnnotationTitle(annoPath, newTitle); err != nil {
		return fmt.Errorf(i18n.T("failed to update annotation title: %w", "更新注解标题失败: %w"), err)
	}

	sumDBPath := filepath.Join(cliHome, "conversation_summaries.db")
	db, err := openReadWrite(sumDBPath)
	if err != nil {
		return fmt.Errorf(i18n.T("failed to open index db: %w", "打开索引库失败: %w"), err)
	}
	defer db.Close()

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var rawSummary []byte
	if err := tx.QueryRow(`SELECT raw_summary FROM conversation_summaries WHERE conversation_id = ?`, id).Scan(&rawSummary); err != nil {
		return fmt.Errorf(i18n.T("session %s not found: %w", "未找到会话 %s: %w"), id, err)
	}

	newRaw := rawSummary
	if len(rawSummary) > 0 {
		if updatedRaw, err := SetProtoTopStringField(rawSummary, 1, newTitle); err == nil {
			newRaw = updatedRaw
		}
	}

	if _, err := tx.Exec(`UPDATE conversation_summaries SET title = ?, raw_summary = ? WHERE conversation_id = ?`, newTitle, newRaw, id); err != nil {
		return err
	}

	var hasFTS int
	_ = tx.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='conversations_fts'`).Scan(&hasFTS)
	if hasFTS > 0 {
		_, _ = tx.Exec(`UPDATE conversations_fts SET title = ? WHERE conversation_id = ? AND chunk_index = 0`, newTitle, id)
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	for _, pbName := range []string{"jetbox_summaries_proto.pb", "agyhub_summaries_proto.pb"} {
		pbPath := filepath.Join(cliHome, pbName)
		if jbData, err := os.ReadFile(pbPath); err == nil && len(jbData) > 0 {
			if updated, ok, err := UpdateJetboxSummaryTitle(jbData, id, newTitle); err == nil && ok {
				_ = writeFileAtomic(pbPath, updated, 0o600)
			}
		}
	}

	return nil
}
