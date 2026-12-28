package model

import (
	"testing"
	"time"

	"github.com/xinx1n/agys/internal/agy"
	"github.com/xinx1n/agys/internal/config"
	"github.com/xinx1n/agys/internal/store"
)

func TestParseQueryAndApplyFilter(t *testing.T) {
	pq := ParseQuery("#文档处理 sec:work @docs <7d ft:图片 下载")
	if len(pq.Tags) != 1 || pq.Tags[0] != "文档处理" {
		t.Fatalf("unexpected tags: %v", pq.Tags)
	}
	if pq.Section != "work" || pq.PathFilter != "docs" || pq.Within != 7*24*time.Hour {
		t.Fatalf("unexpected parsed query: %+v", pq)
	}
	if pq.FullTextTerm != "图片 下载" {
		t.Fatalf("expected ft term '图片 下载', got %q", pq.FullTextTerm)
	}

	now := time.Now()
	cfg := config.DefaultConfig()
	raw := []agy.RawSession{
		{
			ID:             "a1",
			Title:          "文档处理-正文图片下载",
			WorkspacePaths: []string{"/Users/demo/work/docs"},
			LastModified:   now.Add(-2 * time.Hour),
			AppDataDir:     "antigravity-cli",
			DiskSizeBytes:  5000,
			StepCount:      100,
		},
		{
			ID:             "a2",
			Title:          "个人实验",
			WorkspacePaths: []string{"/Users/demo/projects/demo"},
			LastModified:   now.Add(-48 * time.Hour),
			AppDataDir:     "antigravity-cli",
			DiskSizeBytes:  1000,
			StepCount:      10,
		},
	}
	meta := map[string]store.SessionMeta{
		"a1": {ConversationID: "a1", Tags: []string{"文档处理"}},
		"a2": {ConversationID: "a2", Pinned: true},
	}
	sessions := BuildSessions(raw, meta, cfg)
	counts := SectionCounts(sessions, false)
	if counts[SectionAll] != 2 {
		t.Fatalf("expected total 2, got %d", counts[SectionAll])
	}

	hits := map[string]agy.FTSHit{
		"a1": {ConversationID: "a1", Field: "用户消息", Snippet: "...下载图片..."},
	}
	filtered := ApplyFilter(sessions, FilterState{
		Query: "#文档处理 ft:图片",
	}, hits, now)
	if len(filtered) != 1 || filtered[0].Raw.ID != "a1" {
		t.Fatalf("expected only a1, got %+v", filtered)
	}

	// Verify empty 0-step ghost sessions are hidden by default and shown when ShowEmpty is true
	withGhost := append(sessions, BuildSessions([]agy.RawSession{
		{ID: "ghost1", AppDataDir: "antigravity-cli", StepCount: 0},
	}, meta, cfg)...)
	if got := ApplyFilter(withGhost, FilterState{}, nil, now); len(got) != 2 {
		t.Fatalf("expected 2 non-empty sessions by default, got %d", len(got))
	}
	if got := ApplyFilter(withGhost, FilterState{ShowEmpty: true}, nil, now); len(got) != 3 {
		t.Fatalf("expected 3 sessions with ShowEmpty=true, got %d", len(got))
	}

	// Verify Desktop isolation (even when HasLocalDB=true) and subagent exclusion
	mixed := BuildSessions([]agy.RawSession{
		{ID: "cli-1", Title: "CLI", AppDataDir: "antigravity-cli", HasLocalDB: true, StepCount: 5, LastModified: now},
		{ID: "desk-1", Title: "Desktop", AppDataDir: "antigravity", HasLocalDB: true, StepCount: 5, LastModified: now},
		{ID: "sub-1", Title: "Sub", AppDataDir: "antigravity", AgentName: "self", StepCount: 10, LastModified: now},
	}, map[string]store.SessionMeta{}, cfg)
	if mixed[1].IsCLI {
		t.Fatalf("expected Desktop session with HasLocalDB=true to have IsCLI=false")
	}
	if got := ApplyFilter(mixed, FilterState{DesktopMode: false}, nil, now); len(got) != 1 || got[0].Raw.ID != "cli-1" {
		t.Fatalf("expected only cli-1 in CLI mode, got %+v", got)
	}
	if got := ApplyFilter(mixed, FilterState{DesktopMode: true}, nil, now); len(got) != 1 || got[0].Raw.ID != "desk-1" {
		t.Fatalf("expected only desk-1 in Desktop mode, got %+v", got)
	}
	if dc := SectionCounts(mixed, true); dc[SectionAll] != 1 {
		t.Fatalf("expected Desktop SectionCounts=1, got %d", dc[SectionAll])
	}
}

func TestParseQueryIgnoresBarePrefixes(t *testing.T) {
	now := time.Now()
	cfg := config.DefaultConfig()
	sessions := BuildSessions([]agy.RawSession{
		{
			ID:             "a1",
			Title:          "文档处理",
			WorkspacePaths: []string{"/Users/demo/work/docs"},
			LastModified:   now,
			AppDataDir:     "antigravity-cli",
			StepCount:      10,
		},
		{
			ID:             "a2",
			Title:          "个人实验",
			WorkspacePaths: []string{"/Users/demo/projects/demo"},
			LastModified:   now,
			AppDataDir:     "antigravity-cli",
			StepCount:      5,
		},
	}, map[string]store.SessionMeta{}, cfg)

	for _, bare := range []string{"@", "#", "sec:", "section:", "ft:", "<", ">"} {
		pq := ParseQuery(bare)
		if pq.FreeText != "" || pq.PathFilter != "" || len(pq.Tags) != 0 || pq.Section != "" || pq.FullTextTerm != "" {
			t.Fatalf("bare prefix %q should parse to empty fields, got %+v", bare, pq)
		}
		got := ApplyFilter(sessions, FilterState{Query: bare}, nil, now)
		if len(got) != 2 {
			t.Fatalf("bare prefix %q should not filter out sessions, got %d", bare, len(got))
		}
	}
}

