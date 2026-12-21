package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"
)

// thoughtPrompt replaces Claude Code's default system prompt, so a thought run stays small.
const thoughtPrompt = `You write one short line for a personal dashboard: a thought for right now, for Ruban, grounded in the facts you are given. ` +
	`Plain and warm, specific and honest. No cliches, no motivational filler, no emoji, no hashtags, no quotes from famous people, no em dashes. ` +
	`One sentence, two at most, under 160 characters. Mention one or two concrete things from the facts, such as the next step, the time left, a deadline, an interview or the weather. ` +
	`Respect the hour: in the morning, help him start; in the afternoon, help him keep going; after 10 PM, favour rest, or one small step of 10 minutes or less. ` +
	`Reply with the line only.`

var spaces = regexp.MustCompile(`\s+`)

// CleanThought tidies a model's line for the UI, or reports that it isn't usable.
func CleanThought(s string) (string, error) {
	s = strings.TrimSpace(s)
	if strings.Contains(s, "\n") {
		return "", errors.New("more than one line") // usually a preamble like "Here's a line:"
	}
	s = strings.Trim(s, "\"“”'‘’ ")
	s = strings.NewReplacer(" — ", ", ", "—", ", ", " – ", " to ").Replace(s)
	s = spaces.ReplaceAllString(s, " ")
	if s == "" || len([]rune(s)) > 180 { // asked for under 160; a long reply falls back to the rules line
		return "", errors.New("no usable line")
	}
	return s, nil
}

// Thought asks Claude (Haiku, no tools, no MCP servers, no project memory) for one
// line about the moment described by facts. It runs in the data folder so no
// project instructions load, and saves no session.
func (r *Runner) Thought(ctx context.Context, facts string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()
	args := []string{"-p", facts, "--model", "haiku", "--tools", "", "--strict-mcp-config",
		"--system-prompt", thoughtPrompt, "--no-session-persistence", "--output-format", "json"}
	cmd := exec.CommandContext(ctx, r.ClaudeBin, args...)
	cmd.Dir = r.DataDir
	cmd.Env = cleanEnv(os.Environ())
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var res result
	if jerr := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &res); jerr != nil {
		if err != nil {
			return "", errors.New(strings.TrimSpace(errb.String() + " " + err.Error()))
		}
		return "", jerr
	}
	if res.IsError || err != nil {
		return "", errors.New(strings.TrimSpace(res.Result + " " + errb.String()))
	}
	return CleanThought(res.Result)
}
