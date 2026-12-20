# Design review: first principles

Started 2026-12-20. Each page is checked against its single job and five invariants:
controls never move, every control visibly does something, nothing is shown twice,
numbers count what their label says, and every real state (loading, empty, error,
narrow window, keyboard, dark) is designed. Findings are ordered by impact.

Status: analysis only. Nothing here is fixed yet.

## Shared (every page)

1. **No loading, error or offline states.** Every page assumes the API answers. Design:
   a skeleton for first load, an inline error with Retry, and a clear message when the
   server isn't running (the app is local, so "start North Star" is the fix to show).
2. **No visible keyboard focus in the design.** The app has a focus ring in CSS; the canvas
   pages don't show one. Design the focus ring once (3 px blue, 2 px offset) and apply it to
   links, buttons, rows and the search fields.
3. **Toolbar right side has two different shapes.** Appearance is a 40 px circle, the Claude
   pill is a 40 px capsule with text. Fine, but their outlines differ slightly in weight;
   use one shadow token for both.
4. **Light and dark are separate artboards.** In the app they must be one set of colour
   variables switched by the Appearance setting. Treat the dark artboards as the reference
   palette, not as pages to build twice.
5. **Narrow widths untested.** Below about 900 px the sidebar stacks above content. Check
   that the toolbar, the fixed sidebar button and the page title don't collide there.

## Home: "what do I do now?"

1. **Next up has no time context.** It says "1 h" but not whether that fits the time left
   today. A small "about 4 h of work, 2.5 h left in your evening" line would make the
   trade-off visible. Needs a setting for the end of the working day.
2. **[Fixed in design 2026-12-20] "Not now" has no visible result.** The task silently moves to the end. Show a short
   confirmation ("Moved to the end of today") with Undo, the same pattern as Apply/Undo.
3. **Tell Claude has no history.** Past notes and what was applied disappear. A small
   "Recent" link under the box (last 5 notes, status, Undo where still possible) keeps the
   inbox trustworthy.
4. **Thinking state is a single line of text.** For a wait of up to a minute, show progress
   that changes (reading plan, reading pipeline, writing suggestions) and a Cancel.
5. **Failure states not designed:** Claude Code not installed or not logged in, usage limit
   reached, timeout. Each needs its own plain-language message and next step.
6. **This week rings have no time reference.** 6 of 10 on Monday is great, on Sunday it is
   behind. Add a pace marker (where you should be today) to each ring.

## Career: "what needs me, where does everything stand?"

1. **Applications can't be edited or closed.** Only Add and Mark done exist. Rows need an
   edit sheet (stage, next action, date, notes) and a "Close" action for rejections, so the
   funnel stays honest.
2. **Funnel counts only open items.** "Offer 0" and no rejected count hides outcomes. Add
   "Closed" as a quiet fifth step, and show response rate once there is enough data.
3. **[Fixed in design 2026-12-20] Needs you has no undo.** Mark done clears the next action immediately. Give it the same
   Undo toast as everything else.
4. **Prep milestones can't be updated** (planned: + buttons and Claude's update_milestone).
   Until then the bars are decoration, which breaks "every control does something".
5. **Weekly routine is read-only and duplicated** in the planner context. One source: edit
   the routine in the app and generate the context text from it.

## Interview prep: "revise any answer fast"

1. **Only three answers have full content in the design.** Fine for a mock, but the real
   parser must be checked against every section: resume deep-dives (bold sub-questions),
   language sections, LLD practice list, prep-advice notes.
2. **Rating doesn't advance.** After "Got it" you still press Next. Offer "Rate and go to
   next" (rating buttons move on automatically, with a setting to turn it off).
3. **No sense of what's due.** The index shows status dots but not "due today". With spaced
   repetition, add a "Due" filter at the top of the index and a count in the header.
4. **Recall mode has no timer.** The copy says "about two minutes"; an optional 2:00 timer
   that starts on the first view would make the practice real.
5. **Long answers have no in-page structure.** Replication is 5 paragraphs plus 3 follow-ups.
   Consider showing the first two paragraphs and "Show full answer" for very long ones.

## Claude usage: "how much more can I do?"

1. **[Fixed in design 2026-12-20] Estimates hide their basis.** "~37 sends" should say "based on your last 30 days"
   on hover or in small text, and show a range when data is thin.
2. **Stale snapshot not obvious.** If the status line hasn't run for hours, the percentage
   is old. Show the age prominently when it's over 30 minutes and dim the ring.
3. **No warning threshold.** At 80% and 95% the Claude pill should change colour (orange,
   red) on every page, not only on this page.

## Health and Finances

1. **[Fixed in design 2026-12-20] Pages promise but can't be acted on.** A "Tell me when it's ready" is pointless for a
   personal app. Better: one line on what would unlock it (for example "after 3 weeks of
   using Career daily") so the page states a real condition.

## Suggested order for the next session

1. Shared loading, error and failure states (Home's Claude failures first).
2. Undo toasts for Not now and Mark done; edit and close for applications.
3. Prep: rate-and-advance, due filter, parser coverage for all sections.
4. Pace markers on weekly rings; usage warning colours on the Claude pill.
5. Focus ring and narrow-width check across all pages.