func TestFormatSessionTime(t *testing.T) {
	loc := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 9, 15, 30, 0, 0, loc)

	cases := []struct {
		name string
		ts   time.Time
		want string
	}{
		{"zero", time.Time{}, "-"},
		{"today", time.Date(2026, 12, 9, 9, 5, 0, 0, loc), "09:05"},
		{"yesterday", time.Date(2026, 12, 8, 22, 15, 0, 0, loc), "12-08"},
		{"same_year", time.Date(2026, 3, 4, 10, 0, 0, 0, loc), "03-04"},
		{"prior_year", time.Date(2025, 11, 20, 18, 0, 0, 0, loc), "2025-11-20"},
	}

	for _, tc := range cases {
		if got := FormatSessionTime(tc.ts, now); got != tc.want {
			t.Fatalf("%s: FormatSessionTime = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestSortFieldAscDescAndNullsLast(t *testing.T) {
	now := time.Date(2026, 12, 9, 15, 0, 0, 0, time.UTC)
	cfg := config.DefaultConfig()
	sessions := BuildSessions([]agy.RawSession{
		{ID: "pinned", Title: "Pinned", WorkspacePaths: []string{"/p/pin"}, LastModified: now.Add(-48 * time.Hour), DiskSizeBytes: 100, StepCount: 1, AppDataDir: "antigravity-cli"},
		{ID: "small", Title: "Small", WorkspacePaths: []string{"/p/a"}, LastModified: now.Add(-10 * time.Hour), DiskSizeBytes: 200, StepCount: 2, AppDataDir: "antigravity-cli"},
		{ID: "large", Title: "Large", WorkspacePaths: []string{"/p/b"}, LastModified: now.Add(-1 * time.Hour), DiskSizeBytes: 5000, StepCount: 20, AppDataDir: "antigravity-cli"},
		{ID: "zero", Title: "ZeroTime", WorkspacePaths: []string{"/p/z"}, LastModified: time.Time{}, DiskSizeBytes: 50, StepCount: 3, AppDataDir: "antigravity-cli"},
	}, map[string]store.SessionMeta{
		"pinned": {Pinned: true},
	}, cfg)

	// Size ascending: pinned first, then 50 < 200 < 5000
	ascSize := ApplyFilter(sessions, FilterState{Sort: SortSize, SortAsc: true}, nil, now)
	if ascSize[0].Raw.ID != "pinned" || ascSize[1].Raw.ID != "zero" || ascSize[2].Raw.ID != "small" || ascSize[3].Raw.ID != "large" {
		t.Fatalf("unexpected SortSize asc order: %v, %v, %v, %v", ascSize[0].Raw.ID, ascSize[1].Raw.ID, ascSize[2].Raw.ID, ascSize[3].Raw.ID)
	}

	// Modified ascending: pinned first, then small (-10h) < large (-1h), zero time stays last
	ascMod := ApplyFilter(sessions, FilterState{Sort: SortModified, SortAsc: true}, nil, now)
	if ascMod[0].Raw.ID != "pinned" || ascMod[1].Raw.ID != "small" || ascMod[2].Raw.ID != "large" || ascMod[3].Raw.ID != "zero" {
		t.Fatalf("unexpected SortModified asc order (zero should be last): %v, %v, %v, %v", ascMod[0].Raw.ID, ascMod[1].Raw.ID, ascMod[2].Raw.ID, ascMod[3].Raw.ID)
	}

	// ParseSortField
	if sf, ok := ParseSortField("size"); !ok || sf != SortSize {
		t.Fatalf("ParseSortField(size) = (%v, %v)", sf, ok)
	}
	if _, ok := ParseSortField("unknown"); ok {
		t.Fatal("expected ParseSortField(unknown) to return false")
	}

	// BuildProjectGroups ascending by size: pinned group first, then small (200) < large (5000)
	groups := BuildProjectGroups(sessions, SortSize, true)
	if groups[0].Key != "/p/pin" || groups[1].Key != "/p/z" || groups[2].Key != "/p/a" || groups[3].Key != "/p/b" {
		t.Fatalf("unexpected group order: %v, %v, %v, %v", groups[0].Key, groups[1].Key, groups[2].Key, groups[3].Key)
	}
}

func TestApplyFilterArchived(t *testing.T) {
	now := time.Now()
	cfg := config.DefaultConfig()
	sessions := BuildSessions([]agy.RawSession{
		{ID: "act-1", Title: "Active", AppDataDir: "antigravity", StepCount: 3, LastModified: now, Archived: false},
		{ID: "arch-1", Title: "Archived", AppDataDir: "antigravity", StepCount: 3, LastModified: now.Add(-time.Hour), Archived: true},
	}, map[string]store.SessionMeta{}, cfg)

	if got := ApplyFilter(sessions, FilterState{DesktopMode: true}, nil, now); len(got) != 2 {
		t.Fatalf("expected 2 sessions when ArchivedFilter is empty, got %d", len(got))
	}
	if got := ApplyFilter(sessions, FilterState{DesktopMode: true, ArchivedFilter: "active"}, nil, now); len(got) != 1 || got[0].Raw.ID != "act-1" {
		t.Fatalf("expected only act-1 for ArchivedFilter='active', got %+v", got)
	}
	if got := ApplyFilter(sessions, FilterState{DesktopMode: true, ArchivedFilter: "archived"}, nil, now); len(got) != 1 || got[0].Raw.ID != "arch-1" {
		t.Fatalf("expected only arch-1 for ArchivedFilter='archived', got %+v", got)
	}
}
