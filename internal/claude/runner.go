// Package claude runs Claude Code headlessly for "Tell Claude" notes.
//
// Each run gets the planner context (from the database), the user's Claude Code
// memory (by running from Cwd), the north-star MCP tools, and the dashboard's own
// Claude Code session, resumed between runs. Claude can only propose changes.
package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/kaitou-1412/north-star/internal/store"
)

// Runner launches `claude -p` for inbox items.
type Runner struct {
	Store     *store.Store
	ClaudeBin string        // "claude"
	SelfBin   string        // absolute path of this north-star binary (serves MCP)
	DBPath    string        // passed to the MCP server
	DataDir   string        // where the MCP config file is written
	Cwd       string        // working directory for Claude (loads memory for that folder)
	Timeout   time.Duration // per run
	Log       *slog.Logger
}

var tools = []string{
	"mcp__north-star__get_today",
	"mcp__north-star__get_pipeline",
	"mcp__north-star__get_goals",
	"mcp__north-star__propose_changes",
}

const maxSessionAge = 7 * 24 * time.Hour
const maxSessionRuns = 30

type result struct {
	Type      string `json:"type"`
	Subtype   string `json:"subtype"`
	IsError   bool   `json:"is_error"`
	Result    string `json:"result"`
	SessionID string `json:"session_id"`
}

// MCPConfigPath writes (and returns) the MCP config Claude Code loads.
func (r *Runner) MCPConfigPath() (string, error) {
	cfg := map[string]any{"mcpServers": map[string]any{
		"north-star": map[string]any{"command": r.SelfBin, "args": []string{"mcp", "--db", r.DBPath}},
	}}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	p := filepath.Join(r.DataDir, "north-star.mcp.json")
	return p, os.WriteFile(p, b, 0o600)
}

// Run handles one inbox item end to end. It never returns an error: failures
// are recorded on the inbox item so the UI can show them.
func (r *Runner) Run(inboxID int64, note string) {
	ctx, cancel := context.WithTimeout(context.Background(), r.Timeout)
	defer cancel()
	sessionID, errMsg := r.run(ctx, inboxID, note)
	if err := r.Store.FinishInbox(context.Background(), inboxID, sessionID, errMsg); err != nil {
		r.Log.Error("finish inbox", "id", inboxID, "err", err)
	}
}

func (r *Runner) run(ctx context.Context, inboxID int64, note string) (string, string) {
	body, err := r.Store.Context(ctx)
	if err != nil {
		return "", "Couldn't read your context: " + err.Error()
	}
	mcpPath, err := r.MCPConfigPath()
	if err != nil {
		return "", "Couldn't write the MCP config: " + err.Error()
	}
	resume := r.sessionToResume(ctx)
	prompt := r.prompt(inboxID, note)

	res, stderr, err := r.exec(ctx, prompt, body, mcpPath, resume)
	if err != nil && resume != "" {
		// The saved session may be gone; start a fresh one.
		r.Log.Warn("resume failed, starting a new session", "session", resume, "err", err, "stderr", stderr)
		r.Store.SetSetting(context.Background(), "dashboard_session_id", "")
		res, stderr, err = r.exec(ctx, prompt, body, mcpPath, "")
	}
	if err != nil {
		if ctx.Err() != nil {
			return "", "Claude took too long and was stopped. Try again with a shorter note."
		}
		msg := strings.TrimSpace(stderr)
		if msg == "" {
			msg = err.Error()
		}
		return "", "Claude Code failed: " + truncate(msg, 300)
	}
	r.rememberSession(res.SessionID, resume)
	if res.IsError {
		return res.SessionID, "Claude Code reported an error: " + truncate(res.Result, 300)
	}
	return res.SessionID, strings.TrimSpace("Claude replied without proposing changes: " + truncate(res.Result, 300))
}

