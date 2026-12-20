// Package prep parses the interview prep markdown file into sections, entries
// and the questions inside them, so the app always shows the file as it is now.
//
// Rules (checked against the real file's shapes):
//   - "## N. Title" starts a section. "Contents" and "Weekly Plan" are not sections.
//   - Text between a section heading and its first "###" is the section's notes.
//   - "### heading" is an entry. A heading ending in *(prep advice …)* is a note:
//     shown, never rated.
//   - An entry whose body has "**Q: …**" lines is a deep-dive: each **Q:** is its
//     own question with its own rating. Text in *( )* after the question is a tag.
//   - An entry whose body has a "| Problem | Key idea |" table is a practice list.
//   - "> " lines are the spoken answer. "> **Tie it to your experience…**" is a
//     personal note. "**Follow-up: …**" starts a follow-up. "- **Resources:**" lists
//     resources. **[…]** is a fill-in only the user knows.
//
// IDs come from heading text, so editing an answer keeps its progress.
package prep

import (
	"regexp"
	"strings"
)

// Seg is a run of inline text: "" plain, "b" bold, "fill" a **[…]** fill-in,
// "i" italic, "code" inline code.
type Seg struct {
	T string `json:"t"`
	K string `json:"k,omitempty"`
}

// Block is a piece of an entry's body.
type Block struct {
	Type  string    `json:"type"`            // answer | notes | para | list | table
	Paras [][]Seg   `json:"paras,omitempty"` // answer, notes, para
	Items [][]Seg   `json:"items,omitempty"` // list
	Head  []string  `json:"head,omitempty"`  // table
	Rows  [][][]Seg `json:"rows,omitempty"`  // table
}

// FollowUp is a likely follow-up question with its answer.
type FollowUp struct {
	Q      string  `json:"q"`
	Blocks []Block `json:"blocks"`
}

// Content is what the reading pane shows for one question or note.
type Content struct {
	Blocks    []Block    `json:"blocks"`
	Follow    []FollowUp `json:"follow"`
	Resources []string   `json:"resources"`
}

// Question is one rateable question inside a deep-dive.
type Question struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Tag   string `json:"tag"`
	Content
}

// PracticeItem is one row of a practice list.
type PracticeItem struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Idea []Seg  `json:"idea"`
}

// Entry is one "###" heading.
type Entry struct {
	ID        string         `json:"id"`
	Kind      string         `json:"kind"` // q | advice | topic | practice | intro
	Title     string         `json:"title"`
	Tag       string         `json:"tag"`
	Content                  // q, advice, practice (blocks around the table), intro
	Questions []Question     `json:"questions,omitempty"` // topic
	Practice  []PracticeItem `json:"practice,omitempty"`  // practice
}

// Section is one "##" heading.
type Section struct {
	ID      string  `json:"id"`
	Title   string  `json:"title"`
	Entries []Entry `json:"entries"`
}

// Doc is the parsed file.
type Doc struct {
	Sections []Section `json:"sections"`
}

var (
	sectionNum = regexp.MustCompile(`^\d+\.\s*`)
	italicTag  = regexp.MustCompile(`\*\(([^)]*)\)\*`)
	nonSlug    = regexp.MustCompile(`[^a-z0-9]+`)
	inlineRe   = regexp.MustCompile("\\*\\*[^*]+?\\*\\*|`[^`]+`|\\*[^*\\s][^*]*?\\*")
)

var skipSections = map[string]bool{"contents": true, "weekly plan": true}

// Slug makes a stable id from heading text.
func Slug(s string) string {
	s = strings.ToLower(clean(s))
	s = nonSlug.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if len(s) > 80 {
		s = strings.TrimRight(s[:80], "-")
	}
	return s
}

// clean converts dashes for display (the app's style has no em dashes) and trims.
func clean(s string) string {
	s = strings.ReplaceAll(s, " — ", ", ")
	s = strings.ReplaceAll(s, "—", ", ")
	s = strings.ReplaceAll(s, " – ", " to ")
	return strings.TrimSpace(s)
}

