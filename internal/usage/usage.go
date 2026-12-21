// Package usage reports Claude plan usage: limit percentages from the
// snapshot the status line command saves, and token counts summed from
// Claude Code's local session logs.
//
// The log format is not a documented API, so parsing is defensive: lines it
// doesn't understand are skipped, never fatal.
package usage

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Window is one rate-limit window from Claude Code's status line data.
type Window struct {
	UsedPercentage float64 `json:"used_percentage"`
	ResetsAt       int64   `json:"resets_at"` // unix seconds
}

// Limits is the snapshot saved by `north-star statusline`.
type Limits struct {
	FiveHour   *Window `json:"five_hour,omitempty"`
	SevenDay   *Window `json:"seven_day,omitempty"`
	CapturedAt string  `json:"captured_at"`
}

// SaveLimits extracts rate_limits from status line JSON and writes the snapshot.
// It returns the parsed limits (nil when the input had none).
func SaveLimits(statusJSON []byte, path string, now time.Time) (*Limits, error) {
	var in struct {
		RateLimits struct {
			FiveHour *Window `json:"five_hour"`
			SevenDay *Window `json:"seven_day"`
		} `json:"rate_limits"`
	}
	if err := json.Unmarshal(statusJSON, &in); err != nil {
		return nil, err
	}
	if in.RateLimits.FiveHour == nil && in.RateLimits.SevenDay == nil {
		return nil, nil
	}
	l := &Limits{FiveHour: in.RateLimits.FiveHour, SevenDay: in.RateLimits.SevenDay, CapturedAt: now.Format(time.RFC3339)}
	b, _ := json.Marshal(l)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return l, err
	}
	return l, os.Rename(tmp, path)
}

// LoadLimits reads the saved snapshot, dropping windows that have already reset.
func LoadLimits(path string, now time.Time) *Limits {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var l Limits
	if json.Unmarshal(b, &l) != nil {
		return nil
	}
	if l.FiveHour != nil && l.FiveHour.ResetsAt > 0 && now.Unix() >= l.FiveHour.ResetsAt {
		l.FiveHour = &Window{UsedPercentage: 0, ResetsAt: 0}
	}
	if l.SevenDay != nil && l.SevenDay.ResetsAt > 0 && now.Unix() >= l.SevenDay.ResetsAt {
		l.SevenDay = &Window{UsedPercentage: 0, ResetsAt: 0}
	}
	return &l
}

// entry is one assistant API call or one user prompt from a log.
type entry struct {
	At       time.Time
	Total    int64 // input + output + cache write + cache read
	CacheRd  int64
	Project  string // folder name under ~/.claude/projects
	Session  string
	IsPrompt bool // a typed user prompt (no tokens)
}

type fileCache struct {
	size    int64
	mod     time.Time
	entries []entry
}

// Scanner reads and caches Claude Code logs.
type Scanner struct {
	Root string // ~/.claude/projects
	mu   sync.Mutex
	seen map[string]*fileCache
}

// NewScanner returns a scanner over root.
func NewScanner(root string) *Scanner { return &Scanner{Root: root, seen: map[string]*fileCache{}} }

// Entries returns log entries newer than since, reading only changed files.
func (s *Scanner) Entries(since time.Time) []entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []entry
	filepath.WalkDir(s.Root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".jsonl") {
			return nil
		}
		info, err := d.Info()
		if err != nil || info.ModTime().Before(since) {
			return nil
		}
		fc := s.seen[p]
		if fc == nil || fc.size != info.Size() || !fc.mod.Equal(info.ModTime()) {
			fc = &fileCache{size: info.Size(), mod: info.ModTime(), entries: s.parse(p)}
			s.seen[p] = fc
		}
		for _, e := range fc.entries {
			if !e.At.Before(since) {
				out = append(out, e)
			}
		}
		return nil
	})
	return out
}

