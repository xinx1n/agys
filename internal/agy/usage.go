package agy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os/exec"
	"strings"
	"time"

	"github.com/xinx1n/agys/internal/i18n"
)

// UsageBucket represents a single quota window (e.g. 5h or weekly) inside a model group.
type UsageBucket struct {
	ID                string  `json:"id"`
	Name              string  `json:"name"`
	Description       string  `json:"description,omitempty"`
	Window            string  `json:"window"`
	RemainingFraction float64 `json:"remaining_fraction"`
	ResetTime         string  `json:"reset_time,omitempty"`
}

// UsageGroup represents a model family quota group returned by `agy usage --json`.
type UsageGroup struct {
	Name        string        `json:"name"`
	Description string        `json:"description,omitempty"`
	Buckets     []UsageBucket `json:"buckets"`
}

// UsageSnapshot holds the parsed output of `agy usage --json` along with fetch timestamp.
type UsageSnapshot struct {
	Groups      []UsageGroup `json:"groups"`
	Description string       `json:"description,omitempty"`
	FetchedAt   time.Time    `json:"fetched_at"`
}

type usageCLIEnvelope struct {
	Status  string `json:"status"`
	Command struct {
		Name string `json:"name"`
		Data struct {
			Description string       `json:"description"`
			Groups      []UsageGroup `json:"groups"`
		} `json:"data"`
	} `json:"command"`
}

// ParseUsageJSON parses the JSON output of `agy usage --json` (or `agy -p /usage --output-format json`).
func ParseUsageJSON(raw []byte, fetchedAt time.Time) (*UsageSnapshot, error) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil, errors.New(i18n.T("empty output from agy usage", "agy usage 返回为空"))
	}

	var env usageCLIEnvelope
	if err := json.Unmarshal([]byte(trimmed), &env); err != nil {
		start := strings.IndexByte(trimmed, '{')
		end := strings.LastIndexByte(trimmed, '}')
		if start < 0 || end <= start {
			return nil, fmt.Errorf(i18n.T("failed to parse agy usage JSON: %w", "解析 agy usage JSON 失败: %w"), err)
		}
		if err2 := json.Unmarshal([]byte(trimmed[start:end+1]), &env); err2 != nil {
			return nil, fmt.Errorf(i18n.T("failed to parse agy usage JSON: %w", "解析 agy usage JSON 失败: %w"), err2)
		}
	}

	if env.Status != "" && !strings.EqualFold(env.Status, "SUCCESS") {
		return nil, fmt.Errorf(i18n.T("agy usage returned status %s", "agy usage 返回状态 %s"), env.Status)
	}
	if len(env.Command.Data.Groups) == 0 {
		return nil, errors.New(i18n.T("no quota groups returned by agy usage", "agy usage 未返回配额分组"))
	}

	return &UsageSnapshot{
		Groups:      env.Command.Data.Groups,
		Description: env.Command.Data.Description,
		FetchedAt:   fetchedAt,
	}, nil
}

// FetchUsage queries account quota using only the official `agy usage --json` CLI
// (falling back to official `agy -p /usage --output-format json` on older CLI versions).
func FetchUsage(ctx context.Context) (*UsageSnapshot, error) {
	agyPath, err := exec.LookPath("agy")
	if err != nil {
		return nil, errors.New(i18n.T("agy command not found in PATH", "未在 PATH 中找到 agy 命令"))
	}

	out, err := exec.CommandContext(ctx, agyPath, "usage", "--json").Output()
	if err == nil {
		if snap, parseErr := ParseUsageJSON(out, time.Now()); parseErr == nil {
			return snap, nil
		}
	}

	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	// Fallback for agy < v1.5.22 where `agy usage` subcommand was not yet added.
	out2, err2 := exec.CommandContext(ctx, agyPath, "-p", "/usage", "--output-format", "json").Output()
	if err2 != nil {
		if err != nil {
			return nil, fmt.Errorf("agy usage: %w", err)
		}
		return nil, fmt.Errorf("agy -p /usage: %w", err2)
	}
	return ParseUsageJSON(out2, time.Now())
}

// RemainingPercent returns the remaining quota percentage clamped to [0, 100].
func (b UsageBucket) RemainingPercent() int {
	f := b.RemainingFraction
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	return int(math.Round(f * 100))
}

// FormatReset formats ResetTime as a concise countdown + local reset timestamp.
func (b UsageBucket) FormatReset(now time.Time) string {
	raw := strings.TrimSpace(b.ResetTime)
	if raw == "" {
		if b.RemainingPercent() >= 100 {
			return i18n.T("Full", "满额")
		}
		return "-"
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return raw
	}
	lt := t.In(now.Location())
	if !lt.After(now) {
		return i18n.T("Resetting soon", "即将重置")
	}
	d := lt.Sub(now)
	if d >= 24*time.Hour {
		days := int(d / (24 * time.Hour))
		hours := int((d % (24 * time.Hour)) / time.Hour)
		return i18n.Tf("%dd %dh · %s", "%d天%d小时 · %s", days, hours, lt.Format("01-02 15:04"))
	}
	if d >= time.Hour {
		hours := int(d / time.Hour)
		mins := int((d % time.Hour) / time.Minute)
		return fmt.Sprintf("%dh %dm · %s", hours, mins, lt.Format("15:04"))
	}
	mins := max(1, int(d/time.Minute))
	return fmt.Sprintf("%dm · %s", mins, lt.Format("15:04"))
}

// PrimaryGeminiGroup returns the primary Gemini quota group, falling back to the first group.
func (s *UsageSnapshot) PrimaryGeminiGroup() (*UsageGroup, bool) {
	if s == nil || len(s.Groups) == 0 {
		return nil, false
	}
	for i := range s.Groups {
		g := &s.Groups[i]
		if strings.Contains(strings.ToLower(g.Name), "gemini") {
			return g, true
		}
		for _, b := range g.Buckets {
			if strings.HasPrefix(strings.ToLower(b.ID), "gemini") {
				return g, true
			}
		}
	}
	return &s.Groups[0], true
}

// BucketByWindow returns the first bucket matching window (e.g. "5h" or "weekly").
func (g *UsageGroup) BucketByWindow(window string) (*UsageBucket, bool) {
	if g == nil {
		return nil, false
	}
	for i := range g.Buckets {
		if strings.EqualFold(g.Buckets[i].Window, window) {
			return &g.Buckets[i], true
		}
	}
	return nil, false
}

// GeminiSummary returns the 5h and weekly Gemini buckets and the minimum remaining percentage.
func (s *UsageSnapshot) GeminiSummary() (fiveH *UsageBucket, weekly *UsageBucket, minPct int, ok bool) {
	g, found := s.PrimaryGeminiGroup()
	if !found || len(g.Buckets) == 0 {
		return nil, nil, 0, false
	}
	if b, bOK := g.BucketByWindow("5h"); bOK {
		fiveH = b
	}
	if b, bOK := g.BucketByWindow("weekly"); bOK {
		weekly = b
	}
	if fiveH == nil && weekly == nil {
		fiveH = &g.Buckets[0]
		if len(g.Buckets) > 1 {
			weekly = &g.Buckets[1]
		}
	}

	minPct = 100
	hasAny := false
	for _, b := range []*UsageBucket{fiveH, weekly} {
		if b == nil {
			continue
		}
		hasAny = true
		if p := b.RemainingPercent(); p < minPct {
			minPct = p
		}
	}
	if !hasAny {
		return nil, nil, 0, false
	}
	return fiveH, weekly, minPct, true
}
