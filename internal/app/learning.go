package app

import (
	"sort"
	"strings"

	"github.com/kaitou-1412/north-star/internal/store"
)

// A learning path is grouped by when to do things, not by format, and the plan
// file's order is the order to follow.

// Phase is one group of a learning path.
type Phase struct {
	Key    string               `json:"key"`
	Title  string               `json:"title"`
	Note   string               `json:"note"`
	Short  string               `json:"-"`
	Items  []store.LearningItem `json:"items"`
	Proven int                  `json:"proven"`
}

var phaseText = map[string]Phase{
	"path":  {Title: "Start here, in this order", Note: "What the models can do, then how one works, then the theory behind it.", Short: "First in order"},
	"read":  {Title: "Already read", Note: "Needs its proof. It can wait until your current project is well underway.", Short: "Already read"},
	"later": {Title: "Decide after the first two books", Note: "Several overlap, so you probably won’t need them all.", Short: "Later"},
}

// LearningPhases groups items by phase, in the order the phases first appear.
func LearningPhases(items []store.LearningItem) []Phase {
	out := []Phase{}
	at := map[string]int{}
	for _, it := range items {
		i, ok := at[it.Phase]
		if !ok {
			p, known := phaseText[it.Phase]
			if !known && it.Phase != "" {
				p.Title = strings.ToUpper(it.Phase[:1]) + it.Phase[1:]
				p.Short = p.Title
			}
			p.Key = it.Phase
			i = len(out)
			at[it.Phase] = i
			out = append(out, p)
		}
		out[i].Items = append(out[i].Items, it)
		if it.Status == "done" {
			out[i].Proven++
		}
	}
	return out
}

// LearningNextItem is the first item, in path order, that isn't proven yet.
func LearningNextItem(items []store.LearningItem) *store.LearningItem {
	for i := range items {
		if items[i].Status != "done" {
			return &items[i]
		}
	}
	return nil
}

// LearningNext names the next action on a learning path.
func LearningNext(items []store.LearningItem) string {
	if len(items) == 0 {
		return "Add the courses and books for this path."
	}
	it := LearningNextItem(items)
	if it == nil {
		return "Every item is proven. Time to pick the next path."
	}
	switch it.Status {
	case "proof":
		return "Ship the proof for " + it.Title + ": " + lowerFirst(it.Project) + "."
	case "learning":
		return "Keep going with " + it.Title + "."
	}
	return "Start " + it.Title + "."
}

// LearningState is "Not started" until something beyond what was already read begins.
func LearningState(items []store.LearningItem) string {
	for _, it := range items {
		if it.Phase != "read" && it.Status != "planned" {
			return "In progress"
		}
	}
	return "Not started"
}

// LearningSegments orders item statuses done, proof, learning, planned for the progress bar.
func LearningSegments(items []store.LearningItem) []string {
	rank := map[string]int{"done": 0, "proof": 1, "learning": 2, "planned": 3}
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.Status)
	}
	sort.SliceStable(out, func(i, j int) bool { return rank[out[i]] < rank[out[j]] })
	return out
}
