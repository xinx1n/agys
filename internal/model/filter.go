package model

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/xinx1n/agys/internal/agy"
	"github.com/xinx1n/agys/internal/i18n"
	"github.com/sahilm/fuzzy"
)

// SortField defines how sessions are ordered.
type SortField int

const (
	SortModified SortField = iota
	SortUserInput
	SortSize
	SortSteps
)

func (s SortField) Name() string {
	switch s {
	case SortUserInput:
		return i18n.T("User Input", "用户输入")
	case SortSize:
		return i18n.T("Size", "体积")
	case SortSteps:
		return i18n.T("Steps", "步数")
	default:
		return i18n.T("Modified", "修改时间")
	}
}

func (s SortField) LabelWithOrder(asc bool) string {
	if asc {
		return s.Name() + "↑"
	}
	return s.Name() + "↓"
}

func (s SortField) Label() string {
	return s.LabelWithOrder(false)
}

func (s SortField) Key() string {
	switch s {
	case SortUserInput:
		return "user"
	case SortSize:
		return "size"
	case SortSteps:
		return "steps"
	default:
		return "modified"
	}
}

func ParseSortField(k string) (SortField, bool) {
	switch strings.ToLower(strings.TrimSpace(k)) {
	case "modified":
		return SortModified, true
	case "user", "user_input":
		return SortUserInput, true
	case "size":
		return SortSize, true
	case "steps":
		return SortSteps, true
	default:
		return SortModified, false
	}
}

func (s SortField) Next() SortField {
	return (s + 1) % 4
}

func (s SortField) Prev() SortField {
	return (s + 3) % 4
}

// FilterState holds all active TUI/CLI filtering and sorting criteria.
type FilterState struct {
	SectionID      string
	DesktopMode    bool
	GroupByProject bool
	ShowEmpty      bool
	PinnedOnly     bool
	RunningOnly    bool
	MissingDirOnly bool
	TimeWindow     string // "", "24h", "7d", "30d"
	ArchivedFilter string // "", "active", "archived"
	SelectedTags   []string
	Query          string
	FullTextMode   bool
	Sort           SortField
	SortAsc        bool
}

// ParsedQuery holds structured tokens extracted from the search input.
type ParsedQuery struct {
	Tags         []string
	Section      string
	PathFilter   string
	OlderThan    time.Duration
	Within       time.Duration
	FullTextTerm string
	FreeText     string
}

// ParseQuery parses inline search syntax (#tag, sec:work, @path, >7d, <24h, today, ft:term).
func ParseQuery(q string) ParsedQuery {
	var pq ParsedQuery
	var free []string
	var ftParts []string
	inFT := false

	for _, tok := range strings.Fields(strings.TrimSpace(q)) {
		if inFT {
			if strings.HasPrefix(tok, "#") || strings.HasPrefix(tok, "sec:") || strings.HasPrefix(tok, "section:") || strings.HasPrefix(tok, "@") || strings.HasPrefix(tok, ">") || strings.HasPrefix(tok, "<") {
				inFT = false
			} else {
				ftParts = append(ftParts, tok)
				continue
			}
		}

		switch {
		case tok == "#", tok == "@", tok == "sec:", tok == "section:", tok == "ft:", tok == "<", tok == ">":
			// Incomplete prefix token being typed; ignore until user adds a value.
		case strings.HasPrefix(tok, "#") && len(tok) > 1:
			pq.Tags = append(pq.Tags, strings.TrimPrefix(tok, "#"))
		case strings.HasPrefix(tok, "sec:") && len(tok) > 4:
			pq.Section = strings.TrimPrefix(tok, "sec:")
		case strings.HasPrefix(tok, "section:") && len(tok) > 8:
			pq.Section = strings.TrimPrefix(tok, "section:")
		case strings.HasPrefix(tok, "@") && len(tok) > 1:
			pq.PathFilter = strings.ToLower(strings.TrimPrefix(tok, "@"))
		case strings.HasPrefix(tok, "ft:") && len(tok) > 3:
			inFT = true
			ftParts = append(ftParts, strings.TrimPrefix(tok, "ft:"))
		case strings.EqualFold(tok, "today"):
			pq.Within = 24 * time.Hour
		case strings.HasPrefix(tok, "<") && len(tok) > 1:
			if d, ok := parseCompactDuration(tok[1:]); ok {
				pq.Within = d
			} else {
				free = append(free, tok)
			}
		case strings.HasPrefix(tok, ">") && len(tok) > 1:
			if d, ok := parseCompactDuration(tok[1:]); ok {
				pq.OlderThan = d
			} else {
				free = append(free, tok)
			}
		default:
			free = append(free, tok)
		}
	}
	pq.FullTextTerm = strings.Join(ftParts, " ")
	pq.FreeText = strings.Join(free, " ")
	return pq
}

