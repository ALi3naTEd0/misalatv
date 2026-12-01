# Couchlog

Your own TV watch history. Couchlog listens to an **LG webOS TV**, an **Android TV / Google TV box** and **Plex**, records every viewing in a local database, works out what was playing, and sends it to **Trakt** and **Simkl** by external ID. It also shows what you watch as your **Discord** status.

Why: streaming apps on TVs rarely say *what* is playing (webOS never does; on Android TV some apps publish a title, Netflix doesn't), HBO Max keeps no watch history, and scrobblers miss things or match the wrong title. Couchlog keeps your own record, so nothing is lost and corrections are easy.

It is one Go binary with the dashboard built in (Svelte, served on `127.0.0.1:7791`, installable as a PWA).

| Source | How | What it knows |
|---|---|---|
| LG webOS TV | SSAP over the LAN | app, playing/paused |
| Android TV / Google TV box | ADB over the LAN | app, playing/paused, real position, resolution, codec, HDR and audio format (Dolby Digital+, Atmos…), title when the app publishes it |
| Plex | library database + HTTP | exact title and IDs, live position |
| Netflix (optional) | your account's viewing activity | the exact episode |

## What it does

- **Identifies by itself** when it can: the title the app publishes, Netflix's activity, an alias you taught it, the episode **name** (trusted over the app's number), a title that is unique on that app's catalog in your country (TMDB watch providers), or the next episode of what you are watching. Otherwise the dashboard asks you, with TMDB + IMDb search or a pasted link.
- **Sends** identified viewings to Trakt and Simkl, each in one of two ways: **at the end** (once the session ends and you watched enough of it) or **live** (scrobble: your profile shows "watching now" while it plays, from the box and Plex, and the end-of-session check makes sure it reached your history once). What counts as watched is yours to choose: 80 % (Trakt's and Simkl's rule), 85 % or 90 % (Plex's). Pieces of one viewing (pauses, reconnects) count once. Corrections take the wrong entry back out.
- **Dashboard:** now playing with quality ("4K UHD · HEVC · Dolby Vision", audio format; from Plex also channels and bitrate), percent watched, an "ends at" clock and a Share button (X, Bluesky, Threads, WhatsApp, Telegram, Facebook, copy), up next, history with filters and CSV / Letterboxd export, insights (hours, services and what they cost you), service profiles, and **Settings**, which finds TVs and boxes on your network and connects **Trakt, Simkl and Plex with a code** (like a TV app: type it on the service's page or scan the QR; no passwords, no tokens to look for, no files to edit). An open dashboard reloads itself after an update.
- **Discord:** "Watching HBO Max", then the real title, episode and poster once known, through Couchlog's own Discord application.
- **Devices follow their own address:** if the TV or the box gets a new IP (DHCP, a router change), Couchlog finds it again by its serial / UUID and saves the new address.

## Install

You need [Go](https://go.dev/dl/) 1.26 or newer. The dashboard is already built into the repo, so Node is only needed to change it.

```bash
git clone https://github.com/ALi3naTEd0/tv-discord-presence.git
cd tv-discord-presence/couchlog
go build -o ~/.local/bin/couchlog ./cmd/couchlog
couchlog server
```

The first run opens <http://127.0.0.1:7791> on a setup assistant (later **Settings** in the menu): language and country, your TVs (it finds them on the network), Plex, Netflix, and Trakt / Simkl. Each step saves as you go and Couchlog restarts by itself to use it. The settings land in `~/.config/couchlog/config.toml` (secrets in the `.env` next to it); [`config.example.toml`](couchlog/config.example.toml) documents every key. To keep it running on Linux:

```bash
cp ../systemd/couchlog.service ~/.config/systemd/user/
systemctl --user enable --now couchlog
```

Packages (GoReleaser, Docker, AUR) are planned.

### Accounts and keys

- **Trakt, Simkl, Plex:** Settings → **Connect** shows a code; type it on trakt.tv/activate, simkl.com/pin or plex.tv/link (or scan the QR) and allow Couchlog. Couchlog's own apps are built in (their client IDs are public), Trakt and Simkl tokens renew themselves, and **Sign out** forgets them. On a computer without a screen: `couchlog connect trakt|simkl`. Couchlog's sign-ins live in `~/.config/couchlog/tokens/` (mode 600).
  Until you connect, Couchlog still uses what an older setup had: the token of [trakt-scrobbler](https://github.com/iamkroot/trakt-scrobbler) (renewed by running `trakts auth`) and a Simkl `token.json` + `SIMKL_CLIENT_ID`.
- **TMDB:** Couchlog's own key is built into release builds, so you never see it. A build of your own needs `COUCHLOG_TMDB_KEY` (environment or one of the `env_files`); Settings asks for it only then.
- **Plex** without Connect: `COUCHLOG_PLEX_TOKEN`, or "Use a token instead" in Settings.

Secrets never go in `config.toml`, so it can be shared.

## Devices

**LG webOS:** nothing to enable on recent models. Give the TV a fixed IP, add it as a `webos` device, and accept **"Allow this device to connect?"** with the remote the first time. The client key is saved to `key_file`. Couchlog only reads; it never sends commands to the TV.

**Android TV / Google TV:** on the box, enable Developer options (press *Build* 7 times) and **USB debugging**, which also opens ADB on port 5555. Add it as an `androidtv` device and tick **"Always allow from this computer"** on the first prompt.

**Settings** in the dashboard scans your network for both (SSDP, DIAL and ADB) and adds them without editing the file.

**Plex:** Settings → Connect Plex. No webhook and no Plex Pass: Couchlog asks Plex itself, reading what plays every few seconds and importing what Plex recorded every 5 minutes, from any device on your account. Plex is not captured from the box, to avoid duplicates.

## Commands

```
couchlog server [-listen addr]    listen to the TVs, import Plex, serve the dashboard
couchlog connect netflix          sign in to Netflix in Couchlog's own window
couchlog connect trakt|simkl      sign in with a code, like Connect in Settings
couchlog check [-days 7]          what Trakt and Simkl already have (read-only)
couchlog init --from-tvpresence   settings from the old Python version's config
couchlog import [history.db]      bring in the old Python version's history
couchlog compare                  compare against the old Python version, session by session
couchlog replay [-accept] [-v]    the matcher over your real history: what it would now get wrong
```

### Changing the matcher

Automatic identification sends to Trakt without asking, so a rule tried only on made-up titles is not enough. `couchlog replay` runs it over every session you watched and compares with what each one really was (what you confirmed, or what Plex knew):

- **WRONG**: it would name something else. Always a failure, never accepted.
- **NEW**: it names a session nobody identified (a YouTube video, a hidden one).
- **LOST**: it used to name it right and now asks.

NEW and LOST fail until you look and accept them (`-accept`). TMDB's answers are saved, so a change in the result is the code's, not TMDB's (`-refresh` asks TMDB again). The cases and accepted results stay in `~/.config/couchlog/replay/`: they are your watch history and never go in the repository. On your own machine, `couchlog/install.sh` runs the tests and the replay and installs only if both pass.

## Full-history reconciliation

`tvsync_reconcile.py` compares your **whole** Trakt and Simkl histories, with Plex as a witness, and builds batches to make them match. It is a separate Python script (stdlib only); see [docs/reconcile.md](docs/reconcile.md).

## Docs

- [docs/go-design.md](docs/go-design.md): architecture, identification rules, store and API
- [docs/gotchas.md](docs/gotchas.md): what webOS, ADB, Plex, Trakt and Simkl really do
- [docs/reconcile.md](docs/reconcile.md): the reconciliation CLI

## History

Couchlog began as two Python services, `tvpresence` (devices + Discord) and `tvhistory` (the dashboard). The Go version replaced them on 2026-11-27. The Python code is kept at the [`python-final`](https://github.com/ALi3naTEd0/tv-discord-presence/tree/python-final) tag.

## License

[MIT](LICENSE)
