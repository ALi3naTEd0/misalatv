package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	stdlog "log"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/chromium"
	"github.com/ALi3naTEd0/misalatv/internal/compare"
	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/deliver"
	"github.com/ALi3naTEd0/misalatv/internal/model"
	"github.com/ALi3naTEd0/misalatv/internal/netflix"
	"github.com/ALi3naTEd0/misalatv/internal/server"
	"github.com/ALi3naTEd0/misalatv/internal/sink"
	"github.com/ALi3naTEd0/misalatv/internal/store"
	"github.com/ALi3naTEd0/misalatv/internal/tray"
)

func defaultConfig() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "misalatv", "config.toml")
}

func defaultTvpresenceConfig() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "tvpresence", "config.toml")
}

func initCmd(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	from := fs.Bool("from-tvpresence", false, "take the TV, box, keys and Plex from tvpresence's config.toml")
	out := fs.String("config", defaultConfig(), "where to write misala.tv's settings")
	force := fs.Bool("force", false, "overwrite existing settings")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if !*from {
		return errors.New("only `misalatv init --from-tvpresence` exists for now (the setup assistant comes with the dashboard)")
	}
	if fileExists(*out) && !*force {
		return fmt.Errorf("%s already exists (use -force to overwrite)", *out)
	}
	src := defaultTvpresenceConfig()
	if fs.NArg() > 0 {
		src = fs.Arg(0)
	}
	c, err := config.FromTvpresence(src)
	if err != nil {
		return err
	}
	if err := c.Save(*out); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Wrote %s: %d device(s)", *out, len(c.Devices))
	if c.Plex != nil {
		fmt.Fprintf(stdout, ", Plex at %s", c.Plex.URL)
	}
	fmt.Fprintln(stdout, ". Nothing is sent to Trakt or Simkl (no sinks).")
	return nil
}

func serverCmd(ctx context.Context, args []string, stderr io.Writer) error {
	fs := flag.NewFlagSet("server", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", defaultConfig(), "settings file")
	debug := fs.Bool("debug", false, "verbose logs")
	listen := fs.String("listen", os.Getenv("MISALATV_LISTEN"), "dashboard address, overriding the settings (like 127.0.0.1:7791; default $MISALATV_LISTEN)")
	logFile := fs.String("log", "", "write logs to this file instead of the terminal (the Windows and macOS installers use it)")
	noBrowser := fs.Bool("no-browser", false, "do not open the dashboard on the first run")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *logFile != "" {
		f, err := openLog(*logFile)
		if err != nil {
			return err
		}
		defer f.Close()
		stderr, os.Stderr = f, f
		stdlog.SetOutput(f)
	}
	level := slog.LevelInfo
	if *debug {
		level = slog.LevelDebug
	}
	log := slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: level}))
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	var dash atomic.Value // where the dashboard is
	dash.Store("http://" + config.DefaultListen)
	var running atomic.Pointer[server.Server]
	if *logFile != "" { // installed, without a window
		defer tray.Start(tray.Options{
			Open: func() { openBrowser(dash.Load().(string)) },
			Quit: stop,
			Logf: log.Warn,
			State: func() string {
				if srv := running.Load(); srv != nil {
					return srv.Mark(ctx)
				}
				return ""
			},
		})()
	}
	var st *store.Store
	var dbPath string
	defer func() {
		if st != nil {
			st.Close()
		}
	}()
	// The setup assistant saves the settings and asks for a restart: run
	// again with them, keeping the database open.
	for first := true; ; first = false {
		cfg, found, err := config.LoadOrDefault(*cfgPath)
		if err != nil {
			return err
		}
		if st == nil {
			dbPath = cfg.DB
			if dbPath == "" { // next to the settings (the default settings: the default database)
				dbPath = filepath.Join(filepath.Dir(*cfgPath), "misalatv.db")
			}
			if st, err = store.Open(ctx, dbPath); err != nil {
				return err
			}
			log.Info("misalatv server", "version", version, "db", dbPath)
		}
		log.Info("settings", "file", *cfgPath, "found", found, "devices", len(cfg.Devices), "sinks", cfg.Sinks)
		server.ApplyPendingRestore(ctx, st, filepath.Dir(dbPath), log)
		runCtx, cancel := context.WithCancel(ctx)
		var restarted, updated atomic.Bool
		srv := server.New(cfg, st, log)
		srv.DataDir = filepath.Dir(dbPath)
		srv.Version = version
		srv.ConfigPath = *cfgPath
		srv.Listen = *listen
		srv.Restart = func() { restarted.Store(true); cancel() }
		srv.Packaged = packaged != ""
		srv.Reexec = func() { updated.Store(true); cancel() }
		addr := listenAddr(cfg)
		if *listen != "" {
			addr = *listen
		}
		url := dashURL(addr)
		dash.Store(url)
		if first && srv.SetupNeeded(ctx) {
			log.Info("first run: open the dashboard to set up misala.tv", "url", url)
			if !*noBrowser {
				openBrowser(url)
			}
		}
		running.Store(srv)
		err = srv.Run(runCtx)
		running.Store(nil) // its database may close now
		cancel()
		if updated.Load() && ctx.Err() == nil {
			st.Close()
			st = nil
			return reexec() // the new version, in this process's place
		}
		if !restarted.Load() || ctx.Err() != nil {
			return err
		}
	}
}

