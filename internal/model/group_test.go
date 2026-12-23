package model

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/xinx1n/agys/internal/agy"
	"github.com/xinx1n/agys/internal/config"
	"github.com/xinx1n/agys/internal/i18n"
	"github.com/xinx1n/agys/internal/store"
)

func TestBuildProjectGroups(t *testing.T) {
	now := time.Now()
	cfg := config.DefaultConfig()
	raw := []agy.RawSession{
		{
			ID:             "s1",
			Title:          "Old in Project A",
			WorkspacePaths: []string{"/Users/demo/work/project-a"},
			LastModified:   now.Add(-5 * time.Hour),
			DiskSizeBytes:  1024,
			StepCount:      10,
			AppDataDir:     "antigravity-cli",
		},
		{
			ID:             "s2",
			Title:          "New in Project A",
			WorkspacePaths: []string{"/Users/demo/work/project-a"},
			LastModified:   now.Add(-1 * time.Hour),
			DiskSizeBytes:  2048,
			StepCount:      20,
			AppDataDir:     "antigravity-cli",
		},
		{
			ID:             "s3",
			Title:          "No Dir Session",
			WorkspacePaths: nil,
			LastModified:   now.Add(-10 * time.Minute),
			DiskSizeBytes:  512,
			StepCount:      5,
			AppDataDir:     "antigravity-cli",
		},
		{
			ID:             "s4",
			Title:          "Pinned Project B",
			WorkspacePaths: []string{"/Users/demo/projects/demo"},
			LastModified:   now.Add(-24 * time.Hour),
			DiskSizeBytes:  4096,
			StepCount:      30,
			AppDataDir:     "antigravity-cli",
		},
	}
	meta := map[string]store.SessionMeta{
		"s4": {ConversationID: "s4", Pinned: true},
	}
	sessions := BuildSessions(raw, meta, cfg)
	groups := BuildProjectGroups(sessions, SortModified)

	if len(groups) != 3 {
		t.Fatalf("expected 3 groups, got %d", len(groups))
	}
	// Pinned group comes first
	if groups[0].Name != "demo" || !groups[0].HasPinned {
		t.Fatalf("expected pinned group 'demo' first, got %+v", groups[0])
	}
	// Project A comes second with 2 sessions and aggregated size 3072
	if groups[1].Name != "project-a" || len(groups[1].Sessions) != 2 || groups[1].TotalSizeBytes != 3072 {
		t.Fatalf("unexpected project-a group: %+v", groups[1])
	}
	// Empty dir group comes last unless pinned
	if groups[2].Key != "" || groups[2].Name != i18n.T("(No workspace)", "(无项目目录)") {
		t.Fatalf("expected empty dir group last, got %+v", groups[2])
	}
}

func TestBuildSessionsAndGroupsMergesCaseInsensitivePath(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "MixedCase", "ProjectA")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	lowerDir := filepath.Join(base, "mixedcase", "projecta")

	infoReal, err1 := os.Lstat(realDir)
	infoLower, err2 := os.Lstat(lowerDir)
	if err1 != nil || err2 != nil || !os.SameFile(infoReal, infoLower) {
		t.Skip("filesystem is case-sensitive")
	}

	now := time.Now()
	cfg := config.DefaultConfig()
	raw := []agy.RawSession{
		{ID: "c1", Title: "Canonical", WorkspacePaths: []string{realDir}, LastModified: now, AppDataDir: "antigravity-cli"},
		{ID: "c2", Title: "Lowercase", WorkspacePaths: []string{lowerDir}, LastModified: now.Add(-time.Minute), AppDataDir: "antigravity-cli"},
	}

	sessions := BuildSessions(raw, map[string]store.SessionMeta{}, cfg)
	groups := BuildProjectGroups(sessions, SortModified)

	if len(groups) != 1 {
		t.Fatalf("expected 1 merged group, got %d (%+v)", len(groups), groups)
	}
	if groups[0].Dir != realDir || len(groups[0].Sessions) != 2 {
		t.Fatalf("expected merged group dir %q with 2 sessions, got %+v", realDir, groups[0])
	}
	if sessions[1].OriginalDir != lowerDir {
		t.Fatalf("expected OriginalDir preserved verbatim as %q, got %q", lowerDir, sessions[1].OriginalDir)
	}
}

func TestPrioritizeCurrentDirGroup(t *testing.T) {
	groups := []ProjectGroup{
		{Key: "/Users/demo/work/pinned-proj", Name: "pinned-proj", HasPinned: true},
		{Key: "/Users/demo/work", Name: "work"},
		{Key: "/Users/demo/work/agys", Name: "agys"},
		{Key: "", Name: "No workspace"},
	}

	// Exact match beats pinned group and moves to index 0.
	got := PrioritizeCurrentDirGroup(append([]ProjectGroup(nil), groups...), "/Users/demo/work/agys")
	if got[0].Key != "/Users/demo/work/agys" || !got[0].IsCurrentDir {
		t.Fatalf("expected exact current dir first with IsCurrentDir=true, got %+v", got[0])
	}
	if got[1].Key != "/Users/demo/work/pinned-proj" || got[1].IsCurrentDir {
		t.Fatalf("expected relative order preserved, got %+v", got[1])
	}

	// Subdirectory matches deepest ancestor (/Users/demo/work/agys, not /Users/demo/work).
	sub := PrioritizeCurrentDirGroup(append([]ProjectGroup(nil), groups...), "/Users/demo/work/agys/internal/tui")
	if sub[0].Key != "/Users/demo/work/agys" || !sub[0].IsCurrentDir {
		t.Fatalf("expected deepest ancestor match first, got %+v", sub[0])
	}

	// Unmatched or empty currentDir leaves order unchanged.
	unchanged := PrioritizeCurrentDirGroup(append([]ProjectGroup(nil), groups...), "/Users/demo/other")
	if unchanged[0].Key != "/Users/demo/work/pinned-proj" || unchanged[0].IsCurrentDir {
		t.Fatalf("expected unchanged order on miss, got %+v", unchanged)
	}
	empty := PrioritizeCurrentDirGroup(append([]ProjectGroup(nil), groups...), "")
	if empty[0].Key != "/Users/demo/work/pinned-proj" || empty[0].IsCurrentDir {
		t.Fatalf("expected unchanged order on empty dir, got %+v", empty)
	}
}
