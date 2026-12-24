package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xinx1n/agys/internal/i18n"
)

func TestCompleteFilesystemDirs(t *testing.T) {
	root := t.TempDir()
	_ = os.MkdirAll(filepath.Join(root, "alpha-one", "sub"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "alpha-two"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "中文目录"), 0o755)

	// 1. Trailing slash lists all subdirectories
	cands, common := completeFilesystemDirs(root + "/")
	if len(cands) != 3 {
		t.Fatalf("expected 3 subdirs, got %d (%+v)", len(cands), cands)
	}
	if !strings.HasPrefix(common, root) {
		t.Fatalf("expected common prefix under %q, got %q", root, common)
	}

	// 2. Prefix match returns matching subdirs and common prefix
	cands2, common2 := completeFilesystemDirs(filepath.Join(root, "alpha"))
	if len(cands2) != 2 {
		t.Fatalf("expected 2 alpha* subdirs, got %d", len(cands2))
	}
	if !strings.HasSuffix(common2, "alpha-") {
		t.Fatalf("expected common prefix ending in 'alpha-', got %q", common2)
	}

	// 3. Chinese partial match works
	cands3, _ := completeFilesystemDirs(filepath.Join(root, "中文"))
	if len(cands3) != 1 || filepath.Base(cands3[0].Path) != "中文目录" {
		t.Fatalf("expected 中文目录 match, got %+v", cands3)
	}
}

func TestDiscoverNearbyDirsForRenamedProject(t *testing.T) {
	root := t.TempDir()
	jobDir := filepath.Join(root, "work")
	renamed := filepath.Join(jobDir, "202608_数据分析平台重构", "agent")
	other := filepath.Join(jobDir, "202607_其他项目")
	_ = os.MkdirAll(renamed, 0o755)
	_ = os.MkdirAll(other, 0o755)

	missing := filepath.Join(jobDir, "20260811_客户数据分析与报表平台重构", "agent")
	cands := discoverNearbyDirs(missing, 6)
	if len(cands) == 0 {
		t.Fatal("expected nearby sibling candidates for missing renamed dir")
	}
	if cands[0].Path != renamed {
		t.Fatalf("expected renamed path %q as top candidate, got %+v", renamed, cands)
	}
	if cands[0].Source != i18n.T("Nearby", "附近目录") {
		t.Fatalf("expected source '附近目录', got %q", cands[0].Source)
	}
}

func TestBuildDirCandidatesExcludesMissingKnownDirs(t *testing.T) {
	root := t.TempDir()
	existingDir := filepath.Join(root, "existing-proj")
	missingDir := filepath.Join(root, "deleted-proj")
	regularFile := filepath.Join(root, "not-a-dir.txt")
	_ = os.MkdirAll(existingDir, 0o755)
	_ = os.WriteFile(regularFile, []byte("hi"), 0o644)

	cands, _ := buildDirCandidates("", "", []string{existingDir, missingDir, regularFile})
	if len(cands) != 1 || cands[0].Path != existingDir {
		t.Fatalf("expected only existingDir %q, got %+v", existingDir, cands)
	}
	if cands[0].Source != i18n.T("Project", "已有项目") {
		t.Fatalf("expected source '已有项目', got %q", cands[0].Source)
	}
}
