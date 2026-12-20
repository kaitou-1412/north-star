-- North Star schema, version 1. Every personal value lives in this database,
-- which sits outside the repository (default ~/.north-star/north-star.db).

CREATE TABLE IF NOT EXISTS settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

-- The planner context Claude reads on every "Tell Claude" run.
CREATE TABLE IF NOT EXISTS context (
    id         INTEGER PRIMARY KEY CHECK (id = 1),
    body_md    TEXT NOT NULL,
    updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS tasks (
    id            INTEGER PRIMARY KEY,
    plan_date     TEXT NOT NULL,              -- YYYY-MM-DD, local time
    position      INTEGER NOT NULL,
    title         TEXT NOT NULL,
    area          TEXT NOT NULL DEFAULT '',   -- e.g. "Career · DSA"
    why           TEXT NOT NULL DEFAULT '',
    est_min       INTEGER NOT NULL DEFAULT 30,
    metric_key    TEXT NOT NULL DEFAULT '',   -- logged to metrics when done
    metric_amount REAL NOT NULL DEFAULT 0,
    done_at       TEXT,
    skipped_at    TEXT,
    created_at    TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS tasks_by_date ON tasks (plan_date, position);

-- Default plan for each weekday (0 = Sunday ... 6 = Saturday).
CREATE TABLE IF NOT EXISTS routine_tasks (
    id            INTEGER PRIMARY KEY,
    weekday       INTEGER NOT NULL CHECK (weekday BETWEEN 0 AND 6),
    position      INTEGER NOT NULL,
    title         TEXT NOT NULL,
    area          TEXT NOT NULL DEFAULT '',
    why           TEXT NOT NULL DEFAULT '',
    est_min       INTEGER NOT NULL DEFAULT 30,
    metric_key    TEXT NOT NULL DEFAULT '',
    metric_amount REAL NOT NULL DEFAULT 0
);

-- Human-readable weekly routine shown on the Career page.
CREATE TABLE IF NOT EXISTS routine (
    id         INTEGER PRIMARY KEY,
    position   INTEGER NOT NULL,
    when_label TEXT NOT NULL,
    what       TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS applications (
    id          INTEGER PRIMARY KEY,
    company     TEXT NOT NULL,
    role        TEXT NOT NULL DEFAULT '',
    stage       TEXT NOT NULL CHECK (stage IN ('drafted','applied','interviewing','offer','closed')),
    last_touch  TEXT,                       -- YYYY-MM-DD
    next_action TEXT NOT NULL DEFAULT '',
    next_date   TEXT,                       -- YYYY-MM-DD; NULL with an action = "no date"
    note        TEXT NOT NULL DEFAULT '',
    created_at  TEXT NOT NULL,
    updated_at  TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS milestones (
    id       INTEGER PRIMARY KEY,
    position INTEGER NOT NULL,
    label    TEXT NOT NULL,
    value    REAL NOT NULL DEFAULT 0,
    total    REAL NOT NULL,
    note     TEXT NOT NULL DEFAULT ''
);

-- Weekly targets; progress comes from metrics.
CREATE TABLE IF NOT EXISTS targets (
    key      TEXT PRIMARY KEY,
    position INTEGER NOT NULL,
    label    TEXT NOT NULL,
    goal     REAL NOT NULL
);

CREATE TABLE IF NOT EXISTS metrics (
    id     INTEGER PRIMARY KEY,
    key    TEXT NOT NULL,
    date   TEXT NOT NULL,                   -- YYYY-MM-DD
    value  REAL NOT NULL,
    source TEXT NOT NULL DEFAULT ''         -- "task:12", "manual", "claude"
);
CREATE INDEX IF NOT EXISTS metrics_by_date ON metrics (date, key);

-- Every "Tell Claude" note, Claude's proposal, and what was applied.
CREATE TABLE IF NOT EXISTS inbox (
    id             INTEGER PRIMARY KEY,
    created_at     TEXT NOT NULL,
    note           TEXT NOT NULL,
    status         TEXT NOT NULL CHECK (status IN ('thinking','ready','applied','dismissed','failed','undone')),
    rationale      TEXT NOT NULL DEFAULT '',
    proposals_json TEXT NOT NULL DEFAULT '[]',
    applied_json   TEXT NOT NULL DEFAULT '[]', -- indexes of the proposals that were applied
    undo_json      TEXT NOT NULL DEFAULT '[]',
    error          TEXT NOT NULL DEFAULT '',
    session_id     TEXT NOT NULL DEFAULT '',
    applied_at     TEXT,
    finished_at    TEXT
);