func (s *Scanner) parse(path string) []entry {
	rel, _ := filepath.Rel(s.Root, path)
	parts := strings.Split(rel, string(filepath.Separator))
	project := parts[0]
	session := strings.TrimSuffix(filepath.Base(path), ".jsonl")
	if len(parts) > 2 { // <project>/<session>/subagents/x.jsonl belongs to <session>
		session = parts[1]
	}
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)
	seenMsg := map[string]bool{}
	var out []entry
	for sc.Scan() {
		var l struct {
			Type      string `json:"type"`
			Timestamp string `json:"timestamp"`
			SessionID string `json:"sessionId"`
			IsMeta    bool   `json:"isMeta"`
			Message   struct {
				ID      string          `json:"id"`
				Content json.RawMessage `json:"content"`
				Usage   *struct {
					In      int64 `json:"input_tokens"`
					Out     int64 `json:"output_tokens"`
					CacheWr int64 `json:"cache_creation_input_tokens"`
					CacheRd int64 `json:"cache_read_input_tokens"`
				} `json:"usage"`
			} `json:"message"`
		}
		if json.Unmarshal(sc.Bytes(), &l) != nil {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, l.Timestamp)
		if err != nil {
			continue
		}
		sess := session
		if l.SessionID != "" && len(parts) <= 2 {
			sess = l.SessionID
		}
		switch {
		case l.Type == "assistant" && l.Message.Usage != nil:
			if l.Message.ID != "" {
				if seenMsg[l.Message.ID] { // one API call is logged once per content block
					continue
				}
				seenMsg[l.Message.ID] = true
			}
			u := l.Message.Usage
			out = append(out, entry{At: at, Total: u.In + u.Out + u.CacheWr + u.CacheRd, CacheRd: u.CacheRd, Project: project, Session: sess})
		case l.Type == "user" && !l.IsMeta && len(l.Message.Content) > 0 && l.Message.Content[0] == '"':
			out = append(out, entry{At: at, Project: project, Session: sess, IsPrompt: true})
		}
	}
	return out
}

// EncodeProjectDir converts a working directory to Claude Code's log folder name.
func EncodeProjectDir(dir string) string {
	r := strings.NewReplacer("/", "-", ".", "-", "_", "-")
	return r.Replace(dir)
}

// WindowStat is one limit card.
type WindowStat struct {
	Title      string  `json:"title"`
	Percent    *int    `json:"percent"` // nil when unknown
	ResetLabel string  `json:"reset_label"`
	Tokens     string  `json:"tokens"`
	TokensNote string  `json:"tokens_note"`
	pct        float64 // raw
}

// SourceRow is one line of "where it goes".
type SourceRow struct {
	Name       string `json:"name"`
	Tokens     string `json:"tokens"`
	Share      int    `json:"share"`
	ShareLabel string `json:"share_label"`
}

// Capacity is one "left this session" tile.
type Capacity struct {
	Value string `json:"value"`
	Unit  string `json:"unit"`
	What  string `json:"what"`
}

// Report is everything the usage page shows.
type Report struct {
	Updated    string      `json:"updated"`
	HasLimits  bool        `json:"has_limits"`
	Headline   string      `json:"headline"`
	Detail     string      `json:"detail"`
	Capacity   []Capacity  `json:"capacity"`
	Session    WindowStat  `json:"session"`
	Week       WindowStat  `json:"week"`
	Month      WindowStat  `json:"month"`
	Sources    []SourceRow `json:"sources"`
	SendAvg    string      `json:"send_avg"`
	SessionPct *int        `json:"session_pct"` // for the top-right pill
	Pill       PillInfo    `json:"pill"`
	LeftLabel  string      `json:"left_label"` // "Left in this session, roughly"
}

// Inputs are what Build needs besides the logs.
type Inputs struct {
	Now              time.Time
	Limits           *Limits
	ChatProject      string          // encoded folder of the dashboard's Claude Code cwd
	ChatLabel        string          // e.g. "Chats (General)"
	DashboardSession map[string]bool // Claude sessions used by Tell Claude
	Sends30d         int             // Tell Claude runs in the last 30 days
}

// FormatTokens renders 2140000 as "2.1M".
func FormatTokens(n int64) string {
	switch {
	case n >= 1_000_000_000:
		return compact(float64(n)/1e9) + "B"
	case n >= 1_000_000:
		return compact(float64(n)/1e6) + "M"
	case n >= 1_000:
		return fmt.Sprintf("%.0fK", float64(n)/1e3)
	}
	return fmt.Sprintf("%d", n)
}

func intPtr(f float64) *int { v := int(math.Round(f)); return &v }

