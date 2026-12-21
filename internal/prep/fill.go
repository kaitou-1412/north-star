package prep

import (
	"errors"
	"regexp"
	"strings"
)

// Blank is a question whose answer still holds **[…]** fill-ins only the user knows.
type Blank struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Section      string   `json:"section"`
	Placeholders []string `json:"placeholders"` // the text inside each **[…]**, brackets included
}

func contentFills(c Content) []string {
	out := []string{}
	add := func(segs []Seg) {
		for _, g := range segs {
			if g.K == "fill" {
				out = append(out, g.T)
			}
		}
	}
	var blocks func([]Block)
	blocks = func(bs []Block) {
		for _, b := range bs {
			for _, p := range b.Paras {
				add(p)
			}
			for _, it := range b.Items {
				add(it)
			}
			for _, r := range b.Rows {
				for _, cell := range r {
					add(cell)
				}
			}
		}
	}
	blocks(c.Blocks)
	for _, f := range c.Follow {
		blocks(f.Blocks)
	}
	return out
}

// Blanks lists every question with fill-ins, in file order.
func Blanks(d Doc) []Blank {
	out := []Blank{}
	for _, s := range d.Sections {
		for _, e := range s.Entries {
			switch e.Kind {
			case "q":
				if f := contentFills(e.Content); len(f) > 0 {
					out = append(out, Blank{ID: e.ID, Title: e.Title, Section: s.Title, Placeholders: f})
				}
			case "topic":
				for _, q := range e.Questions {
					if f := contentFills(q.Content); len(f) > 0 {
						out = append(out, Blank{ID: q.ID, Title: q.Title, Section: s.Title + " · " + e.Title, Placeholders: f})
					}
				}
			}
		}
	}
	return out
}

// ErrBlankGone means the placeholder isn't in that question any more (the file was edited): reload.
var ErrBlankGone = errors.New("that blank isn't in the prep file any more; reload to see the file's version")

var headRe = regexp.MustCompile(`^(#{2,4} |\*\*Q:)`)

var fillRe = regexp.MustCompile(`\*\*\[[^\]]*\]\*\*`)

func norm(s string) string {
	s = clean(s)
	s = regexp.MustCompile(`\*\([^)]*\)\*`).ReplaceAllString(s, "")
	s = strings.NewReplacer("**", "", "Q:", "", "#", "", "`", "").Replace(s)
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

// FillIn replaces the **[placeholder]** inside the question titled title with text,
// touching nothing else in the file. The question's block runs from its heading
// to the next heading or **Q:** line.
func FillIn(md, title, placeholder, text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return md, errors.New("write something first")
	}
	lines := strings.Split(md, "\n")
	want := norm(title)
	start := -1
	for i, l := range lines {
		if headRe.MatchString(l) {
			if h := norm(l); h == want || strings.HasPrefix(h, want) {
				start = i
				break
			}
		}
	}
	if start < 0 {
		return md, ErrBlankGone
	}
	end := len(lines)
	for i := start + 1; i < len(lines); i++ {
		if headRe.MatchString(lines[i]) {
			end = i
			break
		}
	}
	// The parser shows text through clean(), which rewrites dashes, so compare each
	// raw **[…]** token in its cleaned form, then replace the raw token itself.
	want2 := clean("**" + placeholder + "**")
	for i := start; i < end; i++ {
		for _, m := range fillRe.FindAllStringIndex(lines[i], -1) {
			if clean(lines[i][m[0]:m[1]]) == want2 {
				lines[i] = lines[i][:m[0]] + text + lines[i][m[1]:]
				return strings.Join(lines, "\n"), nil
			}
		}
	}
	return md, ErrBlankGone
}