// sentenceCase keeps the first word and acronyms, lowercases the rest: "Resume Deep-Dives" → "Resume deep-dives".
func sentenceCase(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		if isAcronym(w) {
			continue
		}
		if i == 0 {
			if parts := strings.Split(w, "-"); len(parts) > 1 {
				for j := 1; j < len(parts); j++ {
					if !isAcronym(parts[j]) {
						parts[j] = strings.ToLower(parts[j])
					}
				}
				words[i] = strings.Join(parts, "-")
			}
			continue
		}
		words[i] = strings.ToLower(w)
	}
	return strings.Join(words, " ")
}

func isAcronym(w string) bool {
	letters := 0
	for _, r := range w {
		if r >= 'a' && r <= 'z' {
			return false
		}
		if r >= 'A' && r <= 'Z' {
			letters++
		}
	}
	return letters >= 2
}

// Inline splits a line into segments.
func Inline(line string) []Seg {
	line = clean(line)
	var out []Seg
	last := 0
	for _, m := range inlineRe.FindAllStringIndex(line, -1) {
		if m[0] > last {
			out = append(out, Seg{T: line[last:m[0]]})
		}
		tok := line[m[0]:m[1]]
		switch {
		case strings.HasPrefix(tok, "**"):
			inner := tok[2 : len(tok)-2]
			if strings.HasPrefix(inner, "[") {
				out = append(out, Seg{T: inner, K: "fill"})
			} else {
				out = append(out, Seg{T: inner, K: "b"})
			}
		case strings.HasPrefix(tok, "`"):
			out = append(out, Seg{T: tok[1 : len(tok)-1], K: "code"})
		default:
			out = append(out, Seg{T: tok[1 : len(tok)-1], K: "i"})
		}
		last = m[1]
	}
	if last < len(line) {
		out = append(out, Seg{T: line[last:]})
	}
	return out
}

// splitTag pulls a trailing *(…)* tag off a heading.
func splitTag(h string) (title, tag string) {
	tag = ""
	if m := italicTag.FindStringSubmatch(h); m != nil {
		tag = strings.TrimSpace(m[1])
		h = strings.Replace(h, m[0], "", 1)
	}
	h = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(h), "Q:"))
	return clean(strings.Trim(strings.TrimSpace(h), "*")), clean(tag)
}

func tagLabel(tag string) string {
	l := strings.ToLower(tag)
	switch {
	case strings.HasPrefix(l, "your version"):
		return "Your version"
	case strings.HasPrefix(l, "prep advice"):
		return "Note for you"
	}
	return tag
}

// Parse reads the whole file.
func Parse(md string) Doc {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	doc := Doc{Sections: []Section{}}
	var sec *Section
	var intro []string
	var entryHead string
	var body []string
	flushEntry := func() {
		if sec == nil || entryHead == "" {
			return
		}
		sec.Entries = append(sec.Entries, buildEntry(sec.ID, entryHead, body))
		entryHead, body = "", nil
	}
	flushSection := func() {
		flushEntry()
		if sec != nil {
			if c := parseBlocks(intro); len(c.Blocks) > 0 {
				e := Entry{ID: sec.ID + "/about", Kind: "intro", Title: "About this section", Tag: "Note for you", Content: c}
				sec.Entries = append([]Entry{e}, sec.Entries...)
			}
			if len(sec.Entries) > 0 {
				doc.Sections = append(doc.Sections, *sec)
			}
		}
		sec, intro = nil, nil
	}
	for _, l := range lines {
		switch {
		case strings.HasPrefix(l, "## "):
			flushSection()
			title := sentenceCase(clean(sectionNum.ReplaceAllString(strings.TrimSpace(l[3:]), "")))
			title = strings.ReplaceAll(title, ", ", ": ")
			if skipSections[strings.ToLower(title)] {
				continue
			}
			sec = &Section{ID: Slug(title), Title: title}
		case strings.HasPrefix(l, "### "):
			flushEntry()
			if sec != nil {
				entryHead = strings.TrimSpace(l[4:])
			}
		case strings.HasPrefix(l, "# "):
			// file title
		default:
			if sec == nil {
				continue
			}
			if entryHead == "" {
				intro = append(intro, l)
			} else {
				body = append(body, l)
			}
		}
	}
	flushSection()
	return doc
}

