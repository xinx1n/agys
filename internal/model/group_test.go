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
