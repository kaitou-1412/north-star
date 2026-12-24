# North Star

A personal, local-only dashboard that answers one question every morning: **what should I do next?**

- **Home**: a one-line briefing, the single *Next up* task, today's plan and this week's targets. Every task names the goal it moves; when the plan is done, Next up and *Keep going* offer ranked next steps from the backlog (follow-ups due, blank prep answers, rings behind pace, the next project chapter, the AI path), each one click to add. Also how far each goal is, the weather with one tip, and a short thought for the time of day.
- **Tell Claude**: type what's going on ("low energy today", "the interview moved to Tuesday"). Claude Code reads your plan, pipeline and memory, then *proposes* changes. Nothing changes until you tick and apply them, and every apply can be undone.
- **Career**: what needs you today, every application grouped by stage, prep progress, weekly routine.
- **Career**: goals with honest measures, the actions that move them, an editable pipeline (add, edit, close with a reason, reopen), prep milestones and the weekly routine, which is the one copy Home and Claude read.
- **Practice with Claude**: drills need follow-ups that react to your answer, so they happen in a Claude Code chat, not on a page. Home names today's topic (due first, then new) and copies the prompt; Claude reads your prep markdown file through `get_prep`, pushes back on what you say, then proposes the rating and a one-line gap for you to approve. Missed it comes back tomorrow, needed a push in 3 days, held up in 10.
- **AI engineering**: a learning path in the order of your plan file, grouped by when to do things (`phase`: `path`, `read` or `later`), where a course or book counts as done only with a public project or blog post.
- **Projects**: System and User facing projects, each a folder whose `PLAN.md` holds the progress (`# Phase`, `## Chapter`, and a `Done when` checklist). Ticking a box in the app writes `[x]` to that line, and edits in the file show up in the app; a line changed in the file is never overwritten.
- **Claude usage**: session and weekly limits, tokens used, and an estimate of how much more you can do before the limit resets. The Claude button on every page turns orange at 80% and red at 95%.

Health and Finances are placeholders for later. Light and dark mode follow your Mac, a schedule, or a fixed choice (Appearance menu).

## Your data stays out of the repo

The code has no personal data. Everything personal lives in a data folder, `~/.north-star/` by default (override with `NORTH_STAR_HOME`):

| File | What |
|---|---|
| `north-star.db` | SQLite: tasks, applications, metrics, Claude's proposals, settings |
| `context.md` | Your planner context (who you are, goals, how plans should change). Imported into the database on first run; edit the database copy after that |
| `seed.json` | Optional starting data, loaded once with `north-star seed` |
| `plan.json` | Goals, a learning path, milestone sources and target days, loaded with `north-star import` (safe to repeat; progress is kept) |
| `limits.json` | Latest plan-limit snapshot, written by the status line command |

`testdata/sample-seed.json` shows the seed format with made-up data.

## Requirements

Go 1.27+, Node 22 with pnpm, and [Claude Code](https://code.claude.com) installed and logged in (Tell Claude runs it headlessly on your own plan, so there's no API key).

## Setup

```sh
make build                                   # builds the UI and bin/north-star
./bin/north-star seed ~/.north-star/seed.json   # optional, once
./bin/north-star import ~/.north-star/plan.json  # optional: goals and a learning path
./bin/north-star config claude_cwd ~/path/where/you/usually/run/claude
./bin/north-star config prep_file ~/path/to/interview-prep.md   # questions to practise with Claude
./bin/north-star serve                       # http://127.0.0.1:7474
```

`claude_cwd` decides which Claude Code memory and project settings Tell Claude loads.

### Start at login (macOS)

```sh
make agent        # runs north-star serve as a LaunchAgent: starts at login, restarts after a crash
make restart      # after make build, so the running copy picks up the new binary
make agent-remove # back to starting it by hand
```

The agent logs to `~/.north-star/server.log` (or `$NORTH_STAR_HOME/server.log`). It puts the folder
`claude` lives in on its PATH, so run `make agent` again if you install or move Claude Code. If
something else already serves port 7474, stop it first.

Optional Claude Code integration:

```sh
# Let your normal Claude Code chats read the dashboard and propose changes
claude mcp add --scope user north-star -- "$PWD/bin/north-star" mcp

# Feed the usage page's session/weekly percentages (in ~/.claude/settings.json)
"statusLine": { "type": "command", "command": "/absolute/path/to/bin/north-star statusline" }
```

## How it works

```
Browser (React) ──HTTP──► north-star serve (Go API, serves the UI) ──► SQLite
                                 │ on Send
                                 ▼
                          claude -p --resume <dashboard session>
                                 │ MCP (stdio)
                                 ▼
                          north-star mcp: get_today, get_pipeline,
                          get_goals, get_prep, propose_changes (proposals only)
```

- One Go binary with modes: `serve`, `mcp`, `seed`, `config`, `statusline`.
- Claude never writes your data directly. `propose_changes` validates and stores suggestions; the API applies the ones you pick in one transaction and keeps what it needs to undo them.
- The dashboard keeps its own Claude Code session (resumed between sends, restarted weekly or after 30 sends), so it never drags a long personal chat along.
- Usage percentages come from Claude Code's status line data (`rate_limits`). Token counts are summed from Claude Code's local logs, which aren't a documented interface, so the parser skips anything it doesn't recognise. Claude Code keeps about 30 days of logs.

## Development

```sh
make test     # Go tests
make vet      # go vet + TypeScript type check
cd web && pnpm dev   # UI on :5174, proxying /api to :7474
```
