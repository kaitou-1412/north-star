package app

import (
	_ "embed"
	"fmt"
	"hash/fnv"
	"math/rand/v2"
	"strings"
)

// Quote is a thought for the day: a well-known line from a public-domain source,
// tagged by the moods it suits.
type Quote struct {
	ID    int
	Text  string
	By    string
	Moods []string
}

// MoodNames: start (beginning the day), focus, persist (behind, slow, tired), courage
// (interviews, big asks), patience (waiting, setbacks), rest (night, after a full
// day), calm (rain, a heavy day), growth (learning, the long road).
var MoodNames = []string{"start", "focus", "persist", "courage", "patience", "rest", "calm", "growth"}

//go:embed quotes.tsv
var quotesTSV string

// Quotes is the whole list, read from quotes.tsv. A quote's ID comes from its text,
// so it stays the same when the file is reordered or grows.
var Quotes = parseQuotes(quotesTSV)

func parseQuotes(tsv string) []Quote {
	var out []Quote
	seen := map[int]bool{}
	for _, line := range strings.Split(tsv, "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 3 {
			panic("quotes.tsv: want moods<TAB>quote<TAB>source: " + line)
		}
		h := fnv.New32a()
		h.Write([]byte(strings.ToLower(f[1])))
		id := int(h.Sum32() & 0x7fffffff)
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, Quote{ID: id, Text: f[1], By: f[2], Moods: strings.Split(f[0], ",")})
	}
	return out
}

// QuoteByID returns the quote with id, if there is one.
func QuoteByID(id int) (Quote, bool) {
	for _, q := range Quotes {
		if q.ID == id {
			return q, true
		}
	}
	return Quote{}, false
}

func has(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// unseen lists the quotes for mood not yet shown; once every quote for a mood has
// been shown, they all come back.
func unseen(mood string, seen map[int]bool) []Quote {
	var all, fresh []Quote
	for _, q := range Quotes {
		if has(q.Moods, mood) {
			all = append(all, q)
			if !seen[q.ID] {
				fresh = append(fresh, q)
			}
		}
	}
	if len(fresh) == 0 {
		return all
	}
	return fresh
}

// Candidates draws up to per unseen quotes from each mood, for Claude to choose from.
func Candidates(seen map[int]bool, per int, seed uint64) []Quote {
	r := rand.New(rand.NewPCG(seed, 0x9e3779b97f4a7c15))
	var out []Quote
	taken := map[int]bool{}
	for _, m := range MoodNames {
		pool := unseen(m, seen)
		r.Shuffle(len(pool), func(i, j int) { pool[i], pool[j] = pool[j], pool[i] })
		n := 0
		for _, q := range pool {
			if n == per {
				break
			}
			if !taken[q.ID] {
				taken[q.ID] = true
				out = append(out, q)
				n++
			}
		}
	}
	return out
}

// Menu numbers candidates 1..n for the prompt.
func Menu(c []Quote) string {
	var b strings.Builder
	for i, q := range c {
		fmt.Fprintf(&b, "%d. %s (%s) [%s]\n", i+1, q.Text, q.By, strings.Join(q.Moods, ", "))
	}
	return b.String()
}

// QuoteForMood picks, without Claude, an unseen quote for mood.
func QuoteForMood(mood string, seen map[int]bool, seed uint64) Quote {
	pool := unseen(mood, seen)
	if len(pool) == 0 {
		pool = Quotes
	}
	return pool[rand.New(rand.NewPCG(seed, 1)).IntN(len(pool))]
}
