package tui

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/xinx1n/agys/internal/config"
	"github.com/xinx1n/agys/internal/i18n"
)

type dirCandidate struct {
	Path   string
	Source string // "附近目录" | "磁盘目录" | "已有项目"
}

// completeFilesystemDirs reads subdirectories on disk matching rawInput,
// returning candidates and the longest common contracted prefix for Tab expansion.
func completeFilesystemDirs(rawInput string) ([]dirCandidate, string) {
	trimmed := strings.TrimSpace(rawInput)
	if trimmed == "" {
		return nil, ""
	}
	expanded := config.ExpandHome(trimmed)
	hasSlashSuffix := strings.HasSuffix(trimmed, "/") || trimmed == "~"

	var scanDir, prefix string
	if hasSlashSuffix {
		if info, err := os.Stat(expanded); err == nil && info.IsDir() {
			scanDir = filepath.Clean(expanded)
			prefix = ""
		} else {
			scanDir = filepath.Dir(filepath.Clean(expanded))
			prefix = filepath.Base(filepath.Clean(expanded))
		}
	} else {
		clean := filepath.Clean(expanded)
		scanDir = filepath.Dir(clean)
		prefix = filepath.Base(clean)
	}

	scanDir = config.CanonicalCasePath(scanDir)
	entries, err := os.ReadDir(scanDir)
	if err != nil {
		return nil, ""
	}

	lowPrefix := strings.ToLower(prefix)
	showHidden := strings.HasPrefix(prefix, ".")

	var prefixMatches []dirCandidate
	var substrMatches []dirCandidate

	for _, e := range entries {
		name := e.Name()
		if !showHidden && strings.HasPrefix(name, ".") {
			continue
		}
		isDir := e.IsDir()
		full := filepath.Join(scanDir, name)
		if !isDir && e.Type()&os.ModeSymlink != 0 {
			if info, err := os.Stat(full); err == nil && info.IsDir() {
				isDir = true
			}
		}
		if !isDir {
			continue
		}

		if prefix == "" || strings.HasPrefix(strings.ToLower(name), lowPrefix) {
			prefixMatches = append(prefixMatches, dirCandidate{Path: full, Source: i18n.T("On Disk", "磁盘目录")})
		} else if strings.Contains(strings.ToLower(name), lowPrefix) {
			substrMatches = append(substrMatches, dirCandidate{Path: full, Source: i18n.T("On Disk", "磁盘目录")})
		}
	}

	out := prefixMatches
	if len(out) == 0 {
		out = substrMatches
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Path) < strings.ToLower(out[j].Path)
	})

	if len(out) == 0 {
		return nil, ""
	}
	if len(out) == 1 {
		return out, ensureTrailingSlash(config.ContractHome(out[0].Path))
	}

	// Longest common prefix among matched paths (contracted)
	common := config.ContractHome(out[0].Path)
	for _, c := range out[1:] {
		common = commonRunePrefix(common, config.ContractHome(c.Path))
		if common == "" {
			break
		}
	}
	return out, common
}

func ensureTrailingSlash(p string) string {
	if p == "" || strings.HasSuffix(p, "/") {
		return p
	}
	return p + "/"
}

func commonRunePrefix(a, b string) string {
	ra, rb := []rune(a), []rune(b)
	n := min(len(ra), len(rb))
	i := 0
	for i < n && ra[i] == rb[i] {
		i++
	}
	return string(ra[:i])
}