func resetLabel(now time.Time, unix int64, longForm bool) string {
	if unix <= 0 {
		return "Reset, waiting for new data"
	}
	t := time.Unix(unix, 0).In(now.Location())
	if !longForm {
		left := t.Sub(now).Round(time.Minute)
		h, m := int(left.Hours()), int(left.Minutes())%60
		in := fmt.Sprintf("%d min", m)
		if h > 0 {
			in = fmt.Sprintf("%d h %d min", h, m)
		}
		return fmt.Sprintf("Resets %s, in %s", t.Format("3:04 PM"), in)
	}
	return "Resets " + t.Format("Mon 2 Jan, 3:04 PM")
}

func sum(es []entry, from, to time.Time, keep func(entry) bool) (total, cacheRd int64, calls int) {
	for _, e := range es {
		if e.IsPrompt || e.At.Before(from) || !e.At.Before(to) || (keep != nil && !keep(e)) {
			continue
		}
		total += e.Total
		cacheRd += e.CacheRd
		calls++
	}
	return
}

// Build computes the report from log entries (covering at least the last 62 days).
func Build(es []entry, in Inputs) Report {
	now := in.Now
	r := Report{Updated: "No limit data yet"}
	isSend := func(e entry) bool { return in.DashboardSession[e.Session] }
	isChat := func(e entry) bool { return e.Project == in.ChatProject && !isSend(e) }
	isCode := func(e entry) bool { return e.Project != in.ChatProject && !isSend(e) }

	// Windows: anchored to the real reset times when known, rolling otherwise.
	sessFrom, weekFrom := now.Add(-5*time.Hour), now.Add(-7*24*time.Hour)
	var sessPct, weekPct float64
	var sessReset, weekReset int64
	if l := in.Limits; l != nil {
		r.HasLimits = true
		if t, err := time.Parse(time.RFC3339, l.CapturedAt); err == nil {
			r.Updated = "Updated " + ago(now.Sub(t))
		}
		if l.FiveHour != nil {
			sessPct, sessReset = l.FiveHour.UsedPercentage, l.FiveHour.ResetsAt
			if sessReset > 0 {
				sessFrom = time.Unix(sessReset, 0).Add(-5 * time.Hour)
			}
			r.SessionPct = intPtr(sessPct)
		}
		if l.SevenDay != nil {
			weekPct, weekReset = l.SevenDay.UsedPercentage, l.SevenDay.ResetsAt
			if weekReset > 0 {
				weekFrom = time.Unix(weekReset, 0).Add(-7 * 24 * time.Hour)
			}
		}
	}
	st, sc, _ := sum(es, sessFrom, now.Add(time.Minute), nil)
	wt, wc, _ := sum(es, weekFrom, now.Add(time.Minute), nil)
	r.Session = WindowStat{Title: "Current session", ResetLabel: resetLabel(now, sessReset, false), Tokens: FormatTokens(st),
		TokensNote: FormatTokens(st-sc) + " excluding cache reads", pct: sessPct}
	r.Week = WindowStat{Title: "This week", ResetLabel: resetLabel(now, weekReset, true), Tokens: FormatTokens(wt),
		TokensNote: FormatTokens(wt-wc) + " excluding cache reads", pct: weekPct}
	if in.Limits != nil && in.Limits.FiveHour != nil {
		r.Session.Percent = intPtr(sessPct)
	} else {
		r.Session.ResetLabel = "Rolling last 5 hours"
	}
	if in.Limits != nil && in.Limits.SevenDay != nil {
		r.Week.Percent = intPtr(weekPct)
	} else {
		r.Week.ResetLabel = "Rolling last 7 days"
	}

	// Month: calendar month so far, compared with the same days last month.
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	mt, _, _ := sum(es, monthStart, now.Add(time.Minute), nil)
	prevStart := monthStart.AddDate(0, -1, 0)
	pt, _, _ := sum(es, prevStart, prevStart.Add(now.Sub(monthStart)), nil)
	note := "Claude Code keeps about 30 days of logs, so there's no full month to compare with"
	earliest := now
	for _, e := range es {
		if e.At.Before(earliest) {
			earliest = e.At
		}
	}
	if pt > 0 && earliest.Before(prevStart.Add(24*time.Hour)) {
		d := (float64(mt) - float64(pt)) / float64(pt) * 100
		dir := "more"
		if d < 0 {
			dir, d = "less", -d
		}
		note = fmt.Sprintf("%.0f%% %s than %s so far", d, dir, prevStart.Format("January"))
	}
	r.Month = WindowStat{Title: "This month", Tokens: FormatTokens(mt), TokensNote: note}

	// Where it goes this week.
	chatT, _, _ := sum(es, weekFrom, now.Add(time.Minute), isChat)
	codeT, _, _ := sum(es, weekFrom, now.Add(time.Minute), isCode)
	sendT, _, _ := sum(es, weekFrom, now.Add(time.Minute), isSend)
	share := func(n int64) int {
		if wt == 0 {
			return 0
		}
		return int(math.Round(float64(n) / float64(wt) * 100))
	}
	r.Sources = []SourceRow{
		{Name: in.ChatLabel, Tokens: FormatTokens(chatT), Share: share(chatT)},
		{Name: "Coding projects", Tokens: FormatTokens(codeT), Share: share(codeT)},
		{Name: "North Star sends", Tokens: FormatTokens(sendT), Share: share(sendT)},
	}
	for i := range r.Sources {
		r.Sources[i].ShareLabel = fmt.Sprintf("%d%%", r.Sources[i].Share)
		if r.Sources[i].Share == 0 && r.Sources[i].Tokens != "0" {
			r.Sources[i].ShareLabel = "<1%"
		}
	}

	// Per-activity averages over the last 30 days.
	monthAgo := now.AddDate(0, 0, -30)
	sends30, sends30Cache, _ := sum(es, monthAgo, now, isSend)
	var perSend float64
	if in.Sends30d > 0 && sends30 > 0 {
		perSend = float64(sends30-sends30Cache) / float64(in.Sends30d)
		r.SendAvg = fmt.Sprintf("A North Star send averages about %s tokens (%s excluding cache reads)",
			FormatTokens(sends30/int64(in.Sends30d)), FormatTokens(int64(perSend)))
	} else {
		r.SendAvg = "Send averages appear after your first North Star send"
	}
	codeHours := map[int64]bool{}
	var code30 int64
	chatPrompts := 0
	var chat30 int64
	for _, e := range es {
		if e.At.Before(monthAgo) {
			continue
		}
		switch {
		case e.IsPrompt && isChat(e):
			chatPrompts++
		case !e.IsPrompt && isCode(e):
			code30 += e.Total - e.CacheRd
			codeHours[e.At.Unix()/3600] = true
		case !e.IsPrompt && isChat(e):
			chat30 += e.Total - e.CacheRd
		}
	}
	var perHour, perPrompt float64
	if len(codeHours) > 0 {
		perHour = float64(code30) / float64(len(codeHours))
	}
	if chatPrompts > 0 {
		perPrompt = float64(chat30) / float64(chatPrompts)
	}

	// Capacity left: each limit's remaining % converted with that window's
	// tokens-per-%, and the estimate is whichever limit runs out first.
	r.Pill = Pill(in.Limits, now)
	left := 100 - sessPct
	tokensPerPct := 0.0
	if sessPct >= 1 && st-sc > 0 {
		tokensPerPct = float64(st-sc) / sessPct
	}
	weekLeft := 100 - weekPct
	weekPerPct := 0.0
	if weekPct >= 1 && wt-wc > 0 {
		weekPerPct = float64(wt-wc) / weekPct
	}
	r.LeftLabel = "Left in this session, roughly"
	if r.Pill.Week {
		r.LeftLabel = "Left before the weekly reset, roughly"
	}
	estimate := func(per float64, unitFmt string) string {
		if per <= 0 || tokensPerPct <= 0 {
			return ""
		}
		n := left * tokensPerPct / per
		if weekPerPct > 0 {
			n = math.Min(n, weekLeft*weekPerPct/per)
		}
		return fmt.Sprintf(unitFmt, math.Max(0, n))
	}
	sendsLeft := estimate(perSend, "~%.0f")
	hoursLeft := estimate(perHour, "~%.1f")
	msgsLeft := estimate(perPrompt, "~%.0f")
	r.Capacity = []Capacity{
		{Value: sendsLeft, Unit: "sends", What: "North Star “Tell Claude”"},
		{Value: hoursLeft, Unit: "hours", What: "Coding in Claude Code"},
		{Value: msgsLeft, Unit: "messages", What: "Chat in Claude Code"},
	}
	for i := range r.Capacity {
		if r.Capacity[i].Value == "" {
			r.Capacity[i].What += " · not enough history yet"
		}
	}

	r.Headline, r.Detail = analysis(now, in.Limits, sessPct, weekPct, weekReset, sessReset, sendsLeft, hoursLeft)
	if r.Pill.HasData {
		r.Headline = headline(r.Pill, sendsLeft, hoursLeft)
	}
	return r
}

