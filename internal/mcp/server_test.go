package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kaitou-1412/north-star/internal/store"
)

func TestHandshakeListAndPropose(t *testing.T) {
	ctx := context.Background()
	s, err := store.Open(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	now := time.Date(2026, 1, 4, 9, 0, 0, 0, time.Local)
	s.Now = func() time.Time { return now }
	if err := s.SeedFromFile(ctx, "../../testdata/sample-seed.json"); err != nil {
		t.Fatal(err)
	}
	id, _ := s.CreateInbox(ctx, "test")

	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_today","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"propose_changes","arguments":{"inbox_id":` + jsonInt(id) + `,"rationale":"Keep it light.","actions":[{"type":"log_metric","summary":"Log 1 DSA problem","key":"dsa","value":1}]}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"nope"}`,
	}, "\n")
	var out bytes.Buffer
	if err := (&Server{Store: s, Version: "test"}).Serve(ctx, strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 {
		t.Fatalf("want 5 responses (no reply to the notification), got %d:\n%s", len(lines), out.String())
	}
	var list struct {
		Result struct{ Tools []struct{ Name string } } `json:"result"`
	}
	json.Unmarshal([]byte(lines[1]), &list)
	if len(list.Result.Tools) != 5 {
		t.Fatalf("tools/list: %s", lines[1])
	}
	if !strings.Contains(lines[2], "LeetCode daily question") {
		t.Fatalf("get_today: %s", lines[2])
	}
	if strings.Contains(lines[3], `"isError":true`) {
		t.Fatalf("propose_changes failed: %s", lines[3])
	}
	if !strings.Contains(lines[4], "-32601") {
		t.Fatalf("unknown method: %s", lines[4])
	}
	it, _ := s.Inbox(ctx, id)
	if it.Status != "ready" || len(it.Proposals) != 1 {
		t.Fatalf("inbox after propose: %+v", it)
	}
}

func jsonInt(n int64) string { b, _ := json.Marshal(n); return string(b) }

func TestDrillFromPromptToRatingAndUndo(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.SeedFromFile(ctx, "../../testdata/sample-seed.json"); err != nil {
		t.Fatal(err)
	}
	srv := &Server{Store: s}
	if _, err := srv.call(ctx, "get_prep", nil); err == nil {
		t.Error("without a prep file get_prep should say so")
	}
	bank := filepath.Join(dir, "prep.md")
	os.WriteFile(bank, []byte("## 1. System Design\n\n### Q: What is idempotency?\n\n> Same.\n\n**Scenario: The node died**\n\nWhat next?\n"), 0o600)
	s.SetSetting(ctx, "prep_file", bank)

	get := func(args string) string {
		out, err := srv.call(ctx, "get_prep", json.RawMessage(args))
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(out)
		return string(b)
	}
	if got := get(`{}`); !strings.Contains(got, `"scenario":"The node died"`) {
		t.Fatalf("overview: %s", got)
	}
	const id = "system-design/what-is-idempotency"
	if got := get(`{"query":"node died"}`); !strings.Contains(got, id) {
		t.Fatalf("query: %s", got)
	}
	if got := get(`{"id":"` + id + `"}`); !strings.Contains(got, "What next?") {
		t.Fatalf("read: %s", got)
	}

	propose := func(entry, rating string) error {
		_, err := srv.call(ctx, "propose_changes", json.RawMessage(`{"note":"Drill","rationale":"Done.","actions":[{"type":"rate_question","summary":"Rate it","entry_id":"`+entry+`","rating":"`+rating+`","gap":"mixed up a transaction and an API call"}]}`))
		return err
	}
	if propose("made-up", "shaky") == nil || propose(id, "great") == nil {
		t.Fatal("an unknown question or rating should be refused")
	}
	if err := propose(id, "shaky"); err != nil {
		t.Fatal(err)
	}
	if r, _ := s.LatestReviews(ctx); len(r) != 0 {
		t.Fatal("nothing is rated before the user approves")
	}
	it, _ := s.LatestOpenInbox(ctx)
	if err := s.ApplyInbox(ctx, it.ID, []int{0}); err != nil {
		t.Fatal(err)
	}
	if got := get(`{}`); !strings.Contains(got, "mixed up a transaction") {
		t.Fatalf("the gap should be open: %s", got)
	}
	if err := s.UndoInbox(ctx, it.ID); err != nil {
		t.Fatal(err)
	}
	if r, _ := s.LatestReviews(ctx); len(r) != 0 {
		t.Errorf("undo should remove the rating: %+v", r)
	}
}