// discoverNearbyDirs finds plausible renamed/moved sibling directories when missingDir no longer exists.
func discoverNearbyDirs(missingDir string, limit int) []dirCandidate {
	if strings.TrimSpace(missingDir) == "" {
		return nil
	}
	clean := filepath.Clean(missingDir)
	if info, err := os.Stat(clean); err == nil && info.IsDir() {
		return nil // Directory exists; no recovery needed.
	}

	home, _ := os.UserHomeDir()
	home = filepath.Clean(home)

	// Walk up to 4 levels to locate the nearest existing ancestor directory.
	cur := clean
	var dropped []string
	var ancestor string
	for depth := 0; depth < 4; depth++ {
		parent := filepath.Dir(cur)
		if parent == cur || parent == "/" || (home != "" && parent == filepath.Dir(home)) {
			break
		}
		dropped = append([]string{filepath.Base(cur)}, dropped...)
		if info, err := os.Stat(parent); err == nil && info.IsDir() {
			// Avoid scanning overly broad $HOME directly unless missingDir was directly under $HOME.
			if home != "" && parent == home && depth > 0 {
				break
			}
			ancestor = parent
			break
		}
		cur = parent
	}
	if ancestor == "" || len(dropped) == 0 {
		return nil
	}

	missingSeg := dropped[0]
	tailRel := ""
	if len(dropped) > 1 {
		tailRel = filepath.Join(dropped[1:]...)
	}

	entries, err := os.ReadDir(ancestor)
	if err != nil {
		return nil
	}

	type scored struct {
		path  string
		score int
	}
	var candidates []scored
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		sibPath := filepath.Join(ancestor, name)
		isDir := e.IsDir()
		if !isDir && e.Type()&os.ModeSymlink != 0 {
			if info, err := os.Stat(sibPath); err == nil && info.IsDir() {
				isDir = true
			}
		}
		if !isDir {
			continue
		}

		sc := sharedRuneScore(missingSeg, name)
		if tailRel != "" {
			withTail := filepath.Join(sibPath, tailRel)
			if info, err := os.Stat(withTail); err == nil && info.IsDir() {
				candidates = append(candidates, scored{path: withTail, score: sc + 100})
				continue
			}
		}
		candidates = append(candidates, scored{path: sibPath, score: sc})
	}

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].score != candidates[j].score {
			return candidates[i].score > candidates[j].score
		}
		return strings.ToLower(candidates[i].path) < strings.ToLower(candidates[j].path)
	})

	if limit <= 0 {
		limit = 6
	}
	out := make([]dirCandidate, 0, min(limit, len(candidates)))
	for i := 0; i < len(candidates) && i < limit; i++ {
		out = append(out, dirCandidate{Path: candidates[i].path, Source: i18n.T("Nearby", "附近目录")})
	}
	return out
}

func sharedRuneScore(a, b string) int {
	set := make(map[rune]bool)
	for _, r := range strings.ToLower(a) {
		if r != '_' && r != '-' && r != ' ' {
			set[r] = true
		}
	}
	score := 0
	for _, r := range strings.ToLower(b) {
		if set[r] {
			score++
		}
	}
	return score
}

// buildDirCandidates combines nearby sibling discovery (for missing original dirs),
// live filesystem Tab-completion matches, and existing session project directories.
func buildDirCandidates(rawInput, originalDir string, knownDirs []string) ([]dirCandidate, string) {
	seen := make(map[string]bool)
	var out []dirCandidate
	add := func(c dirCandidate) {
		clean := filepath.Clean(c.Path)
		if clean == "" || seen[clean] {
			return
		}
		seen[clean] = true
		c.Path = clean
		out = append(out, c)
	}

	trimmed := strings.TrimSpace(rawInput)
	expandedInput := config.ExpandHome(trimmed)

	// 1. If originalDir is missing and input is empty or still points at originalDir, surface nearby siblings first.
	if originalDir != "" && (trimmed == "" || expandedInput == filepath.Clean(originalDir)) {
		for _, c := range discoverNearbyDirs(originalDir, 6) {
			add(c)
		}
	}

	// 2. Live filesystem directory completion
	fsCandidates, commonPrefix := completeFilesystemDirs(rawInput)
	for _, c := range fsCandidates {
		add(c)
	}

	// 3. Known project directories filtered by input (only existing directories on disk)
	q := strings.ToLower(trimmed)
	for _, d := range knownDirs {
		if info, err := os.Stat(d); err != nil || !info.IsDir() {
			continue
		}
		if q == "" ||
			strings.Contains(strings.ToLower(d), q) ||
			strings.Contains(strings.ToLower(config.ContractHome(d)), q) {
			add(dirCandidate{Path: d, Source: i18n.T("Project", "已有项目")})
		}
	}

	return out, commonPrefix
}