func parseCompactDuration(s string) (time.Duration, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) < 2 {
		return 0, false
	}
	unit := s[len(s)-1]
	num, err := strconv.Atoi(s[:len(s)-1])
	if err != nil || num <= 0 {
		return 0, false
	}
	switch unit {
	case 'h':
		return time.Duration(num) * time.Hour, true
	case 'd':
		return time.Duration(num) * 24 * time.Hour, true
	case 'w':
		return time.Duration(num) * 7 * 24 * time.Hour, true
	default:
		return 0, false
	}
}

// EffectiveFullTextQuery returns the FTS query string if full-text search is active.
func EffectiveFullTextQuery(state FilterState) string {
	pq := ParseQuery(state.Query)
	if pq.FullTextTerm != "" {
		return pq.FullTextTerm
	}
	if state.FullTextMode && pq.FreeText != "" {
		return pq.FreeText
	}
	return ""
}

// ApplyFilter filters and sorts sessions according to state and optional FTS hits.
func ApplyFilter(sessions []Session, state FilterState, ftsHits map[string]agy.FTSHit, now time.Time) []Session {
	pq := ParseQuery(state.Query)
	ftQuery := EffectiveFullTextQuery(state)

	secFilter := state.SectionID
	if pq.Section != "" {
		secFilter = pq.Section
	}

	requiredTags := append([]string{}, state.SelectedTags...)
	requiredTags = append(requiredTags, pq.Tags...)

	var withinDur time.Duration
	switch state.TimeWindow {
	case "24h":
		withinDur = 24 * time.Hour
	case "7d":
		withinDur = 7 * 24 * time.Hour
	case "30d":
		withinDur = 30 * 24 * time.Hour
	}
	if pq.Within > 0 && (withinDur == 0 || pq.Within < withinDur) {
		withinDur = pq.Within
	}

	candidates := make([]Session, 0, len(sessions))
	for _, s := range sessions {
		if IsSubagentSession(s) {
			continue
		}
		if state.DesktopMode == s.IsCLI {
			continue
		}
		if !state.ShowEmpty && IsEmptyGhostSession(s) {
			continue
		}
		if secFilter != SectionAll && !strings.EqualFold(s.SectionID, secFilter) {
			continue
		}
		if state.PinnedOnly && !s.Meta.Pinned {
			continue
		}
		if state.RunningOnly && !s.IsRunning {
			continue
		}
		if state.MissingDirOnly && (s.EffectiveDir == "" || s.DirExists) {
			continue
		}
		switch state.ArchivedFilter {
		case "active":
			if s.IsArchived {
				continue
			}
		case "archived":
			if !s.IsArchived {
				continue
			}
		}
		if withinDur > 0 && !s.Raw.LastModified.IsZero() && now.Sub(s.Raw.LastModified) > withinDur {
			continue
		}
		if pq.OlderThan > 0 && !s.Raw.LastModified.IsZero() && now.Sub(s.Raw.LastModified) < pq.OlderThan {
			continue
		}
		if pq.PathFilter != "" {
			if !strings.Contains(strings.ToLower(s.EffectiveDir), pq.PathFilter) &&
				!strings.Contains(strings.ToLower(s.OriginalDir), pq.PathFilter) {
				continue
			}
		}
		if !hasAllTags(s.Meta.Tags, requiredTags) {
			continue
		}
		if ftQuery != "" {
			if _, ok := ftsHits[s.Raw.ID]; !ok {
				continue
			}
		}
		candidates = append(candidates, s)
	}

	// Fuzzy match on FreeText when not in pure FullTextMode.
	if pq.FreeText != "" && !state.FullTextMode {
		corpus := make([]string, len(candidates))
		for i, s := range candidates {
			corpus[i] = strings.Join([]string{
				s.DisplayTitle,
				s.Raw.Title,
				s.Raw.Preview,
				s.EffectiveDir,
				s.OriginalDir,
				strings.Join(s.Meta.Tags, " "),
				s.Meta.Note,
				s.Raw.ID,
			}, " ")
		}
		matches := fuzzy.Find(pq.FreeText, corpus)
		out := make([]Session, 0, len(matches))
		for _, m := range matches {
			out = append(out, candidates[m.Index])
		}
		return out
	}

	sortSessions(candidates, state.Sort, state.SortAsc)
	return candidates
}

