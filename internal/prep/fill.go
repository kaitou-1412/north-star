package prep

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
