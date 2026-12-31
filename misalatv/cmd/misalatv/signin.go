package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"syscall"

	"github.com/ALi3naTEd0/misalatv/internal/auth"
	"github.com/ALi3naTEd0/misalatv/internal/config"
)

// signInCmd signs in to Trakt or Simkl with a code, the same as Connect in
// the dashboard, for a computer without a screen.
func signInCmd(ctx context.Context, service string, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("connect "+service, flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", defaultConfig(), "settings file")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cfg, _, err := config.LoadOrDefault(*cfgPath)
	if err != nil {
		return err
	}
	p, err := auth.New(service, cfg.Secret)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	code, err := p.Start(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "On your phone or computer, open\n\n    %s\n\nand type the code\n\n    %s\n\n", code.URL, code.UserCode)
	if code.Direct != "" {
		fmt.Fprintf(stdout, "(or open %s, with the code already in)\n\n", code.Direct)
	}
	fmt.Fprintf(stdout, "Waiting (until %s)…\n", code.ExpiresAt.Local().Format("15:04"))
	tok, err := p.Wait(ctx, code)
	if err != nil {
		return err
	}
	if err := auth.Save(cfg.TokenDir(), tok); err != nil {
		return err
	}
	if !slices.Contains(cfg.Sinks, service) {
		cfg.Sinks = append(cfg.Sinks, service)
	}
	cfg.ReadOnly = false
	if err := cfg.Save(*cfgPath); err != nil {
		return err
	}
	who := ""
	if tok.Account != "" {
		who = " as " + tok.Account
	}
	fmt.Fprintf(stdout, "Signed in to %s%s. Restart misala.tv to send there (systemctl --user restart misalatv).\n", service, who)
	return nil
}