func hasAllTags(sessionTags, required []string) bool {
	if len(required) == 0 {
		return true
	}
	set := make(map[string]bool, len(sessionTags))
	for _, t := range sessionTags {
		set[strings.ToLower(t)] = true
	}
	for _, req := range required {
		if !set[strings.ToLower(req)] {
			return false
		}
	}
	return true
}

func compareTime(a, b time.Time, asc bool) bool {
	if a.IsZero() != b.IsZero() {
		return !a.IsZero()
	}
	if asc {
		return a.Before(b)
	}
	return a.After(b)
}

func sortSessions(list []Session, field SortField, asc bool) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Meta.Pinned != b.Meta.Pinned {
			return a.Meta.Pinned
		}
		switch field {
		case SortUserInput:
			return compareTime(a.Raw.LastUserInput, b.Raw.LastUserInput, asc)
		case SortSize:
			if asc {
				return a.Raw.DiskSizeBytes < b.Raw.DiskSizeBytes
			}
			return a.Raw.DiskSizeBytes > b.Raw.DiskSizeBytes
		case SortSteps:
			if asc {
				return a.Raw.StepCount < b.Raw.StepCount
			}
			return a.Raw.StepCount > b.Raw.StepCount
		default:
			return compareTime(a.Raw.LastModified, b.Raw.LastModified, asc)
		}
	})
}

// IsEmptyGhostSession returns true for 0-step untitled placeholder sessions with no user metadata.
func IsEmptyGhostSession(s Session) bool {
	return s.Raw.StepCount == 0 &&
		s.Raw.Title == "" &&
		s.Raw.Preview == "" &&
		s.Raw.AnnotationTitle == "" &&
		s.Meta.Alias == "" &&
		!s.Meta.Pinned &&
		len(s.Meta.Tags) == 0 &&
		s.Meta.Note == ""
}

// IsSubagentSession reports whether s is a child/subagent session.
func IsSubagentSession(s Session) bool {
	return s.Raw.IsSubagent()
}

// SectionCounts returns session counts per section ID respecting desktopMode and showEmpty.
func SectionCounts(sessions []Session, desktopMode bool, showEmpty ...bool) map[string]int {
	allowEmpty := len(showEmpty) > 0 && showEmpty[0]
	counts := make(map[string]int)
	for _, s := range sessions {
		if IsSubagentSession(s) {
			continue
		}
		if desktopMode == s.IsCLI {
			continue
		}
		if !allowEmpty && IsEmptyGhostSession(s) {
			continue
		}
		counts[SectionAll]++
		counts[s.SectionID]++
	}
	return counts
}
