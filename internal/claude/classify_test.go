package claude

import (
	"fmt"
	"os/exec"
	"testing"
)

func TestClassify(t *testing.T) {
	cases := map[string]struct {
		err  error
		text string
	}{
		ErrNotInstalled: {fmt.Errorf("start: %w", exec.ErrNotFound), ""},
		ErrLimit:        {nil, "Claude AI usage limit reached|1766300000"},
		ErrLoggedOut:    {nil, "Invalid API key · Please run /login"},
		ErrOther:        {nil, "MCP server north-star failed to start"},
	}
	for want, c := range cases {
		if got := Classify(c.err, c.text); got != want {
			t.Errorf("%q: got %s want %s", c.text, got, want)
		}
	}
}
