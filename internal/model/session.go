package model

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/xinx1n/agys/internal/agy"
	"github.com/xinx1n/agys/internal/config"
	"github.com/xinx1n/agys/internal/i18n"
	"github.com/xinx1n/agys/internal/store"
)

const (
	SectionAll        = ""
	SectionUnassigned = "unassigned"
)

// Session is the unified view model combining agy's read-only data with agys sidecar metadata.
type Session struct {
	Raw           agy.RawSession
	Meta          store.SessionMeta
	DisplayTitle  string
	OriginalDir   string
	EffectiveDir  string
	DirExists     bool
	SectionID     string
	SectionName   string
	SectionColor  string
	SectionSource string // "override" | "rule" | "unassigned"
	MatchedRule        string
	IsCLI              bool
	IsRunning          bool
	IsArchived         bool
	DesktopProjectName string
}

// AttachDesktopProjects populates DesktopProjectName on non-CLI sessions from loaded Desktop projects.
func AttachDesktopProjects(sessions []Session, projects map[string]agy.DesktopProject) {
	if len(projects) == 0 {
		return
	}
	for i := range sessions {
		if sessions[i].IsCLI {
			continue
		}
		if p, ok := projects[sessions[i].Raw.ProjectID]; ok {
			sessions[i].DesktopProjectName = p.Name
		}
	}
}

// BuildSessions merges raw agy sessions, sidecar metadata, and section matching rules.
func BuildSessions(raw []agy.RawSession, metaMap map[string]store.SessionMeta, cfg *config.Config) []Session {
	out := make([]Session, 0, len(raw))
	canonCache := make(map[string]string)
	canonDir := func(p string) string {
		if p == "" {
			return ""
		}
		if cached, ok := canonCache[p]; ok {
			return cached
		}
		c := config.CanonicalCasePath(p)
		canonCache[p] = c
		return c
	}
	for _, r := range raw {
		m := metaMap[r.ID]
		s := Session{
			Raw:        r,
			Meta:       m,
			IsCLI:      r.AppDataDir == "antigravity-cli" || (r.AppDataDir == "" && r.HasLocalDB),
			IsRunning:  strings.Contains(strings.ToUpper(r.Status), "RUNNING"),
			IsArchived: r.Archived,
		}

		// Title fallback: alias -> annotation -> summary title -> preview -> short ID.
		switch {
		case m.Alias != "":
			s.DisplayTitle = m.Alias
		case r.AnnotationTitle != "":
			s.DisplayTitle = r.AnnotationTitle
		case r.Title != "":
			s.DisplayTitle = r.Title
		case r.Preview != "":
			s.DisplayTitle = r.Preview
		default:
			if len(r.ID) >= 8 {
				s.DisplayTitle = r.ID[:8]
			} else {
				s.DisplayTitle = r.ID
			}
		}

		if len(r.WorkspacePaths) > 0 {
			s.OriginalDir = r.WorkspacePaths[0]
		}
		if m.OverrideDir != "" {
			s.EffectiveDir = canonDir(config.ExpandHome(m.OverrideDir))
		} else {
			s.EffectiveDir = canonDir(s.OriginalDir)
		}

		if s.EffectiveDir != "" {
			if info, err := os.Stat(s.EffectiveDir); err == nil && info.IsDir() {
				s.DirExists = true
			}
		}

		// Section resolution: manual override > path rule > unassigned.
		if m.SectionOverride != "" {
			if m.SectionOverride == SectionUnassigned {
				s.SectionID = SectionUnassigned
				s.SectionName = i18n.T("Unassigned", "未分类")
				s.SectionColor = "#6B7280"
				s.SectionSource = "override"
			} else if sec, ok := cfg.FindSection(m.SectionOverride); ok {
				s.SectionID = sec.ID
				s.SectionName = sec.Name
				s.SectionColor = sec.Color
				s.SectionSource = "override"
			}
		}
		if s.SectionID == "" && s.EffectiveDir != "" {
			if sec, pattern, ok := cfg.MatchSection(s.EffectiveDir); ok {
				s.SectionID = sec.ID
				s.SectionName = sec.Name
				s.SectionColor = sec.Color
				s.SectionSource = "rule"
				s.MatchedRule = pattern
			}
		}
		if s.SectionID == "" {
			s.SectionID = SectionUnassigned
			s.SectionName = i18n.T("Unassigned", "未分类")
			s.SectionColor = "#6B7280"
			s.SectionSource = "unassigned"
		}

		out = append(out, s)
	}
	return out
}

// ShortID returns the 8-char prefix of the conversation ID.
func (s Session) ShortID() string {
	if len(s.Raw.ID) >= 8 {
		return s.Raw.ID[:8]
	}
	return s.Raw.ID
}

// HumanSize formats DiskSizeBytes into a compact human-readable string.
func (s Session) HumanSize() string {
	b := s.Raw.DiskSizeBytes
	if b <= 0 {
		return "-"
	}
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case b >= gb:
		return fmt.Sprintf("%.1fGB", float64(b)/float64(gb))
	case b >= mb:
		return fmt.Sprintf("%.1fMB", float64(b)/float64(mb))
	case b >= kb:
		return fmt.Sprintf("%.0fKB", float64(b)/float64(kb))
	default:
		return fmt.Sprintf("%dB", b)
	}
}

// FormatSessionTime formats a timestamp cleanly: HH:MM for today, MM-DD for the same year, and YYYY-MM-DD for other years.
func FormatSessionTime(t, now time.Time) string {
	if t.IsZero() {
		return "-"
	}
	lt := t.In(now.Location())
	y1, m1, d1 := lt.Date()
	y2, m2, d2 := now.Date()
	if y1 == y2 && m1 == m2 && d1 == d2 {
		return lt.Format("15:04")
	}
	if y1 == y2 {
		return lt.Format("01-02")
	}
	return lt.Format("2006-01-02")
}

// HumanAge formats LastModified as an exact local time/date string.
func (s Session) HumanAge(now time.Time) string {
	return FormatSessionTime(s.Raw.LastModified, now)
}
