package usage

import (
	"fmt"
	"math"
	"time"
)

// PillInfo is what the top-right Claude button shows on every page.
type PillInfo struct {
	HasData      bool   `json:"has_data"`
	SessionPct   *int   `json:"session_pct"`
	WeekPct      *int   `json:"week_pct"`
	Pct          int    `json:"pct"`  // the number shown
	Week         bool   `json:"week"` // true when the weekly limit is shown
	Tone         string `json:"tone"` // ok | low (80%+) | out (95%+)
	Text         string `json:"text"` // "38%", "88% week", "resets 4:00 PM"
	Aria         string `json:"aria"`
	Stale        bool   `json:"stale"` // snapshot older than 30 minutes
	AgeText      string `json:"age_text"`
	SessionReset string `json:"session_reset"` // "4:00 PM"
	WeekReset    string `json:"week_reset"`    // "Tue 22 Dec"
}

// StaleAfter is how old a snapshot can be before the numbers are flagged as old.
const StaleAfter = 30 * time.Minute

func ageText(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%d min", int(d.Minutes()))
	case d < 2*time.Hour:
		return "1 hour"
	case d < 48*time.Hour:
		return fmt.Sprintf("%d hours", int(d.Hours()))
	}
	return fmt.Sprintf("%d days", int(d.Hours()/24))
}

// Pill decides what the Claude button shows. It shows this session, or the
// week once the week passes 80% and is higher than the session.
func Pill(l *Limits, now time.Time) PillInfo {
	p := PillInfo{Tone: "ok", Text: "no data yet", Aria: "Claude usage: no data yet"}
	if l == nil || (l.FiveHour == nil && l.SevenDay == nil) {
		return p
	}
	p.HasData = true
	var s, w float64
	if l.FiveHour != nil {
		s = l.FiveHour.UsedPercentage
		p.SessionPct = intPtr(s)
		if l.FiveHour.ResetsAt > 0 {
			p.SessionReset = time.Unix(l.FiveHour.ResetsAt, 0).In(now.Location()).Format("3:04 PM")
		}
	}
	if l.SevenDay != nil {
		w = l.SevenDay.UsedPercentage
		p.WeekPct = intPtr(w)
		if l.SevenDay.ResetsAt > 0 {
			p.WeekReset = time.Unix(l.SevenDay.ResetsAt, 0).In(now.Location()).Format("Mon 2 Jan")
		}
	}
	p.Week = w >= 80 && w > s
	shown := s
	if p.Week {
		shown = w
	}
	p.Pct = int(math.Round(shown))
	switch {
	case p.Pct >= 95:
		p.Tone = "out"
	case p.Pct >= 80:
		p.Tone = "low"
	}
	p.Text = fmt.Sprintf("%d%%", p.Pct)
	if p.Week {
		p.Text += " week"
	}
	if p.Pct >= 100 {
		if p.Week && p.WeekReset != "" {
			p.Text = "resets " + p.WeekReset
		} else if p.SessionReset != "" {
			p.Text = "resets " + p.SessionReset
		}
	}
	which := "this session"
	if p.Week {
		which = "this week"
	}
	p.Aria = fmt.Sprintf("Claude usage: %d%% of %s used", p.Pct, which)
	switch {
	case p.Pct >= 100:
		p.Aria += ", limit reached"
	case p.Tone == "out":
		p.Aria += ", nearly out"
	case p.Tone == "low":
		p.Aria += ", running low"
	}
	if t, err := time.Parse(time.RFC3339, l.CapturedAt); err == nil {
		age := now.Sub(t)
		p.AgeText = ageText(age)
		if age > StaleAfter {
			p.Stale = true
			p.Aria += ", as of " + p.AgeText + " ago"
		}
	}
	return p
}

// NextReset is when a note held back by a usage limit should be sent: the
// reset of whichever limit is exhausted, or in an hour if that's unknown.
func NextReset(l *Limits, now time.Time) time.Time {
	if l != nil {
		if l.SevenDay != nil && l.SevenDay.UsedPercentage >= 95 && l.SevenDay.ResetsAt > now.Unix() {
			return time.Unix(l.SevenDay.ResetsAt, 0).Add(time.Minute)
		}
		if l.FiveHour != nil && l.FiveHour.ResetsAt > now.Unix() {
			return time.Unix(l.FiveHour.ResetsAt, 0).Add(time.Minute)
		}
	}
	return now.Add(time.Hour)
}
