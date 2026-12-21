package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/kaitou-1412/north-star/internal/store"
)

// WeatherNow is what the thought needs from the forecast.
type WeatherNow struct {
	City string
	Temp float64
	Lo   float64
	Sky  string
	Tip  string
	Rain bool
}

// Moment is a snapshot of the day for the thought: the facts Claude writes from, a
// key that changes only when the moment meaningfully changes, and a line written
// from rules for when Claude isn't used.
type Moment struct {
	Key   string
	Slot  string // date|morning, date|afternoon, date|night
	Label string // This morning | This afternoon | Tonight
	Facts string
	Rules string
}

func slotOf(h int) (string, string) {
	switch {
	case h >= 5 && h < 13:
		return "morning", "This morning"
	case h >= 13 && h < 19:
		return "afternoon", "This afternoon"
	}
	return "night", "Tonight"
}

// BuildMoment gathers the day's facts: time, plan progress, spare time, the next
// backlog step, what's due or coming up, interviews, weekly pace, the goal deadline
// and the weather.
func BuildMoment(ctx context.Context, s *store.Store, files *PrepFiles, wx *WeatherNow) (Moment, error) {
	now := s.Now()
	h, err := BuildHome(ctx, s, files)
	if err != nil {
		return Moment{}, err
	}
	slot, label := slotOf(now.Hour())
	m := Moment{Slot: s.Today() + "|" + slot, Label: label}
	var f []string
	f = append(f, fmt.Sprintf("Now: %s, %s (%s).", now.Format("Monday 2 Jan"), now.Format("3:04 PM"), slot))

	bucket := "none"
	switch {
	case h.Total == 0:
		f = append(f, "Today's plan: nothing planned yet.")
	case h.Next == nil:
		bucket = "done"
		f = append(f, fmt.Sprintf("Today's plan: all %d tasks done; %s of free time left.", h.Total, FormatMinutes(h.SpareMin)))
	default:
		bucket = "mid"
		if h.DoneCount == 0 {
			bucket = "start"
		}
		f = append(f, fmt.Sprintf("Today's plan: %d of %d done; next up: %s (%s); %s of work left and %s free.",
			h.DoneCount, h.Total, h.Next.Title, h.Next.Est, FormatMinutes(h.LeftMin), FormatMinutes(h.FreeMin)))
	}
	var top *Step
	if len(h.Backlog) > 0 {
		top = &h.Backlog[0]
		f = append(f, fmt.Sprintf("Best next step from the backlog: %s (%s), moves %s, because: %s.", top.Title, top.Est, top.Goal, strings.ToLower(top.Why)))
	}

	apps, _ := s.Applications(ctx)
	today, tomorrow := s.Today(), now.AddDate(0, 0, 1).Format("2006-01-02")
	var due, interviews []string
	for _, a := range apps {
		if a.Stage == "interviewing" {
			iv := a.Company
			if a.NextAction != "" {
				iv += " (next: " + lowerFirst(a.NextAction) + ")"
			}
			interviews = append(interviews, iv)
		}
		if a.NextAction != "" && (a.NextDate == today || a.NextDate == tomorrow) {
			when := "today"
			if a.NextDate == tomorrow {
				when = "tomorrow"
			}
			due = append(due, a.Company+": "+lowerFirst(a.NextAction)+", due "+when)
		}
	}
	if len(due) > 0 {
		f = append(f, "Due soon: "+strings.Join(due, "; ")+".")
	}
	if len(interviews) > 0 {
		f = append(f, "Interviews in progress: "+strings.Join(interviews, "; ")+".")
	}
	var pace []string
	for _, t := range h.Targets {
		pace = append(pace, fmt.Sprintf("%s %g of %g (%s)", t.Label, t.Value, t.Goal, strings.ToLower(t.Pace)))
	}
	if len(pace) > 0 {
		f = append(f, "This week: "+strings.Join(pace, "; ")+".")
	}
	for _, g := range h.Goals {
		if g.Key == "later" {
			continue
		}
		f = append(f, fmt.Sprintf("Goal: %s%s. %s", g.Title, map[bool]string{true: ", " + g.When, false: ""}[g.When != ""], g.Measure))
	}
	rain := false
	if wx != nil {
		rain = wx.Rain
		f = append(f, fmt.Sprintf("Weather in %s: %.0f°, %s, low %.0f°. %s", wx.City, wx.Temp, strings.ToLower(wx.Sky), wx.Lo, wx.Tip))
	}
	m.Facts = strings.Join(f, "\n")
	m.Key = fmt.Sprintf("%s|%s|iv%d|due%d|rain%v", m.Slot, bucket, len(interviews), len(due), rain)
	m.Rules = rulesLine(h, top, slot, now)
	return m, nil
}

// rulesLine is the free, instant thought used when Claude isn't.
func rulesLine(h Home, top *Step, slot string, now time.Time) string {
	switch {
	case h.Total == 0 && top != nil:
		return fmt.Sprintf("Nothing planned yet. Start with %s, %s.", lowerFirst(top.Title), top.Est)
	case h.Total == 0:
		return "Nothing planned yet. Plan today from your routine and take the first step."
	case h.Next == nil && top != nil && h.SpareMin >= 20 && now.Hour() < 23:
		return fmt.Sprintf("Plan done with %s free. %s would move %s most.", FormatMinutes(h.SpareMin), top.Title, strings.ToLower(top.Goal))
	case h.Next == nil && slot == "night":
		return "Plan done. Rest well; tomorrow starts with Next up."
	case h.Next == nil:
		return "Plan done. A short step from Keep going would make it a strong day."
	}
	return fmt.Sprintf("%d of %d done, %s to go. Next: %s.", h.DoneCount, h.Total, FormatMinutes(h.LeftMin), lowerFirst(h.Next.Title))
}
