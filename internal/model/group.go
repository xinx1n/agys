package model

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/xinx1n/agys/internal/config"
	"github.com/xinx1n/agys/internal/i18n"
)

// ProjectGroup aggregates sessions sharing the same EffectiveDir.
type ProjectGroup struct {
	Key             string
	Dir             string
	Name            string
	ParentDir       string
	SectionID       string
	SectionName     string
	SectionColor    string
	DirExists       bool
	IsCurrentDir    bool
	Sessions        []Session
	TotalSizeBytes  int64
	HasPinned       bool
	HasRunning      bool
	LatestModified  time.Time
	LatestUserInput time.Time
	MaxSteps        int
}

// HumanSize formats the aggregated disk size of all sessions in this group.
func (g ProjectGroup) HumanSize() string {
	b := g.TotalSizeBytes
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

// HumanAge formats LatestModified as an exact local time/date string.
func (g ProjectGroup) HumanAge(now time.Time) string {
	return FormatSessionTime(g.LatestModified, now)
}

// BuildProjectGroups groups sessions by EffectiveDir and sorts groups according to sortField and sortAsc.
func BuildProjectGroups(sessions []Session, sortField SortField, sortAsc ...bool) []ProjectGroup {
	asc := len(sortAsc) > 0 && sortAsc[0]
	order := make([]string, 0)
	byKey := make(map[string]*ProjectGroup)

	for _, s := range sessions {
		key := s.EffectiveDir
		grp, exists := byKey[key]
		if !exists {
			name := i18n.T("(No workspace)", "(无项目目录)")
			parent := ""
			if key != "" {
				clean := filepath.Clean(key)
				name = filepath.Base(clean)
				dir := filepath.Dir(clean)
				if dir != "" && dir != "." && dir != clean {
					parent = config.ContractHome(dir)
				}
			}
			grp = &ProjectGroup{
				Key:          key,
				Dir:          key,
				Name:         name,
				ParentDir:    parent,
				SectionID:    s.SectionID,
				SectionName:  s.SectionName,
				SectionColor: s.SectionColor,
				DirExists:    s.DirExists,
			}
			byKey[key] = grp
			order = append(order, key)
		}

		grp.Sessions = append(grp.Sessions, s)
		grp.TotalSizeBytes += s.Raw.DiskSizeBytes
		if s.Meta.Pinned {
			grp.HasPinned = true
		}
		if s.IsRunning {
			grp.HasRunning = true
		}
		if s.Raw.LastModified.After(grp.LatestModified) {
			grp.LatestModified = s.Raw.LastModified
		}
		if s.Raw.LastUserInput.After(grp.LatestUserInput) {
			grp.LatestUserInput = s.Raw.LastUserInput
		}
		if s.Raw.StepCount > grp.MaxSteps {
			grp.MaxSteps = s.Raw.StepCount
		}
	}

	out := make([]ProjectGroup, 0, len(order))
	for _, k := range order {
		grp := byKey[k]
		sortSessions(grp.Sessions, sortField, asc)
		out = append(out, *grp)
	}

	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.HasPinned != b.HasPinned {
			return a.HasPinned
		}
		if (a.Key == "") != (b.Key == "") {
			return a.Key != ""
		}
		switch sortField {
		case SortUserInput:
			return compareTime(a.LatestUserInput, b.LatestUserInput, asc)
		case SortSize:
			if asc {
				return a.TotalSizeBytes < b.TotalSizeBytes
			}
			return a.TotalSizeBytes > b.TotalSizeBytes
		case SortSteps:
			if asc {
				return a.MaxSteps < b.MaxSteps
			}
			return a.MaxSteps > b.MaxSteps
		default:
			return compareTime(a.LatestModified, b.LatestModified, asc)
		}
	})

	return out
}

// PrioritizeCurrentDirGroup moves the project group matching currentDir (exact match first,
// otherwise the deepest ancestor group) to index 0 and marks it with IsCurrentDir = true.
func PrioritizeCurrentDirGroup(groups []ProjectGroup, currentDir string) []ProjectGroup {
	cleanCur := filepath.Clean(strings.TrimSpace(currentDir))
	if cleanCur == "" || cleanCur == "." || len(groups) == 0 {
		return groups
	}

	best := -1
	bestLen := -1
	sep := string(filepath.Separator)

	for i, g := range groups {
		if g.Key == "" {
			continue
		}
		if g.Key == cleanCur {
			best = i
			break
		}
		prefix := g.Key
		if !strings.HasSuffix(prefix, sep) {
			prefix += sep
		}
		if strings.HasPrefix(cleanCur, prefix) && len(g.Key) > bestLen {
			best = i
			bestLen = len(g.Key)
		}
	}

	if best < 0 {
		return groups
	}
	groups[best].IsCurrentDir = true
	if best == 0 {
		return groups
	}

	out := make([]ProjectGroup, 0, len(groups))
	out = append(out, groups[best])
	out = append(out, groups[:best]...)
	out = append(out, groups[best+1:]...)
	return out
}
