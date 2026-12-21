// Package plan reads a project's PLAN.md (phases, chapters and their checklists)
// and ticks one checkbox in place. The file is the only record of progress.
//
// Format, the one the workflow engine and booking app plans use:
//
//	# Phase 0 — Foundation
//	## Chapter 1: Hello, Database
//	- [ ] a check that must pass
//	- [x] a check that passes
//
// A chapter is done when it has checks and every one is ticked.
package plan

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Check is one checkbox. Line is its 1-based line number in the file.
type Check struct {
	Line int    `json:"line"`
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// Chapter is a "## Chapter N: Title" section.
type Chapter struct {
	N      int     `json:"n"`
	Title  string  `json:"title"`
	Checks []Check `json:"checks"`
}

// Done reports whether every check passes (a chapter without checks is never done).
func (c Chapter) Done() bool {
	if len(c.Checks) == 0 {
		return false
	}
	for _, k := range c.Checks {
		if !k.Done {
			return false
		}
	}
	return true
}

// Phase is a "# Phase N — Title" section.
type Phase struct {
	Name     string    `json:"name"`  // "Phase 0"
	Title    string    `json:"title"` // "Foundation"
	Chapters []Chapter `json:"chapters"`
}

// Plan is a parsed PLAN.md.
type Plan struct {
	Phases []Phase `json:"phases"`
	Hash   string  `json:"hash"` // of the file's bytes, to notice edits
}

var (
	phaseRe   = regexp.MustCompile(`^# (Phase \d+)\s*[—–:-]\s*(.+)$`)
	chapterRe = regexp.MustCompile(`^## Chapter (\d+):\s*(.+)$`)
	checkRe   = regexp.MustCompile(`^(\s*[-*] \[)([ xX])(\]\s+)(.*)$`)
	fenceRe   = regexp.MustCompile("^\\s*(```|~~~)")
)

// Clean makes a title fit the UI: no Markdown code marks, and no em dashes
// (" — ADR" becomes " (ADR)", other dashes a colon).
func Clean(t string) string {
	t = strings.ReplaceAll(t, "`", "")
	t = strings.ReplaceAll(t, " — ADR", " (ADR)")
	t = strings.ReplaceAll(t, " — ", ": ")
	t = strings.ReplaceAll(t, "—", ":")
	return strings.TrimSpace(t)
}

func checkText(t string) string {
	t = strings.ReplaceAll(t, "**", "")
	t = strings.ReplaceAll(t, "`", "")
	return strings.TrimSpace(t)
}

// Parse reads the plan's structure. Checkboxes inside code fences are ignored.
func Parse(md []byte) Plan {
	sum := sha256.Sum256(md)
	p := Plan{Phases: []Phase{}, Hash: hex.EncodeToString(sum[:8])}
	var ph *Phase
	var ch *Chapter
	fenced := false
	for i, line := range strings.Split(string(md), "\n") {
		line = strings.TrimRight(line, "\r")
		if fenceRe.MatchString(line) {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		if m := phaseRe.FindStringSubmatch(line); m != nil {
			p.Phases = append(p.Phases, Phase{Name: m[1], Title: Clean(m[2]), Chapters: []Chapter{}})
			ph, ch = &p.Phases[len(p.Phases)-1], nil
			continue
		}
		if m := chapterRe.FindStringSubmatch(line); m != nil && ph != nil {
			var n int
			fmt.Sscan(m[1], &n)
			ph.Chapters = append(ph.Chapters, Chapter{N: n, Title: Clean(m[2]), Checks: []Check{}})
			ch = &ph.Chapters[len(ph.Chapters)-1]
			continue
		}
		if m := checkRe.FindStringSubmatch(line); m != nil && ch != nil {
			ch.Checks = append(ch.Checks, Check{Line: i + 1, Text: checkText(m[4]), Done: m[2] != " "})
		}
	}
	return p
}

// Load reads and parses the plan at path.
func Load(path string) (Plan, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return Plan{}, err
	}
	return Parse(b), nil
}

// Progress counts what is done.
type Progress struct {
	Chapters     int `json:"chapters"`
	ChaptersDone int `json:"chapters_done"`
	Checks       int `json:"checks"`
	ChecksDone   int `json:"checks_done"`
}

// Progress counts chapters and checks.
func (p Plan) Progress() Progress {
	var pr Progress
	for _, ph := range p.Phases {
		for _, c := range ph.Chapters {
			pr.Chapters++
			if c.Done() {
				pr.ChaptersDone++
			}
			for _, k := range c.Checks {
				pr.Checks++
				if k.Done {
					pr.ChecksDone++
				}
			}
		}
	}
	return pr
}

// Next returns the first chapter that isn't done, and its phase (nil, nil when all are done).
func (p Plan) Next() (*Phase, *Chapter) {
	for i := range p.Phases {
		for j := range p.Phases[i].Chapters {
			if !p.Phases[i].Chapters[j].Done() {
				return &p.Phases[i], &p.Phases[i].Chapters[j]
			}
		}
	}
	return nil, nil
}

// Upcoming returns up to n chapters after the next one.
func (p Plan) Upcoming(n int) []Chapter {
	out, seen := []Chapter{}, false
	_, next := p.Next()
	for _, ph := range p.Phases {
		for _, c := range ph.Chapters {
			if next != nil && c.N == next.N {
				seen = true
				continue
			}
			if seen && !c.Done() && len(out) < n {
				out = append(out, c)
			}
		}
	}
	return out
}

// ErrConflict means the file changed since the page read it: reload, don't overwrite.
var ErrConflict = errors.New("PLAN.md changed since this page loaded it; reload to see the file's version")

// SetCheck ticks or unticks the checkbox on line (1-based), but only if that line
// is still a checkbox with the expected text. Only that line changes, and the
// file is replaced atomically, keeping its permissions.
func SetCheck(path string, line int, text string, done bool) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(b), "\n")
	if line < 1 || line > len(lines) {
		return ErrConflict
	}
	cur := lines[line-1]
	cr := strings.HasSuffix(cur, "\r")
	m := checkRe.FindStringSubmatch(strings.TrimRight(cur, "\r"))
	if m == nil || checkText(m[4]) != text {
		return ErrConflict
	}
	mark := " "
	if done {
		mark = "x"
	}
	lines[line-1] = m[1] + mark + m[3] + m[4]
	if cr {
		lines[line-1] += "\r"
	}
	return writeAtomic(path, []byte(strings.Join(lines, "\n")), info.Mode().Perm())
}

func writeAtomic(path string, data []byte, perm os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// WriteAtomic replaces path's contents in one step (used for other Markdown files the app edits).
func WriteAtomic(path string, data []byte) error {
	perm := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
	}
	return writeAtomic(path, data, perm)
}
