package claude

import (
	"fmt"
	"io/fs"
	"os/exec"
	"testing"
)

// The texts are Claude Code's own wording (read from the 2.1.353 binary), plus
// older wording that still has to work.
func TestClassify(t *testing.T) {
	cases := []struct {
		want string
		err  error
		text string
	}{
		{ErrNotInstalled, fmt.Errorf("start: %w", exec.ErrNotFound), ""},
		{ErrNotInstalled, &fs.PathError{Op: "fork/exec", Path: "/opt/claude", Err: fs.ErrNotExist}, ""},

		{ErrLimit, nil, "You've hit your limit · resets 7:50am (Asia/Calcutta)"},
		{ErrLimit, nil, "You've hit your session limit · resets 7:50am"},
		{ErrLimit, nil, "You've hit your usage limit"},
		{ErrLimit, nil, "You've hit your monthly spend limit. See Usage in Settings"},
		{ErrLimit, nil, "Usage limit reached"},
		{ErrLimit, nil, "Claude AI usage limit reached|1766300000"},

		{ErrLoggedOut, nil, "Not logged in · Please run /login"},
		{ErrLoggedOut, nil, "Login expired · Please run /login"},
		{ErrLoggedOut, nil, "OAuth token revoked · Please run /login"},
		{ErrLoggedOut, nil, "Session expired. Please run /login to sign in again."},
		{ErrLoggedOut, nil, "Not signed in to claude.ai. Run /login with your claude.ai account and try again."},
		{ErrLoggedOut, nil, "Invalid API key · Fix external API key"},
		{ErrLoggedOut, nil, "OAuth access token is invalid"},
		{ErrLoggedOut, nil, "Invalid bearer token"},

		{ErrOther, nil, "MCP server north-star failed to start"},
		{ErrOther, nil, "Context limit reached"}, // a long conversation, not the plan's limit
	}
	for _, c := range cases {
		if got := Classify(c.err, c.text); got != c.want {
			t.Errorf("%q: got %s want %s", c.text, got, c.want)
		}
	}
}
