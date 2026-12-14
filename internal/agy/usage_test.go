package agy

import (
	"testing"
	"time"

	"github.com/xinx1n/agys/internal/i18n"
)

func TestParseUsageJSONAndGeminiSummary(t *testing.T) {
	const payload = `{
		"conversation_id": "",
		"status": "SUCCESS",
		"duration_seconds": 0,
		"num_turns": 0,
		"command": {
			"name": "usage",
			"data": {
				"description": "Within each group, models share a weekly limit and a 5-hour limit.",
				"groups": [
					{
						"name": "Gemini Models",
						"description": "Models within this group: Gemini 4 Neon, Gemini 4 Carbon",
						"buckets": [
							{
								"id": "gemini-weekly",
								"name": "Weekly Limit Remaining",
								"window": "weekly",
								"remaining_fraction": 0.189683,
								"reset_time": "2026-12-14T03:22:53Z"
							},
							{
								"id": "gemini-5h",
								"name": "Five Hour Limit Remaining",
								"window": "5h",
								"remaining_fraction": 0.813155,
								"reset_time": "2026-12-11T11:29:31Z"
							}
						]
					},
					{
						"name": "Claude and GPT models",
						"description": "Models within this group: Claude Opus 5.5, Claude Sonnet 5.5",
						"buckets": [
							{
								"id": "3p-weekly",
								"name": "Weekly Limit Remaining",
								"window": "weekly",
								"remaining_fraction": 1
							},
							{
								"id": "3p-5h",
								"name": "Five Hour Limit Remaining",
								"window": "5h",
								"remaining_fraction": 1
							}
						]
					}
				]
			}
		}
	}`

	fetched := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)
	snap, err := ParseUsageJSON([]byte("some warning line\n"+payload), fetched)
	if err != nil {
		t.Fatalf("ParseUsageJSON failed: %v", err)
	}
	if len(snap.Groups) != 2 {
		t.Fatalf("expected 2 groups, got %d", len(snap.Groups))
	}

	fiveH, weekly, minPct, ok := snap.GeminiSummary()
	if !ok {
		t.Fatalf("expected GeminiSummary ok")
	}
	if fiveH == nil || fiveH.RemainingPercent() != 81 {
		t.Fatalf("expected 5h 81%%, got %+v", fiveH)
	}
	if weekly == nil || weekly.RemainingPercent() != 19 {
		t.Fatalf("expected weekly 19%%, got %+v", weekly)
	}
	if minPct != 19 {
		t.Fatalf("expected minPct 19, got %d", minPct)
	}
}

func TestParseUsageJSONErrors(t *testing.T) {
	if _, err := ParseUsageJSON([]byte("   "), time.Now()); err == nil {
		t.Fatal("expected error for empty payload")
	}
	if _, err := ParseUsageJSON([]byte(`{"status":"FAILED","command":{"data":{"groups":[]}}}`), time.Now()); err == nil {
		t.Fatal("expected error for FAILED status")
	}
	if _, err := ParseUsageJSON([]byte(`{"status":"SUCCESS","command":{"data":{"groups":[]}}}`), time.Now()); err == nil {
		t.Fatal("expected error for empty groups")
	}
}

func TestUsageBucketFormatReset(t *testing.T) {
	prev := i18n.Current()
	i18n.Set(i18n.LangEN)
	t.Cleanup(func() { i18n.Set(prev) })

	now := time.Date(2026, 12, 11, 9, 0, 0, 0, time.UTC)

	full := UsageBucket{RemainingFraction: 1}
	if got := full.FormatReset(now); got != "Full" {
		t.Fatalf("expected Full, got %q", got)
	}

	soon := UsageBucket{RemainingFraction: 0.5, ResetTime: "2026-12-11T09:25:00Z"}
	if got := soon.FormatReset(now); got != "25m · 09:25" {
		t.Fatalf("expected '25m · 09:25', got %q", got)
	}

	hours := UsageBucket{RemainingFraction: 0.8, ResetTime: "2026-12-11T11:30:00Z"}
	if got := hours.FormatReset(now); got != "2h 30m · 11:30" {
		t.Fatalf("expected '2h 30m · 11:30', got %q", got)
	}

	days := UsageBucket{RemainingFraction: 0.2, ResetTime: "2026-12-14T03:22:00Z"}
	if got := days.FormatReset(now); got != "2d 18h · 12-14 03:22" {
		t.Fatalf("expected '2d 18h · 12-14 03:22', got %q", got)
	}
}
