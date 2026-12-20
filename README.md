# North Star

A personal, local-only dashboard that answers one question every morning: **what should I do next?**

- **Home**: a one-line briefing, the single *Next up* task, today's plan and this week's targets.
- **Tell Claude**: type what's going on ("low energy today", "the interview moved to Tuesday"). Claude Code reads your plan, pipeline and memory, then *proposes* changes. Nothing changes until you tick and apply them, and every apply can be undone.
- **Career**: what needs you today, every application grouped by stage, prep progress, weekly routine.
- **Claude usage**: session and weekly limits, tokens used, and an estimate of how much more you can do before the limit resets.

Health and Finances are placeholders for later.

## Your data stays out of the repo

The code has no personal data. Everything personal lives in a data folder, `~/.north-star/` by default (override with `NORTH_STAR_HOME`):

| File | What |
|---|---|
| `north-star.db` | SQLite: tasks, applications, metrics, Claude's proposals, settings |
| `context.md` | Your planner context (who you are, goals, how plans should change). Imported into the database on first run; edit the database copy after that |
| `seed.json` | Optional starting data, loaded once with `north-star seed` |
| `limits.json` | Latest plan-limit snapshot, written by the status line command |

`testdata/sample-seed.json` shows the seed format with made-up data.

## Requirements

Go 1.27+, Node 22 with pnpm, and [Claude Code](https://code.claude.com) installed and logged in (Tell Claude runs it headlessly on your own plan, so there's no API key).

## Setup

```sh
make build                                   # builds the UI and bin/north-star
./bin/north-star seed ~/.north-star/seed.json   # optional, once
./bin/north-star config claude_cwd ~/path/where/you/usually/run/claude
./bin/north-star serve                       # http://127.0.0.1:7474
```

`claude_cwd` decides which Claude Code memory and project settings Tell Claude loads.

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
                          get_goals, propose_changes (proposals only)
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
