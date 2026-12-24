package prep

import "strings"

const scenarioMark = "Scenario: "

// Scenario is the title of the scenario that opens a question ("**Scenario: …**"), if it has one.
func (c Content) Scenario() string {
	for _, b := range c.Blocks {
		for _, p := range b.Paras {
			if len(p) > 0 && p[0].K == "b" && strings.HasPrefix(p[0].T, scenarioMark) {
				return strings.TrimSpace(strings.TrimPrefix(p[0].T, scenarioMark))
			}
		}
	}
	return ""
}

func segMarkdown(segs []Seg) string {
	var b strings.Builder
	for _, s := range segs {
		switch s.K {
		case "b", "fill":
			b.WriteString("**" + s.T + "**")
		case "code":
			b.WriteString("`" + s.T + "`")
		default:
			b.WriteString(s.T)
		}
	}
	return b.String()
}

func blocksText(bs []Block) string {
	var out []string
	for _, b := range bs {
		for _, p := range b.Paras {
			out = append(out, segMarkdown(p))
		}
		var items []string
		for _, it := range b.Items {
			items = append(items, "- "+segMarkdown(it))
		}
		if len(b.Head) > 0 {
			items = append(items, strings.Join(b.Head, " | "))
		}
		for _, r := range b.Rows {
			cells := make([]string, len(r))
			for i, c := range r {
				cells[i] = segMarkdown(c)
			}
			items = append(items, strings.Join(cells, " | "))
		}
		if len(items) > 0 {
			out = append(out, strings.Join(items, "\n"))
		}
	}
	return strings.Join(out, "\n\n")
}

// Markdown renders a question's answer, scenario and follow-ups as plain Markdown.
func (c Content) Markdown() string {
	out := []string{blocksText(c.Blocks)}
	for _, f := range c.Follow {
		out = append(out, "**Follow-up: "+f.Q+"**\n\n"+blocksText(f.Blocks))
	}
	return strings.TrimSpace(strings.Join(out, "\n\n"))
}
