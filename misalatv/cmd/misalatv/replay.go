package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/ALi3naTEd0/misalatv/internal/config"
	"github.com/ALi3naTEd0/misalatv/internal/identify"
	"github.com/ALi3naTEd0/misalatv/internal/replay"
)

// replayCmd runs automatic identification over your real history and fails
// when it would now send something wrong, or behaves differently from what
// you accepted. Run it before installing a change to the matcher.
func replayCmd(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("replay", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", defaultConfig(), "settings file")
	dbPath := fs.String("db", "", "misala.tv database (default: the settings' one)")
	legacy := fs.String("legacy", defaultLegacy(), "tvpresence history to add, if it exists (\"\" = none)")
	accept := fs.Bool("accept", false, "accept the results as they are now (never a WRONG one)")
	refresh := fs.Bool("refresh", false, "ask TMDB again instead of the saved answers")
	files := fs.String("files", "", "identify the video files of this list instead (see replayfiles.go)")
	all := fs.Bool("v", false, "list every case, not only the ones to look at")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		return err
	}
	key := cfg.Secret("MISALATV_TMDB_KEY", "TMDB_API_KEY")
	if key == "" {
		return errors.New("replay needs the TMDB key (MISALATV_TMDB_KEY)")
	}
	if *dbPath == "" {
		*dbPath = cfg.DB
	}
	if *dbPath == "" {
		*dbPath = defaultDB()
	}
	dir := filepath.Join(filepath.Dir(*cfgPath), "replay") // your history: never in the repository
	cachePath, basePath := filepath.Join(dir, "tmdb-cache.json"), filepath.Join(dir, "accepted.json")
	if *files != "" {
		cachePath = filepath.Join(dir, "files-cache.json")
	}

	cases, err := replay.FromMisalatv(ctx, *dbPath)
	if err != nil {
		return err
	}
	if *legacy != "" {
		old, err := replay.FromTVPresence(ctx, *legacy)
		switch {
		case err == nil:
			cases = replay.Merge(cases, old)
		case errors.Is(err, os.ErrNotExist):
		default:
			return err
		}
	}
	cases = replay.Merge(cases)

	if *refresh {
		os.Remove(cachePath)
	}
	cache, err := replay.OpenCache(&identify.TMDB{Key: key, Language: cfg.Language}, cachePath)
	if err != nil {
		return err
	}
	if *files != "" {
		id := &identify.Identifier{Catalog: cache, Region: cfg.Country()}
		if err := replayFiles(ctx, id, *files, stdout); err != nil {
			return err
		}
		return cache.Save()
	}
	base, err := replay.LoadBaseline(basePath)
	if err != nil {
		return err
	}
	rs := replay.Run(ctx, cache, cfg.Country(), cases, base)
	if err := cache.Save(); err != nil {
		return err
	}

	failed := 0
	for _, r := range rs {
		if r.Failed() {
			failed++
		}
		if !*all && r.Verdict == "ok" {
			continue
		}
		c := r.Case
		was := c.Was
		if was == "" {
			was = "unidentified"
			if c.Ignored {
				was = "hidden"
			}
		}
		line := fmt.Sprintf("%-7s %s  %s  %q", r.Verdict, c.Started.Format("2006-01-02"), c.App, c.Title)
		if c.Sub != "" {
			line += fmt.Sprintf(" / %q", c.Sub)
		}
		if c.Season > 0 || c.Episode > 0 {
			line += fmt.Sprintf(" S%dE%d", c.Season, c.Episode)
		}
		line += fmt.Sprintf("\n        was %s, now %s", was, r.Now)
		if r.Before != nil && r.Before.String() != r.Now.String() {
			line += ", accepted " + r.Before.String()
		}
		if r.Err != nil {
			line += "\n        " + r.Err.Error()
		}
		fmt.Fprintln(stdout, line)
	}
	fmt.Fprintf(stdout, "%s (TMDB asked %d times, the rest saved)\n", replay.Summary(rs), cache.Misses)

	if *accept {
		if err := replay.SaveBaseline(basePath, rs); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "accepted:", basePath)
		for _, r := range rs {
			if r.Verdict == "WRONG" || r.Verdict == "error" {
				return errors.New("a WRONG result is never accepted: fix the matcher")
			}
		}
		return nil
	}
	if failed > 0 {
		return fmt.Errorf("%d to look at (if they are right: misalatv replay -accept)", failed)
	}
	return nil
}
