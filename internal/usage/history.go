package usage

import (
	"fmt"
	"sort"
	"time"
)

// DayTotal is one day's tokens, for the history.
type DayTotal struct {
	Total   int64
	CacheRd int64
}

// Daily adds up log entries by local calendar day (YYYY-MM-DD).
func Daily(es []entry, loc *time.Location) map[string]DayTotal {
	out := map[string]DayTotal{}
	for _, e := range es {
		if e.IsPrompt {
			continue
		}
		k := e.At.In(loc).Format("2006-01-02")
		d := out[k]
		d.Total += e.Total
		d.CacheRd += e.CacheRd
		out[k] = d
	}
	return out
}

// Point is one day, week or month on the history chart.
type Point struct {
	Label   string `json:"label"` // "Mon 14 Dec", "Week of 14 Dec", "November 2026", "Today so far"
	Tick    string `json:"tick"`  // short axis label: "14 Dec", "Nov"
	Total   int64  `json:"total"`
	Lean    int64  `json:"lean"` // excluding cache reads
	Partial bool   `json:"partial"`
}

// History is what the Usage page's History chart shows for one view.
type History struct {
	View     string  `json:"view"` // day | week | month
	Unit     string  `json:"unit"` // Day | Week | Month
	Range    string  `json:"range"`
	AvgLabel string  `json:"avg_label"`
	Total    string  `json:"total"`
	Avg      string  `json:"avg"` // empty until there is a whole period to average
	AvgValue int64   `json:"avg_value"`
	Peak     string  `json:"peak"` // "Mon 14 Dec, 7.9M"
	Since    string  `json:"since"`
	Points   []Point `json:"points"`
}

// BuildHistory groups daily totals into the last 30 days, 12 weeks (Monday first) or
// 12 months, starting no earlier than the first recorded day. The last point is the
// running period; it is left out of the average.
func BuildHistory(days map[string]DayTotal, view string, now time.Time) History {
	loc := now.Location()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	var first time.Time
	keys := make([]string, 0, len(days))
	for k, d := range days {
		if d.Total > 0 {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	if len(keys) > 0 {
		first, _ = time.ParseInLocation("2006-01-02", keys[0], loc)
	}
	sum := func(from, to time.Time) (t, c int64) { // [from, to)
		for d := from; d.Before(to); d = d.AddDate(0, 0, 1) {
			v := days[d.Format("2006-01-02")]
			t += v.Total
			c += v.CacheRd
		}
		return
	}
	h := History{View: view}
	type period struct{ from, to time.Time }
	var ps []period
	var label, tick func(time.Time) string
	var running string
	switch view {
	case "week":
		h.Unit, h.Range, h.AvgLabel, running = "Week", "Last 12 weeks", "Weekly average", "This week so far"
		start := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
		for i := 11; i >= 0; i-- {
			f := start.AddDate(0, 0, -7*i)
			ps = append(ps, period{f, f.AddDate(0, 0, 7)})
		}
		label = func(t time.Time) string { return "Week of " + t.Format("2 Jan") }
		tick = func(t time.Time) string { return t.Format("2 Jan") }
	case "month":
		h.Unit, h.Range, h.AvgLabel, running = "Month", "Last 12 months", "Monthly average", today.Format("January")+" so far"
		start := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, loc)
		for i := 11; i >= 0; i-- {
			f := start.AddDate(0, -i, 0)
			ps = append(ps, period{f, f.AddDate(0, 1, 0)})
		}
		label = func(t time.Time) string { return t.Format("January 2006") }
		tick = func(t time.Time) string { return t.Format("Jan") }
	default:
		h.View, h.Unit, h.Range, h.AvgLabel, running = "day", "Day", "Last 30 days", "Daily average", "Today so far"
		for i := 29; i >= 0; i-- {
			f := today.AddDate(0, 0, -i)
			ps = append(ps, period{f, f.AddDate(0, 0, 1)})
		}
		label = func(t time.Time) string { return t.Format("Mon 2 Jan") }
		tick = func(t time.Time) string { return t.Format("2 Jan") }
	}
	if first.IsZero() {
		return h
	}
	h.Since = first.Format("2 Jan 2006")
	var total, peakV, wholeSum int64
	whole, peakAt := 0, -1
	for i, p := range ps {
		if !p.to.After(first) {
			continue // before history starts
		}
		t, c := sum(p.from, p.to)
		last := i == len(ps)-1
		pt := Point{Label: label(p.from), Tick: tick(p.from), Total: t, Lean: t - c, Partial: last}
		if last {
			pt.Label = running
		} else {
			whole++
			wholeSum += t
		}
		if peakAt < 0 || t > peakV { // a running period can already be the busiest
			peakAt, peakV = len(h.Points), t
		}
		total += t
		h.Points = append(h.Points, pt)
	}
	h.Total = FormatTokens(total)
	if whole > 0 {
		h.AvgValue = wholeSum / int64(whole)
		h.Avg = FormatTokens(h.AvgValue)
	}
	if peakAt >= 0 && peakV > 0 {
		h.Peak = fmt.Sprintf("%s, %s", h.Points[peakAt].Label, FormatTokens(peakV))
	}
	return h
}
