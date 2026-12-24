package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/bmatcuk/doublestar/v4"
	"github.com/xinx1n/agys/internal/i18n"
)

// SectionColors provides a curated palette of soft accent colors for new sections.
var SectionColors = []string{
	"#60A5FA",
	"#34D399",
	"#FBBF24",
	"#A78BFA",
	"#F472B6",
	"#22D3EE",
	"#FB923C",
	"#F87171",
}

// SectionConfig defines a top-level section bucket and its directory matching rules.
type SectionConfig struct {
	ID         string   `toml:"id"`
	Name       string   `toml:"name"`
	Color      string   `toml:"color"`
	MatchPaths []string `toml:"match_paths"`
}

// Config holds user preferences and section classification rules for agys.
type Config struct {
	Language      string          `toml:"language,omitempty"` // "auto", "en", or "zh"
	DefaultSource string          `toml:"default_source"`     // "cli" or "desktop"
	CLIHome       string          `toml:"cli_home"`
	AppHome       string          `toml:"app_home"`
	OpenCommand   string          `toml:"open_command"`
	ShowUsage     *bool           `toml:"show_usage,omitempty"`
	Sections      []SectionConfig `toml:"sections"`
}

// DefaultDesktop reports whether config defaults to Desktop mode instead of CLI mode.
func (c *Config) DefaultDesktop() bool {
	if c == nil {
		return false
	}
	src := strings.ToLower(strings.TrimSpace(c.DefaultSource))
	return src == "desktop" || src == "app"
}

// UsageEnabled reports whether TopBar quota display and background usage fetch are enabled.
func (c *Config) UsageEnabled() bool {
	return c == nil || c.ShowUsage == nil || *c.ShowUsage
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

// PeekLanguage reads the language setting from an existing config.toml without creating it.
func PeekLanguage() string {
	dir, err := ConfigDir()
	if err != nil {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(dir, "config.toml"))
	if err != nil {
		return ""
	}
	var partial struct {
		Language string `toml:"language"`
	}
	if _, err := toml.Decode(string(data), &partial); err != nil {
		return ""
	}
	return partial.Language
}

// DefaultConfig returns a ready-to-use configuration tailored to common paths.
func DefaultConfig() *Config {
	return &Config{
		Language:      "auto",
		DefaultSource: "cli",
		CLIHome:       "~/.gemini/antigravity-cli",
		AppHome:       "~/.gemini/antigravity",
		OpenCommand:   "",
		Sections: []SectionConfig{
			{
				ID:    "work",
				Name:  i18n.T("Work", "工作"),
				Color: "#60A5FA",
				MatchPaths: []string{
					"~/work/**",
				},
			},
			{
				ID:    "personal",
				Name:  i18n.T("Personal", "个人"),
				Color: "#34D399",
				MatchPaths: []string{
					"~/projects/**",
					"~/.config/**",
				},
			},
			{
				ID:    "temp",
				Name:  i18n.T("Temp", "临时"),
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

// CanonicalCasePath normalizes each existing path segment to its real on-disk casing
// without dereferencing symlinks. Case folding only happens when os.SameFile confirms
// two differently cased names refer to the exact same directory entry, keeping Linux
// and case-sensitive APFS volumes strictly case-sensitive.
func CanonicalCasePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	clean := filepath.Clean(p)
	if !filepath.IsAbs(clean) || clean == string(filepath.Separator) {
		return clean
	}

	parts := strings.Split(strings.TrimPrefix(clean, string(filepath.Separator)), string(filepath.Separator))
	cur := string(filepath.Separator)
	for i, seg := range parts {
		if seg == "" {
			continue
		}
		candidate := filepath.Join(cur, seg)
		targetInfo, err := os.Lstat(candidate)
		if err != nil {
			for _, rest := range parts[i:] {
				if rest != "" {
					cur = filepath.Join(cur, rest)
				}
			}
			break
		}

		matched := seg
		if entries, err := os.ReadDir(cur); err == nil {
			exact := false
			for _, e := range entries {
				if e.Name() == seg {
					exact = true
					break
				}
			}
			if !exact {
				for _, e := range entries {
					if !strings.EqualFold(e.Name(), seg) {
						continue
					}
					if eInfo, err := os.Lstat(filepath.Join(cur, e.Name())); err == nil && os.SameFile(targetInfo, eInfo) {
						matched = e.Name()
						break
					}
				}
			}
		}
		cur = filepath.Join(cur, matched)
	}
	return cur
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

// GenerateSectionID derives a unique lowercase ASCII section ID from name.
func GenerateSectionID(name string, existing []SectionConfig) string {
	used := map[string]bool{
		"all":        true,
		"unassigned": true,
	}
	for _, s := range existing {
		used[strings.ToLower(s.ID)] = true
	}

	var sb strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
			lastDash = false
		} else if (r == '-' || r == '_' || r == ' ') && sb.Len() > 0 && !lastDash {
			sb.WriteByte('-')
			lastDash = true
		}
	}
	base := strings.Trim(sb.String(), "-")
	if base == "" {
		base = "sec"
	}
	if !used[base] && base != "sec" {
		return base
	}
	for i := 1; ; i++ {
		cand := fmt.Sprintf("%s-%d", base, i)
		if !used[cand] {
			return cand
		}
	}
}

// AddSection appends a new section to Config and persists config.toml atomically.
func (c *Config) AddSection(cfgPath string, sec SectionConfig) (SectionConfig, error) {
	sec.Name = strings.TrimSpace(sec.Name)
	if sec.Name == "" {
		return SectionConfig{}, errors.New(i18n.T("section name cannot be empty", "分区名称不能为空"))
	}
	sec.ID = strings.ToLower(strings.TrimSpace(sec.ID))
	if sec.ID == "" {
		sec.ID = GenerateSectionID(sec.Name, c.Sections)
	}
	if sec.ID == "all" || sec.ID == "unassigned" {
		return SectionConfig{}, fmt.Errorf(i18n.T("section ID %q is reserved", "分区 ID %q 为保留名称"), sec.ID)
	}
	for _, existing := range c.Sections {
		if strings.EqualFold(existing.ID, sec.ID) {
			return SectionConfig{}, fmt.Errorf(i18n.T("section ID %q already exists", "分区 ID %q 已存在"), sec.ID)
		}
	}
	sec.Color = strings.TrimSpace(sec.Color)
	if sec.Color == "" {
		sec.Color = SectionColors[len(c.Sections)%len(SectionColors)]
	}

	c.Sections = append(c.Sections, sec)
	if cfgPath != "" {
		if err := Save(c, cfgPath); err != nil {
			c.Sections = c.Sections[:len(c.Sections)-1]
			return SectionConfig{}, err
		}
	}
	return sec, nil
}

// DeleteSection removes a section by ID and persists config.toml atomically.
func (c *Config) DeleteSection(cfgPath, sectionID string) error {
	sectionID = strings.TrimSpace(sectionID)
	idx := -1
	for i, s := range c.Sections {
		if s.ID == sectionID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return fmt.Errorf(i18n.T("section not found: %s", "未找到分区: %s"), sectionID)
	}
	prev := append([]SectionConfig(nil), c.Sections...)
	c.Sections = append(c.Sections[:idx], c.Sections[idx+1:]...)
	if cfgPath != "" {
		if err := Save(c, cfgPath); err != nil {
			c.Sections = prev
			return err
		}
	}
	return nil
}
