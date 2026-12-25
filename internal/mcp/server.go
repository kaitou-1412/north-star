// Package mcp is a minimal Model Context Protocol server over stdio
// (newline-delimited JSON-RPC 2.0). It gives Claude read access to the plan,
// pipeline and goals, and one write tool: propose_changes, which only stores
// suggestions for the user to review.
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sync"

	"github.com/kaitou-1412/north-star/internal/app"
	"github.com/kaitou-1412/north-star/internal/store"
)

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Server serves the north-star tools.
type Server struct {
	Store   *store.Store
	Prep    *app.PrepFiles
	Version string
	mu      sync.Mutex
}

type tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func obj(props map[string]any, required ...string) map[string]any {
	m := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		m["required"] = required
	}
	return m
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

var actionSchema = map[string]any{
	"type": "object",
	"properties": map[string]any{
		"type":           map[string]any{"type": "string", "enum": []string{"add_task", "move_task", "complete_task", "update_application", "add_application", "log_metric", "rate_question", "close_application"}},
		"summary":        str("One plain sentence shown to the user, e.g. \"Move 'Workflow engine: repo setup' to Saturday\"."),
		"task_id":        map[string]any{"type": "integer", "description": "move_task, complete_task: the task id from get_today."},
		"title":          str("add_task: short, concrete task title."),
		"area":           str("add_task: e.g. \"Career · DSA\"."),
		"why":            str("add_task: why it matters now, a few words."),
		"est_min":        map[string]any{"type": "integer", "description": "add_task: estimated minutes."},
		"plan_date":      str("add_task (default today) or move_task: YYYY-MM-DD."),
		"first":          map[string]any{"type": "boolean", "description": "add_task: put it at the top of that day."},
		"metric_key":     str("add_task: the weekly target this task counts toward when the user ticks it, a target key from get_goals (for example dsa, design, apps, project). Set it whenever the task is work a target measures, so the week's progress moves by itself; omit it for anything else."),
		"metric_amount":  map[string]any{"type": "number", "description": "add_task with metric_key: how much ticking it adds, in the target's unit (problems, answers, applications or follow-ups, hours). Default 1."},
		"application_id": map[string]any{"type": "integer", "description": "update_application, close_application: id from get_pipeline."},
		"company":        str("add_application: company name."),
		"role":           str("add_application or update_application: role title."),
		"stage":          map[string]any{"type": "string", "enum": app.OpenStages, "description": "To close one, use close_application instead."},
		"next_action":    str("update_application/add_application: the next step; empty string clears it."),
		"next_date":      str("YYYY-MM-DD for the next action; empty string clears it."),
		"note":           str("update_application/add_application: the whole note; it replaces the old one, so include what should stay. close_application: what happened, in a line; it is added above the existing note."),
		"key":            str("log_metric: a target key from get_goals."),
		"value":          map[string]any{"type": "number", "description": "log_metric: amount to add."},
		"date":           str("log_metric: YYYY-MM-DD, default today."),
		"reason":         map[string]any{"type": "string", "enum": store.CloseReasons, "description": "close_application: how it ended. Closing also clears the next step and keeps the stage it reached."},
		"entry_id":       str("rate_question: the question's id from get_prep."),
		"rating":         map[string]any{"type": "string", "enum": []string{"again", "shaky", "got"}, "description": "rate_question: again = missed it (back tomorrow), shaky = needed a push (back in 3 days), got = held up under pushback (back in 10 days)."},
		"gap":            str("rate_question: one line on what was missing, so the next session starts there. Omit when nothing was."),
	},
	"required": []string{"type", "summary"},
}

var tools = []tool{
	{"get_today", "Today's date, the ordered task list (with ids, done state, estimates, the goal each moves), the Next up task, the briefing, spare minutes, how far each goal is, and the ranked backlog of next steps (when the plan is done, propose the top ones that fit the spare time; set metric_key and metric_amount from the step).", obj(map[string]any{})},
	{"get_pipeline", "Open job applications (ids, stage, last touch, next action and date) and which ones need action now.", obj(map[string]any{})},
	{"get_goals", "Career goals with their measures and next actions, weekly targets with this week's progress, prep milestones, the weekly routine with the time for tasks on each day, and the AI learning path (an item is done only with public proof).", obj(map[string]any{})},
	{"get_prep", "The user's interview question bank with ratings. No arguments: what to practise next (drill, problem, deep_dive), what's due, open gaps and blank answers. query: find questions by words in the title, scenario or section. id: one question (or a whole deep-dive) with its scenario, model answer and follow-ups. " +
		"To run a session: open with the scenario, let the user answer, push back on what they actually said one step at a time, and never show the model answer first. Afterwards propose complete_task for today's practice task and rate_question with the gap, in one propose_changes call.",
		obj(map[string]any{"id": str("A question or deep-dive id."), "query": str("Words to look for, e.g. \"idempotency\" or a scenario title.")})},
	{"propose_changes", "Store proposed changes for the user to review in the dashboard. Nothing is applied until the user approves. Call exactly once per inbox item.",
		obj(map[string]any{
			"inbox_id":  map[string]any{"type": "integer", "description": "The inbox item id from the dashboard's prompt. Omit it in a normal chat: a new item is created and shows on the dashboard's Home page."},
			"note":      str("When inbox_id is omitted: one line describing what the user told you, shown above the suggestions."),
			"rationale": str("One or two sentences naming the trade-off."),
			"actions":   map[string]any{"type": "array", "items": actionSchema},
		}, "rationale", "actions")},
}