func buildEntry(secID, head string, body []string) Entry {
	title, tag := splitTag(head)
	e := Entry{ID: secID + "/" + Slug(title), Title: title, Tag: tagLabel(tag), Kind: "q"}
	if strings.HasPrefix(strings.ToLower(tag), "prep advice") {
		e.Kind = "advice"
	}
	// Deep-dive: **Q: …** lines split the body into questions.
	var qStarts []int
	for i, l := range body {
		if strings.HasPrefix(strings.TrimSpace(l), "**Q:") {
			qStarts = append(qStarts, i)
		}
	}
	if len(qStarts) > 0 && e.Kind == "q" {
		e.Kind = "topic"
		e.Content = parseBlocks(body[:qStarts[0]])
		for n, start := range qStarts {
			end := len(body)
			if n+1 < len(qStarts) {
				end = qStarts[n+1]
			}
			raw := strings.TrimSpace(body[start])
			qt := strings.TrimPrefix(raw, "**Q:")
			qtag := ""
			if i := strings.Index(qt, "**"); i >= 0 {
				rest := qt[i+2:]
				qt = qt[:i]
				if m := italicTag.FindStringSubmatch(rest); m != nil {
					qtag = tagLabel(clean(m[1]))
				}
			}
			qt = clean(qt)
			e.Questions = append(e.Questions, Question{ID: e.ID + "/" + Slug(qt), Title: qt, Tag: qtag, Content: parseBlocks(body[start+1 : end])})
		}
		return e
	}
	e.Content = parseBlocks(body)
	// Practice list: a table whose first column is "Problem".
	for bi, b := range e.Blocks {
		if b.Type == "table" && len(b.Head) >= 2 && strings.EqualFold(b.Head[0], "Problem") {
			e.Kind = "practice"
			for _, r := range b.Rows {
				name := segText(r[0])
				var idea []Seg
				if len(r) > 1 {
					idea = r[1]
				}
				e.Practice = append(e.Practice, PracticeItem{ID: Slug(name), Name: name, Idea: idea})
			}
			e.Blocks = append(e.Blocks[:bi:bi], e.Blocks[bi+1:]...)
			break
		}
	}
	return e
}

func segText(s []Seg) string {
	var b strings.Builder
	for _, g := range s {
		b.WriteString(g.T)
	}
	return strings.TrimSpace(b.String())
}

// parseBlocks turns body lines into blocks, follow-ups and resources.
func parseBlocks(lines []string) Content {
	c := Content{Blocks: []Block{}, Follow: []FollowUp{}, Resources: []string{}}
	target := &c.Blocks
	i := 0
	for i < len(lines) {
		l := strings.TrimRight(lines[i], " ")
		t := strings.TrimSpace(l)
		switch {
		case t == "" || t == "---":
			i++
		case strings.HasPrefix(t, "**Follow-up:"):
			q := strings.TrimSuffix(strings.TrimPrefix(t, "**Follow-up:"), "**")
			c.Follow = append(c.Follow, FollowUp{Q: clean(q), Blocks: []Block{}})
			target = &c.Follow[len(c.Follow)-1].Blocks
			i++
		case strings.HasPrefix(t, "- **Resources:**"):
			c.Resources = append(c.Resources, splitResources(strings.TrimPrefix(t, "- **Resources:**"))...)
			i++
		case strings.HasPrefix(t, ">"):
			var group []string
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">") {
				group = append(group, strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(lines[i]), ">")))
				i++
			}
			*target = append(*target, quoteBlock(group))
		case strings.HasPrefix(t, "|"):
			var rows []string
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
				rows = append(rows, strings.TrimSpace(lines[i]))
				i++
			}
			*target = append(*target, tableBlock(rows))
		case strings.HasPrefix(t, "- ") || strings.HasPrefix(t, "* "):
			var items [][]Seg
			for i < len(lines) {
				tt := strings.TrimSpace(lines[i])
				if !(strings.HasPrefix(tt, "- ") || strings.HasPrefix(tt, "* ")) || strings.HasPrefix(tt, "- **Resources:**") {
					break
				}
				items = append(items, Inline(tt[2:]))
				i++
			}
			*target = append(*target, Block{Type: "list", Items: items})
		default:
			var para []string
			for i < len(lines) {
				tt := strings.TrimSpace(lines[i])
				if tt == "" || strings.HasPrefix(tt, ">") || strings.HasPrefix(tt, "|") || strings.HasPrefix(tt, "- ") ||
					strings.HasPrefix(tt, "**Follow-up:") || tt == "---" {
					break
				}
				para = append(para, tt)
				i++
			}
			*target = append(*target, Block{Type: "para", Paras: [][]Seg{Inline(strings.Join(para, " "))}})
		}
	}
	return c
}

