package config

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/bmatcuk/doublestar/v4"
)

// SectionConfig defines a top-level section bucket and its directory matching rules.
type SectionConfig struct {
	ID         string   `toml:"id"`
	Name       string   `toml:"name"`
	Color      string   `toml:"color"`
	MatchPaths []string `toml:"match_paths"`
}

// Config holds user preferences and section classification rules for agys.
type Config struct {
	DefaultSource string          `toml:"default_source"` // "cli" or "all"
	CLIHome       string          `toml:"cli_home"`
	AppHome       string          `toml:"app_home"`
	OpenCommand   string          `toml:"open_command"`
	Sections      []SectionConfig `toml:"sections"`
}

// ConfigDir returns the active agys config directory, honoring AGYS_CONFIG_DIR.
func ConfigDir() (string, error) {
	if env := strings.TrimSpace(os.Getenv("AGYS_CONFIG_DIR")); env != "" {
		return ExpandHome(env), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "agys"), nil
}

// DefaultConfig returns a ready-to-use configuration tailored to common paths.
func DefaultConfig() *Config {
	return &Config{
		DefaultSource: "cli",
		CLIHome:       "~/.gemini/antigravity-cli",
		AppHome:       "~/.gemini/antigravity",
		OpenCommand:   "",
		Sections: []SectionConfig{
			{
				ID:    "work",
				Name:  "工作",
				Color: "#60A5FA",
				MatchPaths: []string{
					"~/work/**",
				},
			},
			{
				ID:    "personal",
				Name:  "个人",
				Color: "#34D399",
				MatchPaths: []string{
					"~/projects/**",
					"~/.config/**",
				},
			},
			{
				ID:    "temp",
				Name:  "临时",
				Color: "#FBBF24",
				MatchPaths: []string{
					"~/tmp/**",
					"~/temp/**",
				},
			},
		},
	}
}

// LoadOrCreate loads config.toml from ConfigDir(), creating a default file if absent.
func LoadOrCreate() (*Config, string, error) {
	dir, err := ConfigDir()
	if err != nil {
		return nil, "", err
	}
	cfgPath := filepath.Join(dir, "config.toml")

	data, err := os.ReadFile(cfgPath)
	if errors.Is(err, os.ErrNotExist) {
		cfg := DefaultConfig()
		if err := Save(cfg, cfgPath); err != nil {
			return nil, cfgPath, err
		}
		return cfg, cfgPath, nil
	}
	if err != nil {
		return nil, cfgPath, err
	}

	cfg := DefaultConfig()
	if _, err := toml.Decode(string(data), cfg); err != nil {
		return nil, cfgPath, err
	}
	if cfg.DefaultSource == "" {
		cfg.DefaultSource = "cli"
	}
	if cfg.CLIHome == "" {
		cfg.CLIHome = "~/.gemini/antigravity-cli"
	}
	if cfg.AppHome == "" {
		cfg.AppHome = "~/.gemini/antigravity"
	}
	return cfg, cfgPath, nil
}

// Save writes cfg atomically to path.
func Save(cfg *Config, path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var buf bytes.Buffer
	buf.WriteString("# agys configuration\n# Customize match_paths below or press 'g' in TUI to add a directory rule.\n\n")
	enc := toml.NewEncoder(&buf)
	if err := enc.Encode(cfg); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ExpandHome replaces a leading "~/" or "~" with the current user's home directory.
func ExpandHome(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}

// ContractHome replaces the user's home directory prefix with "~" for compact display.
func ContractHome(p string) string {
	if p == "" {
		return ""
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	cleanP := filepath.Clean(p)
	cleanHome := filepath.Clean(home)
	if cleanP == cleanHome {
		return "~"
	}
	if strings.HasPrefix(cleanP, cleanHome+string(filepath.Separator)) {
		return "~" + cleanP[len(cleanHome):]
	}
	return p
}

// MatchSection finds the first SectionConfig whose match_paths match absPath.
func (c *Config) MatchSection(absPath string) (SectionConfig, string, bool) {
	if c == nil || strings.TrimSpace(absPath) == "" {
		return SectionConfig{}, "", false
	}
	target := filepath.ToSlash(filepath.Clean(ExpandHome(absPath)))

	for _, sec := range c.Sections {
		for _, rawPattern := range sec.MatchPaths {
			pattern := filepath.ToSlash(filepath.Clean(ExpandHome(rawPattern)))
			if matchPathPattern(pattern, target) {
				return sec, rawPattern, true
			}
		}
	}
	return SectionConfig{}, "", false
}

func matchPathPattern(pattern, target string) bool {
	if ok, _ := doublestar.PathMatch(pattern, target); ok {
		return true
	}
	// If rule ends in /**, also match the root directory itself.
	if strings.HasSuffix(pattern, "/**") {
		root := strings.TrimSuffix(pattern, "/**")
		if target == root {
			return true
		}
	}
	return false
}

// FindSection looks up a configured section by ID.
func (c *Config) FindSection(id string) (SectionConfig, bool) {
	if c == nil {
		return SectionConfig{}, false
	}
	for _, sec := range c.Sections {
		if sec.ID == id {
			return sec, true
		}
	}
	return SectionConfig{}, false
}

// AddPathRule appends pattern to sectionID's match_paths if not already present and persists config.toml.
func (c *Config) AddPathRule(cfgPath, sectionID, pattern string) (bool, error) {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return false, nil
	}
	for i := range c.Sections {
		if c.Sections[i].ID == sectionID {
			for _, existing := range c.Sections[i].MatchPaths {
				if existing == pattern {
					return false, nil
				}
			}
			c.Sections[i].MatchPaths = append(c.Sections[i].MatchPaths, pattern)
			return true, Save(c, cfgPath)
		}
	}
	return false, errors.New("section not found: " + sectionID)
}
