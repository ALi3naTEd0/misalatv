package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/probe"
)

// probeCmd finds out what a TV MiSalaTV does not support yet says about
// itself, and writes a report to send back.
func probeCmd(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 || args[0] != "samsung" {
		return errors.New("usage: misalatv probe samsung [-ip addr] [-minutes 15] [-smartthings token]")
	}
	fs := flag.NewFlagSet("probe samsung", flag.ContinueOnError)
	fs.SetOutput(stderr)
	ip := fs.String("ip", "", "the TV's address (default: look for it)")
	minutes := fs.Int("minutes", 15, "how long to watch")
	st := fs.String("smartthings", "", "SmartThings personal access token (optional)")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	in := bufio.NewReader(stdin)
	ask := func(prompt string) string {
		fmt.Fprint(stdout, prompt)
		line, _ := in.ReadString('\n')
		return strings.TrimSpace(line)
	}
	if *st == "" {
		*st = ask("Opcional: si tienes un token de SmartThings (account.smartthings.com/tokens), pégalo aquí. Si no, solo Enter: ")
	}
	path := reportPath()
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt)
	defer stop()
	p := &probe.Samsung{Host: *ip, Duration: time.Duration(*minutes) * time.Minute, SmartThing: *st,
		Out: io.MultiWriter(stdout, f), In: in, Ask: ask}
	err = p.Run(ctx)
	fmt.Fprintf(stdout, "\nListo. Manda este archivo:\n  %s\n", path)
	return err
}

func reportPath() string {
	name := "misalatv-samsung-" + time.Now().Format("20060102-1504") + ".txt"
	if home, err := os.UserHomeDir(); err == nil {
		for _, d := range []string{filepath.Join(home, "Desktop"), filepath.Join(home, "Escritorio"), home} {
			if fi, err := os.Stat(d); err == nil && fi.IsDir() {
				return filepath.Join(d, name)
			}
		}
	}
	return name
}
