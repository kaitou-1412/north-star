# Design review: first principles

Started 2026-12-20. Each page is checked against its single job and five invariants:
controls never move, every control visibly does something, nothing is shown twice,
numbers count what their label says, and every real state (loading, empty, error,
narrow window, keyboard, dark) is designed. Findings are ordered by impact.

Status: all findings fixed in design (2026-12-20). Fixed items are marked "[Fixed in design …]" and exist on the canvas in light and dark.

## Shared (every page)

1. **[Fixed in design 2026-12-20] No loading, error or offline states.** Every page assumes the API answers. Design:
   a skeleton for first load, an inline error with Retry, and a clear message when the
   server isn't running (the app is local, so "start North Star" is the fix to show).
   *Fix:* new artboards "States" and "States · Dark": skeleton only after 300 ms (no shimmer),
   per-section error with Try again while the rest keeps working, and a "North Star isn't
   running" banner with the start command, auto-retry every 5 s and save buttons dimmed.
   Gap left on purpose: if the server is down when the tab opens, the browser's own error
   shows, because the server serves the page. That needs launch at login (not designed).
2. **[Fixed in design 2026-12-20] No visible keyboard focus in the design.** The app has a focus ring in CSS; the canvas
   pages don't show one. Design the focus ring once (3 px blue, 2 px offset) and apply it to
   links, buttons, rows and the search fields.
   *Fix:* one `:focus-visible` rule on every page (3 px accent, 2 px offset, fields draw it on
   their own edge; the Prep search's `outline: none` no longer hides it). Shown on the States
   sheet for a button, a row and a search field.
3. **[Fixed in design 2026-12-20] Toolbar right side has two different shapes.** Appearance is a 40 px circle, the Claude
   pill is a 40 px capsule with text. Fine, but their outlines differ slightly in weight;
   use one shadow token for both.
   *Checked, no change needed:* both buttons already use the identical shadow
   (`0 0 0 1px rgba(0,0,0,0.06), 0 1px 4px rgba(0,0,0,0.05)`) in light and dark.
4. **[Fixed in design 2026-12-20] Light and dark are separate artboards.** In the app they must be one set of colour
   variables switched by the Appearance setting. Treat the dark artboards as the reference
   palette, not as pages to build twice.
   *Fix:* `docs/colour-tokens.md` lists every colour as one CSS variable with its light and
   dark value. The dark artboards were generated from the light ones with exactly that table,
   so building one set of variables reproduces both.
5. **[Fixed in design 2026-12-20] Narrow widths untested.** Below about 900 px the sidebar stacks above content. Check
   that the toolbar, the fixed sidebar button and the page title don't collide there.
   *Fix (checked in the layout rules, not rendered at each width):* the sidebar starts hidden
   below 1100 px, its button only ever overlaps the empty left end of the toolbar, a pinned
   sidebar stacks above the page, and below 700 px margins drop to 20 px and titles to 32 px.
   Goal cards no longer overflow under 340 px. Listed on the States sheet.
   *Rendered in the built app (2026-12-21):* every page at 1100, 900, 700 and 390 px, light
   and dark, with an automated check (no sideways scroll, nothing past the edge, no
   overlapping or clipped text, toolbar at the top) plus screenshots. The layout rules had
   missed ten things, all fixed: the sidebar button covered content at 700 px and below
   (now a sticky toolbar bar on the same line); the stacked sidebar stayed open after
   choosing a page, and closing it in a narrow window also hid it on wide ones; short
   pages were pushed down under 574 px (wrapped flex lines shared the spare height);
   Career's pipeline scrolled sideways with Next and the chevron out of view (rows now
   stack); the funnel wrapped with arrows pointing at nothing (now a list); "Interviewing"
   ran into "Offer" on the goal card; Prep opened on the index with the question 1,200 px
   down (Contents is now a menu there); Home's This week column was ~285 px wide at 1100;
   the Appearance menu opened off the left edge at 390; Usage's table scrolled sideways.
   Also: the Tell Claude placeholder was cut in half at 390, the Next up ring took its own
   row, AI rows dropped the text under its number, and the Health and Finances tiles used
   light colours in dark mode.
   Found by Ruban after that: the pinned sidebar scrolled away with the page and Weekly
   review sat at the bottom of the whole page. Beside the page (816 px and up) the sidebar
   is now sticky and window height, with its own scroll and Weekly review on the window's
   bottom edge, like a macOS sidebar; stacked above the page it still scrolls with it.

## Home: "what do I do now?"