func (s *Server) prepFiles() *app.PrepFiles {
	if s.Prep == nil {
		s.Prep = &app.PrepFiles{}
	}
	return s.Prep
}

// Serve reads requests from in and writes responses to out until in closes.
func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	enc := json.NewEncoder(out)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var req request
		if err := json.Unmarshal(line, &req); err != nil {
			enc.Encode(response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}})
			continue
		}
		if len(req.ID) == 0 {
			continue // notification, e.g. notifications/initialized
		}
		res, rerr := s.handle(ctx, req)
		s.mu.Lock()
		enc.Encode(response{JSONRPC: "2.0", ID: req.ID, Result: res, Error: rerr})
		s.mu.Unlock()
	}
	return sc.Err()
}

func (s *Server) handle(ctx context.Context, req request) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		json.Unmarshal(req.Params, &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = "2025-06-18"
		}
		return map[string]any{
			"protocolVersion": p.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "north-star", "version": s.Version},
			"instructions":    "Read the user's plan with get_today, get_pipeline and get_goals, and the interview question bank with get_prep (when the user says \"Drill me on: …\", start there). Suggest changes only through propose_changes; never claim a change was made.",
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": tools}, nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcError{-32602, "invalid params"}
		}
		out, err := s.call(ctx, p.Name, p.Arguments)
		if err != nil {
			return toolResult(err.Error(), true), nil
		}
		b, _ := json.MarshalIndent(out, "", "  ")
		return toolResult(string(b), false), nil
	}
	return nil, &rpcError{-32601, "method not found: " + req.Method}
}

func toolResult(text string, isErr bool) map[string]any {
	return map[string]any{"content": []map[string]any{{"type": "text", "text": text}}, "isError": isErr}
}

func (s *Server) call(ctx context.Context, name string, args json.RawMessage) (any, error) {
	switch name {
	case "get_today":
		h, err := app.BuildHome(ctx, s.Store, s.prepFiles())
		if err != nil {
			return nil, err
		}
		return map[string]any{"date": s.Store.Today(), "weekday": s.Store.Now().Weekday().String(), "briefing": h.Summary,
			"next_up": h.Next, "tasks": h.Tasks, "done": h.DoneCount, "total": h.Total,
			"spare_minutes": h.SpareMin, "backlog": h.Backlog, "goals": h.Goals}, nil
	case "get_pipeline":
		c, err := app.BuildCareer(ctx, s.Store, s.prepFiles())
		if err != nil {
			return nil, err
		}
		apps, err := s.Store.Applications(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"applications": apps, "needs_action_now": c.Needs, "stages": store.Stages}, nil
	case "get_goals":
		c, err := app.BuildCareer(ctx, s.Store, s.prepFiles())
		if err != nil {
			return nil, err
		}
		out := map[string]any{"career_goal": c.Goal, "goals": c.Goals, "weekly_targets": c.Targets, "milestones": c.Milestones,
			"routine": c.Routine, "time_for_tasks_minutes": c.Budget, "week_starts": store.WeekStart(s.Store.Now())}
		for _, g := range c.Goals {
			if g.Measure == "proof" {
				items, err := s.Store.Learning(ctx, g.Key)
				if err != nil {
					return nil, err
				}
				out["learning_path"] = items
			}
		}
		return out, nil
	case "get_prep":
		var p struct{ ID, Query string }
		if len(args) > 0 {
			if err := json.Unmarshal(args, &p); err != nil {
				return nil, fmt.Errorf("invalid arguments: %w", err)
			}
		}
		bank, err := app.BuildPrep(ctx, s.Store, s.prepFiles())
		if err != nil {
			return nil, err
		}
		switch {
		case p.ID != "":
			return bank.Read(p.ID)
		case p.Query != "":
			return map[string]any{"questions": bank.Search(p.Query)}, nil
		}
		return bank.Overview(), nil
	case "propose_changes":
		var p struct {
			InboxID   int64          `json:"inbox_id"`
			Note      string         `json:"note"`
			Rationale string         `json:"rationale"`
			Actions   []store.Action `json:"actions"`
		}
		if err := json.Unmarshal(args, &p); err != nil {
			return nil, fmt.Errorf("invalid arguments: %w", err)
		}
		if err := app.CheckRatings(ctx, s.Store, s.prepFiles(), p.Actions); err != nil {
			return nil, fmt.Errorf("proposal rejected, fix it and call propose_changes again: %w", err)
		}
		if p.InboxID == 0 { // called from an ordinary Claude Code chat
			if p.Note == "" {
				p.Note = "From a Claude Code chat"
			}
			for i, a := range p.Actions {
				if err := s.Store.Validate(ctx, a); err != nil {
					return nil, fmt.Errorf("proposal rejected, fix it and call propose_changes again: action %d (%s): %w", i, a.Type, err)
				}
			}
			id, err := s.Store.CreateInbox(ctx, p.Note)
			if err != nil {
				return nil, err
			}
			p.InboxID = id
		}
		if err := s.Store.Propose(ctx, p.InboxID, p.Rationale, p.Actions); err != nil {
			return nil, fmt.Errorf("proposal rejected, fix it and call propose_changes again: %w", err)
		}
		return map[string]any{"stored": true, "actions": len(p.Actions), "message": "Saved. The user will review and apply it in the dashboard."}, nil
	}
	return nil, fmt.Errorf("unknown tool %q", name)
}
