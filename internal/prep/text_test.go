package prep

import (
	"strings"
	"testing"
)

func TestScenarioAndMarkdown(t *testing.T) {
	d := Parse("## 1. System Design: Fundamentals\n\n### Q: What is idempotency?\n\n> Same effect twice. We used **[your mechanism]** and `ON CONFLICT`.\n\n" +
		"**Scenario: The node died**\n\nIt sent, then died. What next?\n\n- one\n- two\n\n**Follow-up: And without keys?**\n\nChoose which failure is worse.\n\n### Q: Plain?\n\n> Yes.\n")
	e := d.Sections[0].Entries
	if got := e[0].Scenario(); got != "The node died" {
		t.Errorf("scenario %q", got)
	}
	if got := e[1].Scenario(); got != "" {
		t.Errorf("no scenario expected, got %q", got)
	}
	md := e[0].Markdown()
	for _, want := range []string{"**[your mechanism]**", "`ON CONFLICT`", "**Scenario: The node died**", "- two", "**Follow-up: And without keys?**", "Choose which failure is worse."} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q in:\n%s", want, md)
		}
	}
}
