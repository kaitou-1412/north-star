package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// pickPrompt replaces Claude Code's default system prompt, so a pick stays small.
const pickPrompt = `You choose the thought for the day on a personal dashboard. ` +
	`You get a short description of the person's day and a numbered list of quotes, each tagged with the moods it suits. ` +
	`Sense the mood of this moment (the hour, how the day is going, what is ahead, the weather) and choose the one quote whose feeling fits it best. ` +
	`The quote is not about their tasks; it should simply feel right for now. Reply with the number only.`

var firstNumber = regexp.MustCompile(`\d+`)

// PickQuote asks Claude (Haiku, no tools, no MCP servers, no project memory) which
// quote in menu best suits the moment described by facts, and returns its number.
// It runs in the data folder so no project instructions load, and saves no session.
func (r *Runner) PickQuote(ctx context.Context, facts, menu string) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 75*time.Second)
	defer cancel()
	prompt := "The day so far:\n" + facts + "\n\nQuotes:\n" + menu
	args := []string{"-p", prompt, "--model", "haiku", "--tools", "", "--strict-mcp-config",
		"--system-prompt", pickPrompt, "--no-session-persistence", "--output-format", "json"}
	cmd := exec.CommandContext(ctx, r.ClaudeBin, args...)
	cmd.Dir = r.DataDir
	cmd.Env = cleanEnv(os.Environ())
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var res result
	if jerr := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &res); jerr != nil {
		if err != nil {
			return 0, errors.New(strings.TrimSpace(errb.String() + " " + err.Error()))
		}
		return 0, jerr
	}
	if res.IsError || err != nil {
		return 0, errors.New(strings.TrimSpace(res.Result + " " + errb.String()))
	}
	n, perr := strconv.Atoi(firstNumber.FindString(res.Result))
	if perr != nil {
		return 0, fmt.Errorf("no number in %q", res.Result)
	}
	return n, nil
}
