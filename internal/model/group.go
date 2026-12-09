package model

import (
	"fmt"
	"path/filepath"
	"sort"
	"time"

	"github.com/xinx1n/agys/internal/config"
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

// HumanAge formats LatestModified relative to now.
func (g ProjectGroup) HumanAge(now time.Time) string {
	if g.LatestModified.IsZero() {
		return "-"
	}
	d := now.Sub(g.LatestModified)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	case d < 30*24*time.Hour:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	default:
		return g.LatestModified.Format("2006-01-02")
	}
}

// BuildProjectGroups groups sessions by EffectiveDir and sorts groups according to sortField.
func BuildProjectGroups(sessions []Session, sortField SortField) []ProjectGroup {
	order := make([]string, 0)
	byKey := make(map[string]*ProjectGroup)

	for _, s := range sessions {
		key := s.EffectiveDir
		grp, exists := byKey[key]
		if !exists {
			name := "(无项目目录)"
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
		sortSessions(grp.Sessions, sortField)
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
			return a.LatestUserInput.After(b.LatestUserInput)
		case SortSize:
			return a.TotalSizeBytes > b.TotalSizeBytes
		case SortSteps:
			return a.MaxSteps > b.MaxSteps
		default:
			return a.LatestModified.After(b.LatestModified)
		}
	})

	return out
}
