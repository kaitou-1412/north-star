package usage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSaveAndLoadLimits(t *testing.T) {
	p := filepath.Join(t.TempDir(), "limits.json")
	now := time.Unix(1_000_000, 0)
	l, err := SaveLimits([]byte(`{"model":{},"rate_limits":{"five_hour":{"used_percentage":38,"resets_at":1003600},"seven_day":{"used_percentage":46,"resets_at":1300000}}}`), p, now)
	if err != nil || l == nil || l.FiveHour.UsedPercentage != 38 {
		t.Fatalf("save: %+v %v", l, err)
	}
	if got := LoadLimits(p, now); got == nil || got.SevenDay.UsedPercentage != 46 {
		t.Fatalf("load: %+v", got)
	}
	// After the 5-hour reset the session shows 0%.
	if got := LoadLimits(p, time.Unix(1_004_000, 0)); got.FiveHour.UsedPercentage != 0 {
		t.Fatalf("expired window kept: %+v", got.FiveHour)
	}
	// No rate_limits (API-key users, first turn): nothing saved, no error.
	if l, err := SaveLimits([]byte(`{"model":{}}`), filepath.Join(t.TempDir(), "x.json"), now); l != nil || err != nil {
		t.Fatalf("want nil,nil got %+v %v", l, err)
	}
}

func TestScannerDedupesAndClassifies(t *testing.T) {
	root := t.TempDir()
	proj := filepath.Join(root, "-Users-alex-chats")
	os.MkdirAll(proj, 0o755)
	log := strings.Join([]string{
		`{"type":"user","timestamp":"2026-01-04T08:00:00Z","sessionId":"s1","message":{"content":"plan my day"}}`,
		`{"type":"assistant","timestamp":"2026-01-04T08:00:05Z","sessionId":"s1","message":{"id":"m1","usage":{"input_tokens":10,"output_tokens":20,"cache_creation_input_tokens":30,"cache_read_input_tokens":1000}}}`,
		`{"type":"assistant","timestamp":"2026-01-04T08:00:06Z","sessionId":"s1","message":{"id":"m1","usage":{"input_tokens":10,"output_tokens":20,"cache_creation_input_tokens":30,"cache_read_input_tokens":1000}}}`,
		`{"type":"user","timestamp":"2026-01-04T08:00:07Z","sessionId":"s1","message":{"content":[{"type":"tool_result"}]}}`,
		`not json`,
	}, "\n")
	os.WriteFile(filepath.Join(proj, "s1.jsonl"), []byte(log), 0o644)

	sc := NewScanner(root)
	es := sc.Entries(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	var tokens int64
	prompts := 0
	for _, e := range es {
		tokens += e.Total
		if e.IsPrompt {
			prompts++
		}
	}
	if tokens != 1060 || prompts != 1 {
		t.Fatalf("tokens=%d prompts=%d (want 1060, 1)", tokens, prompts)
	}

	now := time.Date(2026, 1, 4, 9, 0, 0, 0, time.UTC)
	rep := Build(es, Inputs{Now: now, ChatProject: "-Users-alex-chats", ChatLabel: "Chats (chats)", DashboardSession: map[string]bool{}})
	if rep.HasLimits || rep.Session.Percent != nil || !strings.HasPrefix(rep.Headline, "No limit data") {
		t.Fatalf("no-limits report: %+v", rep)
	}
	if rep.Sources[0].Share != 100 {
		t.Fatalf("chat share: %+v", rep.Sources)
	}

	lim := &Limits{FiveHour: &Window{UsedPercentage: 40, ResetsAt: now.Add(2 * time.Hour).Unix()}, CapturedAt: now.Format(time.RFC3339)}
	rep = Build(es, Inputs{Now: now, Limits: lim, ChatProject: "-Users-alex-chats", ChatLabel: "Chats", DashboardSession: map[string]bool{}})
	if rep.Session.Percent == nil || *rep.Session.Percent != 40 || !strings.HasPrefix(rep.Headline, "Comfortable.") {
		t.Fatalf("limits report: %+v", rep)
	}
}

func TestEncodeProjectDir(t *testing.T) {
	if got := EncodeProjectDir("/Users/alex/Developer/General"); got != "-Users-alex-Developer-General" {
		t.Fatal(got)
	}
}