func listenAddr(cfg *config.Config) string {
	if l := os.Getenv("MISALATV_LISTEN"); l != "" {
		return l
	}
	if cfg.Listen == "" || cfg.Listen == "off" {
		return config.DefaultListen
	}
	return cfg.Listen
}

// dashURL is the dashboard's address for this computer's browser: one that
// listens on every address is opened on this one.
func dashURL(addr string) string {
	if host, port, err := net.SplitHostPort(addr); err == nil {
		if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
			addr = net.JoinHostPort("127.0.0.1", port)
		}
	}
	return "http://" + addr
}

func compareCmd(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("compare", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", defaultConfig(), "settings file (for the database path)")
	legacy := fs.String("legacy", defaultLegacy(), "tvpresence history.db")
	since := fs.Duration("since", 24*time.Hour, "how far back")
	diff := fs.Bool("diff", false, "only show sessions that differ")
	if err := fs.Parse(args); err != nil {
		return err
	}
	dbPath := defaultDB()
	if cfg, err := config.Load(*cfgPath); err == nil && cfg.DB != "" {
		dbPath = cfg.DB
	}
	r, err := compare.Run(ctx, dbPath, *legacy, time.Now().Add(-*since))
	if err != nil {
		return err
	}
	r.Write(stdout, *diff)
	return nil
}

func connectCmd(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) > 0 && (args[0] == "trakt" || args[0] == "simkl") {
		return signInCmd(ctx, args[0], args[1:], stdout, stderr)
	}
	if len(args) == 0 || args[0] != "netflix" {
		return errors.New("usage: misalatv connect netflix | trakt | simkl")
	}
	fs := flag.NewFlagSet("connect netflix", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", defaultConfig(), "settings file (for where misala.tv keeps its data)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	dbPath := defaultDB()
	if cfg, err := config.Load(*cfgPath); err == nil && cfg.DB != "" {
		dbPath = cfg.DB
	}
	dir := filepath.Dir(dbPath)
	path := netflix.SessionPath(dir)
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	p, err := netflix.Connect(ctx, filepath.Join(dir, "netflix-browser"), path, func(s string) { fmt.Fprintln(stdout, s) })
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Saved in %s; misala.tv reads your Netflix activity with it from now on (%s).\n", path, p.Name)
	return nil
}

// checkCmd compares what MiSalaTV identified with your Trakt and Simkl
// history, read-only: it changes nothing anywhere.
func checkCmd(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", defaultConfig(), "settings file")
	days := fs.Int("days", 7, "how far back")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	if len(cfg.Sinks) == 0 {
		cfg.Sinks = []string{"trakt", "simkl"}
	}
	sinks, errs := deliver.Sinks(cfg)
	for _, e := range errs {
		fmt.Fprintln(stderr, "skipped:", e)
	}
	dbPath := cfg.DB
	if dbPath == "" {
		dbPath = defaultDB()
	}
	st, err := store.Open(ctx, dbPath)
	if err != nil {
		return err
	}
	defer st.Close()
	watches, err := st.Watches(ctx, time.Now().AddDate(0, 0, -*days), time.Now())
	if err != nil {
		return err
	}
	var entries []sink.Entry
	labels := map[int64]string{}
	for _, w := range watches {
		times := deliver.WatchedTimes(w)
		for _, it := range w.Items {
			entries = append(entries, sink.Entry{Item: it, WatchedAt: times[it.ID]})
			l := it.Title
			if it.Kind == model.KindEpisode {
				l += fmt.Sprintf(" S%dE%d", it.Season, it.Episode)
			}
			labels[it.ID] = time.UnixMilli(times[it.ID]).Format("01-02 15:04") + "  " + l
		}
	}
	if len(entries) == 0 {
		fmt.Fprintln(stdout, "Nothing identified in that time.")
		return nil
	}
	results := map[string]map[int64]sink.Result{}
	for _, sk := range sinks {
		res, err := sk.Check(ctx, entries)
		if err != nil {
			fmt.Fprintf(stdout, "%s: %v\n", sk.Name(), err)
			continue
		}
		results[sk.Name()] = map[int64]sink.Result{}
		for _, r := range res {
			results[sk.Name()][r.ItemID] = r
		}
	}
	for _, e := range entries {
		line := fmt.Sprintf("%-60.60s", labels[e.Item.ID])
		for _, sk := range sinks {
			if r, ok := results[sk.Name()][e.Item.ID]; ok {
				line += fmt.Sprintf("  %s: %-9s", sk.Name(), r.Status)
			}
		}
		fmt.Fprintln(stdout, line)
	}
	return nil
}

// openBrowser opens the dashboard on a first run, when there is a screen.
func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		env, err := chromium.ScreenEnv()
		if err != nil {
			return
		}
		cmd = exec.Command("xdg-open", url)
		cmd.Env = env
	}
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}

// openLog opens the log file for appending, starting it over once it
// passes 10 MB so it never grows without end. It names what you watch: for
// your account only.
func openLog(path string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	flags := os.O_CREATE | os.O_WRONLY | os.O_APPEND
	if fi, err := os.Stat(path); err == nil && fi.Size() > 10<<20 {
		flags |= os.O_TRUNC
	}
	return os.OpenFile(path, flags, 0o600)
}
