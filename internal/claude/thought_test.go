package claude

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCleanThought(t *testing.T) {
	cases := map[string]string{
		"“Plan done with 10 min free — the uptime answer is next.”": "Plan done with 10 min free, the uptime answer is next.",
		"  Rain at four.  Stay in   and draw the design.  ":         "Rain at four. Stay in and draw the design.",
	}
	for in, want := range cases {
		if got, err := CleanThought(in); err != nil || got != want {
			t.Errorf("CleanThought(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "line one\nline two", strings.Repeat("x", 181)} {
		if _, err := CleanThought(bad); err == nil {
			t.Errorf("should refuse %q", bad[:min(20, len(bad))])
		}
	}
}

// A stand-in claude: records its arguments and answers like `claude -p --output-format json`.
func stubClaude(t *testing.T, reply string) (bin, argsFile string) {
	dir := t.TempDir()
	argsFile = filepath.Join(dir, "args")
	bin = filepath.Join(dir, "claude")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + argsFile + "\npwd >> " + argsFile + "\ncat <<'JSON'\n" + reply + "\nJSON\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return bin, argsFile
}

func TestThoughtRunsSmallAndClean(t *testing.T) {
	bin, argsFile := stubClaude(t, `{"type":"result","is_error":false,"result":"“Two down — take the 20-minute answer next.”"}`)
	data := t.TempDir()
	r := &Runner{ClaudeBin: bin, DataDir: data, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	line, err := r.Thought(context.Background(), "Now: Monday 4 PM.")
	if err != nil || line != "Two down, take the 20-minute answer next." {
		t.Fatalf("line %q err %v", line, err)
	}
	b, _ := os.ReadFile(argsFile)
	args := string(b)
	for _, want := range []string{"--model\nhaiku", "--tools\n\n", "--strict-mcp-config", "--system-prompt", "--no-session-persistence", "Now: Monday 4 PM."} {
		if !strings.Contains(args, want) {
			t.Errorf("args missing %q:\n%s", want, args)
		}
	}
	if !strings.HasSuffix(strings.TrimSpace(args), filepath.Base(data)) {
		t.Errorf("should run in the data folder, ran in: %s", args[strings.LastIndex(strings.TrimSpace(args), "\n")+1:])
	}
	if strings.Contains(args, "--mcp-config") || strings.Contains(args, "--resume") {
		t.Errorf("a thought must not load MCP servers or resume a session:\n%s", args)
	}

	bin2, _ := stubClaude(t, `{"type":"result","is_error":true,"result":"You've hit your limit · resets 7:50am"}`)
	r.ClaudeBin = bin2
	if _, err := r.Thought(context.Background(), "x"); err == nil {
		t.Error("an error result should fail")
	}
}