// headline states where you stand in the same tones as the Claude button.
func headline(p PillInfo, sends, hours string) string {
	reset := "this session resets at " + p.SessionReset
	if p.Week {
		reset = "the weekly limit resets on " + p.WeekReset
	}
	if (p.Week && p.WeekReset == "") || (!p.Week && p.SessionReset == "") {
		reset = "the limit resets"
	}
	n := strings.TrimPrefix(sends, "~")
	h := strings.TrimPrefix(hours, "~")
	hoursText := h + " hours"
	switch h {
	case "0.0", "0.1", "0.2", "0.3", "0.4":
		hoursText = "under half an hour"
	case "1.0":
		hoursText = "1 hour"
	}
	sendWord := "sends"
	if n == "1" {
		sendWord = "send"
	}
	switch {
	case p.Pct >= 100:
		return "Limit reached. It lifts when " + reset + ". Notes you send from Home wait and go out then."
	case p.Tone == "out":
		if n != "" {
			return fmt.Sprintf("Nearly out. About %s %s left before %s. Keep it for what can't wait.", n, sendWord, reset)
		}
		return "Nearly out before " + reset + ". Keep it for what can't wait."
	}
	mood := "Comfortable."
	if p.Tone == "low" {
		mood = "Running low."
	}
	switch {
	case n != "" && h != "":
		return fmt.Sprintf("%s About %s North Star %s, or %s of coding, before %s.", mood, n, sendWord, hoursText, reset)
	case n != "":
		return fmt.Sprintf("%s About %s North Star %s before %s.", mood, n, sendWord, reset)
	}
	return fmt.Sprintf("%s %d%% used; %s.", mood, p.Pct, reset)
}

