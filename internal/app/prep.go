package app

import (
	"context"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/kaitou-1412/north-star/internal/prep"
	"github.com/kaitou-1412/north-star/internal/store"
)

// PrepFiles reads the prep markdown file, re-parsing only when it changes.
type PrepFiles struct {
	mu   sync.Mutex
	path string
	mod  time.Time
	size int64
	doc  prep.Doc
}

// Load returns the parsed file at path.
func (p *PrepFiles) Load(path string) (prep.Doc, error) {
	if path == "" {
		return prep.Doc{}, fmt.Errorf("no prep file set: run `north-star config prep_file /path/to/file.md`")
	}
	info, err := os.Stat(path)
	if err != nil {
		return prep.Doc{}, fmt.Errorf("couldn't read your prep file at %s", path)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.path == path && p.mod.Equal(info.ModTime()) && p.size == info.Size() {
		return p.doc, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return prep.Doc{}, fmt.Errorf("couldn't read your prep file at %s", path)
	}
	p.path, p.mod, p.size, p.doc = path, info.ModTime(), info.Size(), prep.Parse(string(b))
	return p.doc, nil
}

// ReviewState is a question's latest rating as the page needs it.
type ReviewState struct {
	ID     int64  `json:"id"`
	Rating string `json:"rating"`
	DueOn  string `json:"due_on"` // YYYY-MM-DD
	Due    bool   `json:"due"`    // due today or earlier
}

// Prep is everything the Interview prep page needs.
type Prep struct {
	Path      string                     `json:"path"`
	Doc       prep.Doc                   `json:"doc"`
	Reviews   map[string]ReviewState     `json:"reviews"`
	Practice  map[string]map[string]bool `json:"practice"`
	Today     string                     `json:"today"`
	Rateable  int                        `json:"rateable"`
	Blanks    []prep.Blank               `json:"blanks"` // answers that still need your facts
	DueCount  int                        `json:"due_count"`
	Confident int                        `json:"confident"`
}

func reviewStates(s *store.Store, latest map[string]store.Review) map[string]ReviewState {
	today := s.Today()
	out := map[string]ReviewState{}
	for id, r := range latest {
		d := r.DueOn()
		out[id] = ReviewState{ID: r.ID, Rating: r.Rating, DueOn: d, Due: d != "" && d <= today}
	}
	return out
}

// rateableIDs lists every rateable question id per section id.
func rateableIDs(d prep.Doc) map[string][]string {
	out := map[string][]string{}
	for _, sec := range d.Sections {
		for _, e := range sec.Entries {
			switch e.Kind {
			case "q":
				out[sec.ID] = append(out[sec.ID], e.ID)
			case "topic":
				for _, q := range e.Questions {
					out[sec.ID] = append(out[sec.ID], q.ID)
				}
			}
		}
	}
	return out
}

// BuildPrep assembles the Interview prep page.
func BuildPrep(ctx context.Context, s *store.Store, files *PrepFiles) (Prep, error) {
	path, _ := s.Setting(ctx, "prep_file", "")
	doc, err := files.Load(path)
	if err != nil {
		return Prep{Path: path}, err
	}
	latest, err := s.LatestReviews(ctx)
	if err != nil {
		return Prep{}, err
	}
	practice, err := s.PracticeDone(ctx)
	if err != nil {
		return Prep{}, err
	}
	p := Prep{Path: path, Doc: doc, Reviews: reviewStates(s, latest), Practice: practice, Today: s.Today(), Blanks: prep.Blanks(doc)}
	for _, ids := range rateableIDs(doc) {
		for _, id := range ids {
			p.Rateable++
			if r, ok := p.Reviews[id]; ok {
				if r.Due {
					p.DueCount++
				}
				if r.Rating == "got" {
					p.Confident++
				}
			}
		}
	}
	return p, nil
}

// prepCounts returns, per section title, how many questions are rated Got it and how many there are.
func prepCounts(ctx context.Context, s *store.Store, files *PrepFiles) (map[string][2]int, int, int) {
	out := map[string][2]int{}
	path, _ := s.Setting(ctx, "prep_file", "")
	doc, err := files.Load(path)
	if err != nil {
		return out, 0, 0
	}
	latest, _ := s.LatestReviews(ctx)
	ids := rateableIDs(doc)
	all, got := 0, 0
	for _, sec := range doc.Sections {
		n := 0
		for _, id := range ids[sec.ID] {
			if latest[id].Rating == "got" {
				n++
			}
		}
		out[sec.Title] = [2]int{n, len(ids[sec.ID])}
		all += len(ids[sec.ID])
		got += n
	}
	return out, got, all
}