1. **[Fixed in design 2026-12-20] Next up has no time context.** It says "1 h" but not whether that fits the time left
   today. A small "about 4 h of work, 2.5 h left in your evening" line would make the
   trade-off visible. Needs a setting for the end of the working day.
   *Fix:* Today's header reads "3 h 55 min left, 3 h free · 55 min won't fit" with Change:
   a ±30 min stepper and a Stop by time. Free time starts from the routine's time budget for
   that day; later in the day the app uses the smaller of that and the time until Stop by.
   Next up warns when the task is longer than the time left.
2. **[Fixed in design 2026-12-20] "Not now" has no visible result.** The task silently moves to the end. Show a short
   confirmation ("Moved to the end of today") with Undo, the same pattern as Apply/Undo.
3. **[Fixed in design 2026-12-20] Tell Claude has no history.** Past notes and what was applied disappear. A small
   "Recent" link under the box (last 5 notes, status, Undo where still possible) keeps the
   inbox trustworthy.
   *Fix:* a Recent button under the box lists the last 5 notes with status (Applied, Failed,
   Dismissed, Cancelled, Undone, or the current one "shown above"), Undo where nothing newer
   touched the same items, and Send again for failures.
4. **[Fixed in design 2026-12-20] Thinking state is a single line of text.** For a wait of up to a minute, show progress
   that changes (reading plan, reading pipeline, writing suggestions) and a Cancel.
   *Fix:* three steps driven by the MCP tools Claude actually calls (read from
   `--output-format stream-json`), elapsed seconds, Cancel; Send is dimmed while it runs.
   After Cancel the hint says nothing changed and the note is still in the box.
5. **[Fixed in design 2026-12-20] Failure states not designed:** Claude Code not installed or not logged in, usage limit
   reached, timeout. Each needs its own plain-language message and next step.
   *Fix:* five cards (not installed, not signed in, usage limit, timeout, anything else)
   on the States artboard and live on Home via the "Send result" tweak. The limit card
   offers "Send at 6:40 PM" (queued, toast with Undo) and See usage. The handoff note's
   inbox table gained cancelled/queued, step, error_kind, error_text, send_at.
6. **[Fixed in design 2026-12-20] This week rings have no time reference.** 6 of 10 on Monday is great, on Sunday it is
   behind. Add a pace marker (where you should be today) to each ring.
   *Fix:* pace follows the weekly routine, not week/7: DSA, design answers and applications
   are weekday targets, project hours are Sat/Sun. Each ring gets a tick at where the plan
   puts you today, and a line under the label: On pace, "2 behind today's pace", "4 left,
   last day of the week", "Planned from Saturday" or "Done for the week". A "Preview day"
   tweak shows any weekday.

## Career: "what needs me, where does everything stand?"

1. **[Fixed in design 2026-12-20] Applications can't be edited or closed.** Only Add and Mark done exist. Rows need an
   edit sheet (stage, next action, date, notes) and a "Close" action for rejections, so the
   funnel stays honest.
   *Fix:* every pipeline row is a button (chevron) that opens one sheet used for both Edit
   and Add (so "Add application" now works too): company, role, stage, next step, date,
   link, notes. "Close application…" asks why (rejected, withdrew, no reply), moves it to a
   collapsed Closed group and shows a toast with Undo; closed rows can be reopened.
   Schema: applications gains notes, closed_at, close_reason; MCP gains close_application.
2. **[Fixed in design 2026-12-20] Funnel counts only open items.** "Offer 0" and no rejected count hides outcomes. Add
   "Closed" as a quiet fifth step, and show response rate once there is enough data.
   *Fix:* funnel counts are computed from the rows (they change on edit and close), Closed
   sits after a hairline in grey, and a line under it says "Response rate appears after 10
   sent applications (7 so far)", then shows the rate. A rejection counts as a response.
   Also fixed while there: the Prep milestone still read "0 of 45" on the canvas; it is now
   SD fundamentals 0 of 21 and SD problems 0 of 7, matching the DB.
3. **[Fixed in design 2026-12-20] Needs you has no undo.** Mark done clears the next action immediately. Give it the same
   Undo toast as everything else.
4. **[Fixed in design 2026-12-20] Prep milestones can't be updated** (planned: + buttons and Claude's update_milestone).
   Until then the bars are decoration, which breaks "every control does something".
   *Fix:* each milestone says where its number comes from. SD fundamentals and problems count
   Got it answers in Interview prep (Practise link, no manual control); Mock interviews and
   Workflow engine chapters get a + with toast and Undo. SD fundamentals now reads 2 of 21 to
   match Interview prep's sample, instead of 0.
