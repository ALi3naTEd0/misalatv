package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/ALi3naTEd0/misalatv/internal/config"
)

// allowCmd lets in a device waiting with a code, from the computer running
// MiSalaTV: for a server without a screen (a NAS, a container), where the
// first phone or laptop has nobody to approve it. `misalatv allow` lists
// the devices waiting; `misalatv allow 1234` lets that one in.
func allowCmd(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("allow", flag.ContinueOnError)
	fs.SetOutput(stderr)
	cfgPath := fs.String("config", defaultConfig(), "settings file (for the dashboard's port)")
	addr := fs.String("addr", "", "the dashboard on this computer (default: 127.0.0.1 and the port in the settings)")
	refuse := fs.Bool("refuse", false, "refuse the device instead of letting it in")
	if err := fs.Parse(args); err != nil {
		return err
	}
	base := *addr
	if base == "" {
		cfg, _, err := config.LoadOrDefault(*cfgPath)
		if err != nil {
			return err
		}
		_, port, err := net.SplitHostPort(listenAddr(cfg))
		if err != nil {
			port = "7791"
		}
		base = net.JoinHostPort("127.0.0.1", port)
	}
	base = "http://" + strings.TrimPrefix(base, "http://")
	hc := &http.Client{Timeout: 10 * time.Second}

	var st struct {
		Pending []struct {
			ID   string `json:"id"`
			Code string `json:"code"`
			Name string `json:"name"`
			IP   string `json:"ip"`
			Kind string `json:"kind"`
			// Typed: the device shows its own code, which only you know
			Typed bool `json:"typed"`
		} `json:"pending"`
	}
	if err := callLocal(ctx, hc, "GET", base+"/api/v1/remote", nil, &st); err != nil {
		return err
	}
	code := strings.TrimSpace(fs.Arg(0))
	if code == "" {
		if len(st.Pending) == 0 {
			fmt.Fprintln(stdout, "No device is waiting. Open misala.tv on the phone or computer to let in: it shows a code.")
			return nil
		}
		for _, p := range st.Pending {
			what := "dashboard"
			if p.Kind == "tv" {
				what = "TV app"
			} else if p.Kind == "phone" {
				what = "phone app"
			} else if p.Kind == "browser" {
				what = "browser extension"
			}
			shown := p.Code
			if p.Typed {
				shown = "------" // its own code: type the one its screen shows
			}
			fmt.Fprintf(stdout, "%s  %s (%s, %s)\n", printable(shown), printable(p.Name), what, printable(p.IP))
		}
		fmt.Fprintln(stdout, "Let one in with: misalatv allow <code>")
		return nil
	}
	code = strings.ReplaceAll(code, " ", "")
	// a device that shows its own 6-digit code: the one waiting for it
	// (with several, the dashboard says which is which)
	var typed []int
	for i, p := range st.Pending {
		if p.Typed {
			typed = append(typed, i)
		}
	}
	// a short code two devices happen to show: which one is not clear
	same := 0
	for _, p := range st.Pending {
		if !p.Typed && p.Code == code {
			same++
		}
	}
	if same > 1 {
		return fmt.Errorf("%d devices show the code %s: allow the right one from the dashboard", same, code)
	}
	for i, p := range st.Pending {
		match := !p.Typed && p.Code == code
		if p.Typed && len(code) == 6 {
			if len(typed) > 1 {
				return fmt.Errorf("%d devices are waiting for their code: allow them from the dashboard, which shows which is which", len(typed))
			}
			match = typed[0] == i
		}
		if !match {
			continue
		}
		if err := callLocal(ctx, hc, "POST", base+"/api/v1/remote/pending/"+p.ID, map[string]any{"allow": !*refuse, "code": code}, nil); err != nil {
			return err
		}
		if *refuse {
			fmt.Fprintf(stdout, "Refused %s.\n", printable(p.Name))
		} else if p.Kind == "tv" || p.Kind == "phone" || p.Kind == "browser" {
			fmt.Fprintf(stdout, "%s is linked: what it plays comes here.\n", printable(p.Name))
		} else {
			fmt.Fprintf(stdout, "%s is in. It opens on its own in a few seconds.\n", printable(p.Name))
		}
		return nil
	}
	return fmt.Errorf("no device is waiting with code %s (codes last a few minutes: ask again from the device)", code)
}

func callLocal(ctx context.Context, hc *http.Client, method, url string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := hc.Do(req)
	if err != nil {
		return errors.New("misala.tv is not answering on this computer: is it running? (" + err.Error() + ")")
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("misala.tv: %s %s", resp.Status, strings.TrimSpace(string(b)))
	}
	if out != nil {
		return json.Unmarshal(b, out)
	}
	return nil
}

// printable is s with control characters (a device names itself) shown as
// escapes, so a name cannot move the cursor or recolor the terminal.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) || r == 0x2028 || r == 0x2029 || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) {
			return '?'
		}
		return r
	}, s)
}