func ago(d time.Duration) string {
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%d min ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%d h ago", int(d.Hours()))
	}
	return fmt.Sprintf("%d days ago", int(d.Hours()/24))
}

func analysis(now time.Time, l *Limits, sessPct, weekPct float64, weekReset, sessReset int64, sends, hours string) (string, string) {
	if l == nil || l.FiveHour == nil {
		return "No limit data yet.",
			"Percentages appear after Claude Code next updates its status line, which happens whenever you use it. Token counts below come from your local logs."
	}
	var mood string
	switch {
	case sessPct < 50:
		mood = "Comfortable."
	case sessPct < 80:
		mood = "Getting close."
	default:
		mood = "Nearly out."
	}
	reset := ""
	if sessReset > 0 {
		reset = " until " + time.Unix(sessReset, 0).In(now.Location()).Format("3:04 PM")
	}
	var head string
	switch {
	case sends != "" && hours != "":
		head = fmt.Sprintf("%s About %s North Star sends, or %s hours of coding, left%s.", mood, strings.TrimPrefix(sends, "~"), strings.TrimPrefix(hours, "~"), reset)
	case sends != "":
		head = fmt.Sprintf("%s %d%% of your session left%s, about %s North Star sends.", mood, int(math.Round(100-sessPct)), reset, strings.TrimPrefix(sends, "~"))
	default:
		head = fmt.Sprintf("%s %d%% of your session left%s.", mood, int(math.Round(100-sessPct)), reset)
	}
	detail := ""
	if l.SevenDay != nil && weekReset > 0 {
		elapsed := 100 - time.Unix(weekReset, 0).Sub(now).Hours()/(7*24)*100
		switch {
		case weekPct < elapsed-5:
			detail = fmt.Sprintf("The week is %.0f%% gone and you've used %.0f%%, so you're under pace. There's room for a long coding session.", elapsed, weekPct)
		case weekPct > elapsed+5:
			detail = fmt.Sprintf("The week is %.0f%% gone but you've used %.0f%%, so you're ahead of pace. Keep big builds for after the weekly reset.", elapsed, weekPct)
		default:
			detail = fmt.Sprintf("The week is %.0f%% gone and you've used %.0f%%, right on pace.", elapsed, weekPct)
		}
	}
	return head, detail
}

// compact prints 271, 17.9 or 8: whole from 100 up, else one decimal without a trailing .0.
func compact(v float64) string {
	if v >= 99.95 {
		return fmt.Sprintf("%.0f", v)
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", v), ".0")
}
