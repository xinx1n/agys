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
}
