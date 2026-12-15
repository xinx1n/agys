package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadOrCreateAndMatchSection(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("AGYS_CONFIG_DIR", tmp)

	cfg, cfgPath, err := LoadOrCreate()
	if err != nil {
		t.Fatalf("LoadOrCreate failed: %v", err)
	}
	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatalf("expected config file at %s: %v", cfgPath, err)
	}

	home, _ := os.UserHomeDir()
	sec, pat, ok := cfg.MatchSection(filepath.Join(home, "work", "project-a", "docs"))
	if !ok || sec.ID != "work" {
		t.Fatalf("expected work section, got ok=%v id=%s pat=%s", ok, sec.ID, pat)
	}

	// Root directory matching /** rule
	sec, _, ok = cfg.MatchSection(filepath.Join(home, "work"))
	if !ok || sec.ID != "work" {
		t.Fatalf("expected root dir to match work, got ok=%v id=%s", ok, sec.ID)
	}

	sec, _, ok = cfg.MatchSection(filepath.Join(home, "projects", "demo"))
	if !ok || sec.ID != "personal" {
		t.Fatalf("expected personal section, got ok=%v id=%s", ok, sec.ID)
	}

	added, err := cfg.AddPathRule(cfgPath, "work", "~/custom_work/**")
	if err != nil || !added {
		t.Fatalf("AddPathRule failed: added=%v err=%v", added, err)
	}
	// Duplicate add should be a no-op
	added2, err := cfg.AddPathRule(cfgPath, "work", "~/custom_work/**")
	if err != nil || added2 {
		t.Fatalf("expected duplicate AddPathRule false, got added=%v err=%v", added2, err)
	}

	// AddSection with Chinese name auto-generates unique ID
	created, err := cfg.AddSection(cfgPath, SectionConfig{Name: "学习"})
	if err != nil {
		t.Fatalf("AddSection Chinese failed: %v", err)
	}
	if created.ID != "sec-1" || created.Color == "" {
		t.Fatalf("unexpected created section: %+v", created)
	}

	// AddSection with reserved or duplicate ID fails
	if _, err := cfg.AddSection(cfgPath, SectionConfig{ID: "all", Name: "All"}); err == nil {
		t.Fatal("expected reserved ID 'all' to fail")
	}
	if _, err := cfg.AddSection(cfgPath, SectionConfig{ID: "sec-1", Name: "Dup"}); err == nil {
		t.Fatal("expected duplicate ID 'sec-1' to fail")
	}

	// DeleteSection removes it and persists
	if err := cfg.DeleteSection(cfgPath, created.ID); err != nil {
		t.Fatalf("DeleteSection failed: %v", err)
	}
	if _, ok := cfg.FindSection(created.ID); ok {
		t.Fatalf("expected section %q to be deleted", created.ID)
	}
}

func TestCanonicalCasePath(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "MixedCase", "SubDir")
	if err := os.MkdirAll(realDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	if got := CanonicalCasePath(realDir); got != realDir {
		t.Fatalf("exact path changed: got %q want %q", got, realDir)
	}

	lowerDir := filepath.Join(base, "mixedcase", "subdir")
	infoReal, err1 := os.Lstat(realDir)
	infoLower, err2 := os.Lstat(lowerDir)
	if err1 == nil && err2 == nil && os.SameFile(infoReal, infoLower) {
		// Case-insensitive filesystem (e.g. macOS APFS default).
		if got := CanonicalCasePath(lowerDir); got != realDir {
			t.Fatalf("CanonicalCasePath(%q) = %q, want %q", lowerDir, got, realDir)
		}
		missingLeaf := filepath.Join(lowerDir, "Missing_Leaf")
		wantMissing := filepath.Join(realDir, "Missing_Leaf")
		if got := CanonicalCasePath(missingLeaf); got != wantMissing {
			t.Fatalf("CanonicalCasePath missing leaf = %q, want %q", got, wantMissing)
		}
	}

	// Symlinks must NOT be dereferenced.
	linkPath := filepath.Join(base, "LinkAlias")
	if err := os.Symlink(realDir, linkPath); err == nil {
		if got := CanonicalCasePath(linkPath); got != linkPath {
			t.Fatalf("expected symlink preserved as %q, got %q", linkPath, got)
		}
	}
}
