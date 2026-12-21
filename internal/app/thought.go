package app

import "time"

// Thought is a short line for one part of the day.
type Thought struct {
	Label string `json:"label"`
	Text  string `json:"text"`
	By    string `json:"by"`
}

// Lines from public-domain works (old translations where translated). The same one
// stays all slot long; it changes with the day.
var thoughts = map[string][]Thought{
	"morning": {
		{Text: "Hold every hour in your grasp. Lay hold of to-day’s task, and you will not need to depend so much upon to-morrow’s.", By: "Seneca, Letters to Lucilius, I (tr. Gummere)"},
		{Text: "In the morning when thou risest unwillingly, let this thought be present: I am rising to the work of a human being.", By: "Marcus Aurelius, Meditations, V (tr. Long)"},
		{Text: "Begin at once to live, and count each separate day as a separate life.", By: "Seneca, Letters to Lucilius, CI (tr. Gummere)"},
		{Text: "Write it on your heart that every day is the best day in the year.", By: "Ralph Waldo Emerson, Society and Solitude"},
		{Text: "Well begun is half done.", By: "Aristotle, Politics"},
	},
	"afternoon": {
		{Text: "It is not enough to be busy; so are the ants. The question is: What are we busy about?", By: "Henry David Thoreau, letter, 1857"},
		{Text: "Nothing will ever be attempted, if all possible objections must be first overcome.", By: "Samuel Johnson, Rasselas"},
		{Text: "Even by the falling of water-drops a water-pot is filled.", By: "The Dhammapada, 122 (tr. Müller)"},
		{Text: "Confine thyself to the present.", By: "Marcus Aurelius, Meditations, VII (tr. Long)"},
		{Text: "What we hope ever to do with ease, we must learn first to do with diligence.", By: "Samuel Johnson"},
	},
	"night": {
		{Text: "Finish each day and be done with it. You have done what you could.", By: "Ralph Waldo Emerson"},
		{Text: "Tomorrow is a new day; begin it well and serenely.", By: "Ralph Waldo Emerson"},
		{Text: "Rest is not idleness.", By: "John Lubbock, The Use of Life"},
		{Text: "The bow too tensely strung is easily broken.", By: "Publilius Syrus, Sentences"},
	},
}

// ThoughtFor picks the line for now: morning until 1 PM, the afternoon slump until 7 PM, then night.
func ThoughtFor(now time.Time) Thought {
	slot, label := "night", "For tonight"
	switch h := now.Hour(); {
	case h >= 5 && h < 13:
		slot, label = "morning", "Thought for the morning"
	case h >= 13 && h < 19:
		slot, label = "afternoon", "For the afternoon slump"
	}
	list := thoughts[slot]
	t := list[now.YearDay()%len(list)]
	t.Label = label
	return t
}
