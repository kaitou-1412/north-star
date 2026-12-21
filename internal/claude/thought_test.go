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

func TestPickQuoteRunsSmall(t *testing.T) {
	bin, argsFile := stubClaude(t, `{"type":"result","is_error":false,"result":"7"}`)
	data := t.TempDir()
	r := &Runner{ClaudeBin: bin, DataDir: data, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	n, err := r.PickQuote(context.Background(), "Now: Monday 4 PM.", "1. Well begun is half done. (Aristotle) [start]\n")
	if err != nil || n != 7 {
		t.Fatalf("n %d err %v", n, err)
	}
	b, _ := os.ReadFile(argsFile)
	args := string(b)
	for _, want := range []string{"--model\nhaiku", "--tools\n\n", "--strict-mcp-config", "--system-prompt", "--no-session-persistence", "Now: Monday 4 PM.", "Well begun"} {
		if !strings.Contains(args, want) {
			t.Errorf("args missing %q:\n%s", want, args)
		}
	}
	if !strings.HasSuffix(strings.TrimSpace(args), filepath.Base(data)) {
		t.Error("should run in the data folder")
	}
	if strings.Contains(args, "--mcp-config") || strings.Contains(args, "--resume") {
		t.Errorf("a pick must not load MCP servers or resume a session:\n%s", args)
	}

	r.ClaudeBin, _ = stubClaude(t, `{"type":"result","is_error":false,"result":"Number 12 fits best."}`)
	if n, err := r.PickQuote(context.Background(), "x", "y"); err != nil || n != 12 {
		t.Errorf("chatty reply: %d %v", n, err)
	}
	r.ClaudeBin, _ = stubClaude(t, `{"type":"result","is_error":false,"result":"The one about rain."}`)
	if _, err := r.PickQuote(context.Background(), "x", "y"); err == nil {
		t.Error("no number should fail")
	}
	r.ClaudeBin, _ = stubClaude(t, `{"type":"result","is_error":true,"result":"You've hit your limit · resets 7:50am"}`)
	if _, err := r.PickQuote(context.Background(), "x", "y"); err == nil {
		t.Error("an error result should fail")
	}
}