5. **[Fixed in design 2026-12-20] Weekly routine is read-only and duplicated** in the planner context. One source: edit
   the routine in the app and generate the context text from it.
   *Fix:* Edit turns the routine into rows with day toggles, text, remove and Add a row, plus
   the time budget per weekday, Saturday and Sunday; Save shows a toast with Undo. It is the
   one copy: Claude's context and Home's pace and free time read it. The prep file's Weekly
   Plan is imported once and ignored after.

## Interview prep: "revise any answer fast"

1. **[Fixed in design 2026-12-20] Only three answers have full content in the design.** Fine for a mock, but the real
   parser must be checked against every section: resume deep-dives (bold sub-questions),
   language sections, LLD practice list, prep-advice notes.
   *Fix:* checked the whole file. Deep-dives and language topics hold 86 `**Q:**` questions;
   each is now its own card with its own rating and a numbered stepper (132 rateable in all).
   `*(prep advice)*` entries are notes (3), never rated. The LLD table is a "Coded it" list (8).
   Full parse rules are in the canvas's Interview prep note. Also fixed: the Jump and Contents
   buttons had single-brace bindings and did nothing.
2. **[Fixed in design 2026-12-20] Rating doesn't advance.** After "Got it" you still press Next. Offer "Rate and go to
   next" (rating buttons move on automatically, with a setting to turn it off).
   *Fix:* rating moves on (in Due view, to the next due question) with a toast and Undo; a
   "Go to the next question after rating" checkbox sits under the buttons. Each button shows
   when the question comes back (tomorrow, in 3 days, in 10 days).
3. **[Fixed in design 2026-12-20] No sense of what's due.** The index shows status dots but not "due today". With spaced
   repetition, add a "Due" filter at the top of the index and a count in the header.
   *Fix:* All / Due segmented control under the search, "N due today" in the header, Due
   badges in the index, and ⌘K lists due questions when empty.
4. **[Fixed in design 2026-12-20] Recall mode has no timer.** The copy says "about two minutes"; an optional 2:00 timer
   that starts on the first view would make the practice real.
   *Fix:* a 2:00 countdown in the hidden-answer panel starts when the question opens, with
   Pause/Resume, Restart at 0:00 ("Time. Reveal and compare."), and Turn off timer.
5. **[Fixed in design 2026-12-20] Long answers have no in-page structure.** Replication is 5 paragraphs plus 3 follow-ups.
   Consider showing the first two paragraphs and "Show full answer" for very long ones.
   *Fix:* answers over 4 paragraphs show the first 2 and "Show the rest of the answer (N more
   paragraphs)"; replication and caching use it.

## Claude usage: "how much more can I do?"

1. **[Fixed in design 2026-12-20] Estimates hide their basis.** "~37 sends" should say "based on your last 30 days"
   on hover or in small text, and show a range when data is thin.
2. **[Fixed in design 2026-12-20] Stale snapshot not obvious.** If the status line hasn't run for hours, the percentage
   is old. Show the age prominently when it's over 30 minutes and dim the ring.
   *Fix:* over 30 minutes old, the Usage header says "Updated 2 hours ago" in orange, a banner
   explains why and that usage since then isn't counted, the rings dim, and the Claude button's
   ring dims on every page with "as of 2 hours ago" in its spoken name. Refresh says "Checked
   again: still 2 hours old" rather than pretending. Tweak: snapshotMin.
3. **[Fixed in design 2026-12-20] No warning threshold.** At 80% and 95% the Claude pill should change colour (orange,
   red) on every page, not only on this page.
   *Fix:* the Claude button on all seven pages turns orange at 80% and red at 95%, reads
   "resets 4:00 PM" at 100%, and its spoken name says running low / nearly out. It shows the
   session, or the week once the week passes 80% and is higher (it then says "week"). The
   Usage page's rings, headline and estimates follow the same two numbers, and estimates use
   whichever limit runs out first. Tweaks "sessionPct" and "weekPct" preview any level; all
   tones are also on the States sheet. Still open: Usage 2 (stale snapshot).

## Health and Finances