func quoteBlock(group []string) Block {
	var paras []string
	cur := ""
	for _, g := range group {
		if g == "" {
			if cur != "" {
				paras = append(paras, cur)
			}
			cur = ""
			continue
		}
		if cur != "" {
			cur += " "
		}
		cur += g
	}
	if cur != "" {
		paras = append(paras, cur)
	}
	b := Block{Type: "answer"}
	if len(paras) > 0 && strings.HasPrefix(paras[0], "**Tie it to your experience") {
		b.Type = "notes"
		first := paras[0]
		if j := strings.Index(first[2:], "**"); j >= 0 {
			first = strings.TrimSpace(first[j+4:])
		}
		paras[0] = first
	}
	// Spoken answers are written in quotes; the reading pane doesn't need them.
	if n := len(paras); n > 0 && b.Type == "answer" {
		if strings.HasPrefix(paras[0], "\"") && strings.HasSuffix(paras[n-1], "\"") && strings.Count(strings.Join(paras, ""), "\"") == 2 {
			paras[0] = strings.TrimPrefix(paras[0], "\"")
			paras[n-1] = strings.TrimSuffix(paras[n-1], "\"")
		} else if strings.HasPrefix(paras[0], "\"") && n > 1 && strings.HasSuffix(paras[n-1], ".\"") {
			paras[0] = strings.TrimPrefix(paras[0], "\"")
			paras[n-1] = strings.TrimSuffix(paras[n-1], "\"")
		}
	}
	for _, p := range paras {
		if strings.TrimSpace(p) != "" {
			b.Paras = append(b.Paras, Inline(p))
		}
	}
	return b
}

func tableBlock(rows []string) Block {
	split := func(r string) []string {
		r = strings.Trim(strings.TrimSpace(r), "|")
		cells := strings.Split(r, "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		return cells
	}
	b := Block{Type: "table"}
	for i, r := range rows {
		cells := split(r)
		if i == 0 {
			for _, c := range cells {
				b.Head = append(b.Head, clean(c))
			}
			continue
		}
		if strings.Trim(strings.Join(cells, ""), "-: ") == "" {
			continue // separator row
		}
		var row [][]Seg
		for _, c := range cells {
			row = append(row, Inline(c))
		}
		b.Rows = append(b.Rows, row)
	}
	return b
}

func splitResources(s string) []string {
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "."))
	var out []string
	var cur strings.Builder
	inQuote := false
	for _, r := range s {
		switch {
		case r == '"':
			inQuote = !inQuote
		case r == ',' && !inQuote:
			if t := strings.TrimSpace(cur.String()); t != "" {
				out = append(out, clean(t))
			}
			cur.Reset()
		default:
			cur.WriteRune(r)
		}
	}
	if t := strings.TrimSpace(cur.String()); t != "" {
		out = append(out, clean(t))
	}
	return out
}

// Rateable reports how many questions in the doc can be rated.
func (d Doc) Rateable() int {
	n := 0
	for _, s := range d.Sections {
		for _, e := range s.Entries {
			switch e.Kind {
			case "q":
				n++
			case "topic":
				n += len(e.Questions)
			}
		}
	}
	return n
}