func (r *Runner) exec(ctx context.Context, prompt, system, mcpPath, resume string) (result, string, error) {
	args := []string{"-p", prompt,
		"--output-format", "json",
		"--mcp-config", mcpPath,
		"--strict-mcp-config",
		"--allowedTools", strings.Join(tools, ","),
	}
	if system != "" {
		args = append(args, "--append-system-prompt", system)
	}
	if resume != "" {
		args = append(args, "--resume", resume)
	}
	cmd := exec.CommandContext(ctx, r.ClaudeBin, args...)
	cmd.Dir = r.Cwd
	cmd.Env = cleanEnv(os.Environ())
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	start := time.Now()
	err := cmd.Run()
	r.Log.Info("claude run", "resume", resume != "", "took", time.Since(start).Round(time.Second), "err", err)
	if err != nil {
		return result{}, errb.String() + out.String(), err
	}
	var res result
	if err := json.Unmarshal(lastJSONLine(out.Bytes()), &res); err != nil {
		return result{}, out.String(), fmt.Errorf("parse claude output: %w", err)
	}
	return res, errb.String(), nil
}

// cleanEnv drops variables that mark this process as running inside another
// Claude Code session, so the child starts as a normal headless run.
func cleanEnv(env []string) []string {
	out := env[:0:0]
	for _, kv := range env {
		k := kv[:strings.IndexByte(kv, '=')+1]
		if k == "CLAUDECODE=" || strings.HasPrefix(k, "CLAUDE_CODE_ENTRYPOINT") || strings.HasPrefix(k, "CLAUDE_CODE_SSE_PORT") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func lastJSONLine(b []byte) []byte {
	lines := bytes.Split(bytes.TrimSpace(b), []byte("\n"))
	for i := len(lines) - 1; i >= 0; i-- {
		if l := bytes.TrimSpace(lines[i]); len(l) > 0 && l[0] == '{' {
			return l
		}
	}
	return bytes.TrimSpace(b)
}

func (r *Runner) sessionToResume(ctx context.Context) string {
	id, _ := r.Store.Setting(ctx, "dashboard_session_id", "")
	if id == "" {
		return ""
	}
	started, _ := r.Store.Setting(ctx, "dashboard_session_started", "")
	runs, _ := r.Store.Setting(ctx, "dashboard_session_runs", "0")
	n, _ := strconv.Atoi(runs)
	t, err := time.Parse(time.RFC3339, started)
	if err != nil || time.Since(t) > maxSessionAge || n >= maxSessionRuns {
		return "" // start fresh; context and memory carry the facts
	}
	return id
}

func (r *Runner) rememberSession(id, resumed string) {
	if id == "" {
		return
	}
	ctx := context.Background()
	if id != resumed {
		r.Store.SetSetting(ctx, "dashboard_session_id", id)
		r.Store.SetSetting(ctx, "dashboard_session_started", time.Now().Format(time.RFC3339))
		r.Store.SetSetting(ctx, "dashboard_session_runs", "1")
		return
	}
	runs, _ := r.Store.Setting(ctx, "dashboard_session_runs", "0")
	n, _ := strconv.Atoi(runs)
	r.Store.SetSetting(ctx, "dashboard_session_runs", strconv.Itoa(n+1))
}

func (r *Runner) prompt(inboxID int64, note string) string {
	now := r.Store.Now()
	return fmt.Sprintf(`You are the planner inside the North Star dashboard (inbox item %d).
Today is %s (%s), local time %s.

The user wrote:
"""
%s
"""

Do this:
1. Call get_today, get_pipeline and get_goals to see the current plan, applications and weekly progress.
2. Decide which changes would help, following the planner context in your system prompt.
3. Call propose_changes exactly once with inbox_id=%d, a one- or two-sentence rationale that names the trade-off, and the actions (an empty list is fine if nothing should change).
Do not use any other tools and do not claim anything was changed: the user reviews and applies your proposal.
Reply with one short sentence after calling propose_changes.`,
		inboxID, now.Format("2006-01-02"), now.Format("Monday"), now.Format("15:04"), note, inboxID)
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