1. **[Fixed in design 2026-12-20] Pages promise but can't be acted on.** A "Tell me when it's ready" is pointless for a
   personal app. Better: one line on what would unlock it (for example "after 3 weeks of
   using Career daily") so the page states a real condition.

## Suggested order for the next session

Done: every finding (steps 1 to 5 and all items outside the order).

1. Shared loading, error and failure states (Home's Claude failures first).
2. Undo toasts for Not now and Mark done; edit and close for applications.
3. Prep: rate-and-advance, due filter, parser coverage for all sections.
4. Pace markers on weekly rings; usage warning colours on the Claude pill.
5. Focus ring and narrow-width check across all pages.

## Added after the review (2026-12-20)

- **Goals per area.** Career now opens with a Goals section. Each goal card shows an honest
  measure (furthest pipeline stage for the offer goal, proofs shipped for learning), the
  actions that move it with this week's counts, and the one next action. Health and Finances
  get the same section when they open. Schema: goals, goal_drivers, tasks.goal_id.
- **AI engineering (Soon), under Career.** Courses first (ML Specialization, Deep Learning
  Specialization, Udacity to pick), then the 10 books. Status per item: Not started →
  Reading/Studying → Proof needed → Done. Done requires a public project or blog link.
  DDIA moved here from Career's Prep milestones and shows Proof needed (read 11 Dec,
  distributed key-value store not built), so the goal's next action is that project.
- Open questions for Ruban: the one-line goal for the AI path, which Udacity courses, the
  proof project for each course, and the target date for the offer goal.

## Round 2: every step moves a goal (2026-12-21)

Principle from Ruban: each completed task is one step closer to an end goal, and North Star's job
is to get him there as fast as possible. So every page answers three questions: what is the next
step here, which goal does it move, and can it go into today with one click. Pages that hold
next steps are backlog sources for Home; nothing should end on "done" while time is free.

### Home [Redesigned on the canvas 2026-12-21]
1. The plan ending showed "All done, rest is part of the plan" with hours still free.
   *Fix:* Next up offers the backlog's top pick (Add to today / Something else); "Keep going"
   under Today lists the next ones, ranked: due soon and live interviews, then the offer before
   longer goals, then the ring furthest behind; one per source in the top 3; only what fits.
2. Tasks didn't say what they move. *Fix:* each task and pick names its goal and the step
   ("Senior offer · Design answers out loud +2").
3. Goals sat above Next up. *Fix:* Next up first, "How far you are" beside it on the first screen.

### Career [Designed on the canvas 2026-12-21]
1. Needs you can only be marked done. Add "Add to today", so a follow-up becomes a timed task.
2. The goal cards list what moves them but not the next step for each row; give each row its
   backlog step and an Add.
3. Prep milestones repeat what Interview prep and Projects now own; keep one summary line per
   source with a link, so each number has one home.
4. Pipeline rows don't show staleness: flag "no reply in 7+ days" so follow-ups get pulled.

### Interview prep [Designed on the canvas 2026-12-21]
1. Answers that still hold a [Your real answer] placeholder look like normal answers. Mark them
   "Needs your answer", add a Blank filter, and feed them to the backlog first (the 99.9% uptime
   answer is the live example).
2. No way to turn practice into a task: "Add 2 from this section to today", weakest section first.

### AI engineering [Designed on the canvas 2026-12-21]
1. "Start" changes a status but schedules nothing: add the next step (a week of the course, a
   chapter of the book) to the backlog, with "Add to today".
2. When an item reaches Proof needed, create its proof project on the Projects page (System or
   User facing) and link both ways, as DDIA and the key-value store now do.

### Projects [Designed on the canvas 2026-12-21]
1. The next chapter has no time estimate or Add. Default 2 h per chapter until the plan says
   otherwise, and "Add to today".
2. Once a repo exists, show last activity from git and flag a project with no commit in 7 days.

### Health and Finances [Designed on the canvas 2026-12-21]
1. "Unlocks after 3 weeks of using Career daily" has no counter. Show "Day N of 21".

### About me [Removed 2026-12-22]
It edited context.md in the app, a rare task that took a sidebar slot and a whole page, and
Ruban found it gimmicky. context.md stays the record Claude reads on every run; edit it in any
text editor.

### Usage [History designed and built 2026-12-22]
1. The page shows only the current windows, so there's no way to see how usage changes over time.
   *Fix:* a History line chart under Limits. Day is the default (one point a day, last 30 days);
   Week (last 12 weeks) and Month (last 12 months) switch it. It plots tokens including cache
   reads, like the cards above, with a dashed average line, the busiest point, the running period
   marked "so far", a hover or keyboard tooltip, and Show as a table. Claude Code keeps about 30
   days of logs, so North Star saves daily totals itself (usage_days, at startup, every 6 hours
   and on each view; a day's total only goes up), and the history keeps growing. The running
   period counts toward Busiest but not the average. Arrow keys read each point.

Interview prep detail: 52 answers in interview-prep-qa.md still hold a **[...]** placeholder (the
design's sample data matches 50 of them). Career's Prep milestones stay as a summary with links to
the pages that own each number.
