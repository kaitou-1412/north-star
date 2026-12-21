// Command north-star runs the North Star dashboard.
//
//	north-star serve                 run the web app on http://127.0.0.1:7474
//	north-star mcp                   serve the MCP tools over stdio (Claude Code starts this)
//	north-star seed <file.json>      load a seed file into an empty database
//	north-star import <file.json>    load goals, a learning path and other plan data (safe to repeat)
//	north-star config <key> [value]  read or set a setting (e.g. claude_cwd)
//	north-star statusline            Claude Code status line: saves plan limits, prints a short line
//
// All personal data lives in the data directory (default ~/.north-star),
// never in this repository.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/kaitou-1412/north-star/internal/api"
	"github.com/kaitou-1412/north-star/internal/app"
	"github.com/kaitou-1412/north-star/internal/claude"
	"github.com/kaitou-1412/north-star/internal/mcp"
	"github.com/kaitou-1412/north-star/internal/store"
	"github.com/kaitou-1412/north-star/internal/usage"
	"github.com/kaitou-1412/north-star/internal/weather"
	"github.com/kaitou-1412/north-star/web"
)

const version = "0.2.0"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "north-star:", err)
		os.Exit(1)
	}
}

func defaultDataDir() string {
	if d := os.Getenv("NORTH_STAR_HOME"); d != "" {
		return d
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".north-star")
}

func run(args []string) error {
	if len(args) == 0 {
		args = []string{"serve"}
	}
	cmd, rest := args[0], args[1:]
	fs := flag.NewFlagSet(cmd, flag.ExitOnError)
	dataDir := fs.String("data", defaultDataDir(), "data directory")
	dbPath := fs.String("db", "", "database path (default <data>/north-star.db)")
	addr := fs.String("addr", "127.0.0.1:7474", "listen address (serve)")
	fs.Parse(rest)
	if *dbPath == "" {
		*dbPath = filepath.Join(*dataDir, "north-star.db")
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	switch cmd {
	case "statusline":
		return statusline(os.Stdin, os.Stdout, *dataDir)
	case "serve", "mcp", "seed", "import", "config":
	default:
		return fmt.Errorf("unknown command %q (serve, mcp, seed, import, config, statusline)", cmd)
	}

	st, err := store.Open(*dbPath)
	if err != nil {
		return err
	}
	defer st.Close()
	ctx := context.Background()

	switch cmd {
	case "mcp":
		return (&mcp.Server{Store: st, Prep: &app.PrepFiles{}, Version: version}).Serve(ctx, os.Stdin, os.Stdout)
	case "seed":
		if fs.NArg() != 1 {
			return errors.New("usage: north-star seed <file.json>")
		}
		if err := st.SeedFromFile(ctx, fs.Arg(0)); err != nil {
			return err
		}
		fmt.Println("seeded", *dbPath)
		return nil
	case "import":
		if fs.NArg() != 1 {
			return errors.New("usage: north-star import <file.json>")
		}
		if err := st.ImportFromFile(ctx, fs.Arg(0)); err != nil {
			return err
		}
		fmt.Println("imported", fs.Arg(0))
		return nil
	case "config":
		switch fs.NArg() {
		case 1:
			v, err := st.Setting(ctx, fs.Arg(0), "")
			fmt.Println(v)
			return err
		case 2:
			return st.SetSetting(ctx, fs.Arg(0), fs.Arg(1))
		}
		return errors.New("usage: north-star config <key> [value]")
	}
	return serve(st, log, *dataDir, *dbPath, *addr)
}

func serve(st *store.Store, log *slog.Logger, dataDir, dbPath, addr string) error {
	ctx := context.Background()
	if err := importContext(ctx, st, dataDir, log); err != nil {
		return err
	}
	if err := st.FailInterrupted(ctx); err != nil {
		return err
	}
	self, err := os.Executable()
	if err != nil {
		return err
	}
	self, _ = filepath.EvalSymlinks(self)
	home, _ := os.UserHomeDir()
	chatDir, _ := st.Setting(ctx, "claude_cwd", home)
	runner := &claude.Runner{
		Store: st, ClaudeBin: "claude", SelfBin: self, DBPath: dbPath, DataDir: dataDir,
		Cwd: chatDir, Timeout: 2 * time.Minute, Log: log,
	}
	if _, err := runner.MCPConfigPath(); err != nil {
		return err
	}
	srv := &api.Server{
		Store: st, Runner: runner, Log: log, Web: web.Dist(),
		Usage:      usage.NewScanner(filepath.Join(home, ".claude", "projects")),
		LimitsPath: filepath.Join(dataDir, "limits.json"),
		ChatDir:    chatDir,
		Prep:       &app.PrepFiles{},
		Restart:    restartInfo(),
		DataDir:    dataDir,
		Weather:    &weather.Client{},
	}
	queueCtx, stopQueue := context.WithCancel(ctx)
	defer stopQueue()
	go srv.RunQueued(queueCtx)
	go srv.RecordUsageEvery(queueCtx, 6*time.Hour) // keeps daily token totals past Claude Code's log window
	hs := &http.Server{Addr: addr, Handler: srv.Routes(), ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- hs.ListenAndServe() }()
	log.Info("north-star running", "url", "http://"+addr, "db", dbPath, "claude_cwd", chatDir)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	select {
	case err := <-errc:
		return err
	case <-sig:
	}
	shutdown, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return hs.Shutdown(shutdown)
}

// restartInfo names the command that starts this server again. launchd sets
// XPC_SERVICE_NAME to the job's label (Terminal apps set it to "0").
func restartInfo() api.Restart {
	if label := os.Getenv("XPC_SERVICE_NAME"); label != "" && label != "0" {
		return api.Restart{Command: fmt.Sprintf("launchctl kickstart -k gui/%d/%s", os.Getuid(), label), Managed: true}
	}
	return api.Restart{Command: "./bin/north-star serve"}
}

// importContext loads <data>/context.md into the database once.
func importContext(ctx context.Context, st *store.Store, dataDir string, log *slog.Logger) error {
	body, err := st.Context(ctx)
	if err != nil || body != "" {
		return err
	}
	p := filepath.Join(dataDir, "context.md")
	b, err := os.ReadFile(p)
	if errors.Is(err, os.ErrNotExist) {
		log.Warn("no planner context yet; Tell Claude works better with one", "expected", p)
		return nil
	}
	if err != nil {
		return err
	}
	log.Info("imported planner context", "from", p)
	return st.SetContext(ctx, string(b))
}

// statusline is Claude Code's status line command: it saves the plan limits
// for the usage page and prints a short line for the terminal.
func statusline(in io.Reader, out io.Writer, dataDir string) error {
	b, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	os.MkdirAll(dataDir, 0o700)
	l, err := usage.SaveLimits(b, filepath.Join(dataDir, "limits.json"), time.Now())
	if err != nil {
		fmt.Fprintln(out, "North Star")
		return nil // never break Claude Code's status line
	}
	var parts []string
	if l != nil && l.FiveHour != nil {
		parts = append(parts, fmt.Sprintf("session %.0f%%", l.FiveHour.UsedPercentage))
	}
	if l != nil && l.SevenDay != nil {
		parts = append(parts, fmt.Sprintf("week %.0f%%", l.SevenDay.UsedPercentage))
	}
	if len(parts) == 0 {
		fmt.Fprintln(out, "North Star")
		return nil
	}
	fmt.Fprintln(out, strings.Join(parts, " · "))
	return nil
}
