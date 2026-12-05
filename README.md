# MiSalaTV

**Your own TV watch history, and where to watch anything, in every country.**

*MiSalaTV was called Couchlog until December 2026. An existing Couchlog install moves its settings and history over on its own the first time MiSalaTV starts.*

MiSalaTV listens to your **LG webOS TV**, your **Android TV / Google TV box**, your **Roku** and **Plex**, works out what you watched (even from apps that never say, like Netflix and Prime Video), keeps it in a local database, and sends it to **Trakt** and **Simkl** by ID. It runs on your computer, with a dashboard in the browser, and your history never leaves it. An optional free account on misala.tv lets you open the dashboard from anywhere; it passes requests to your computer and keeps nothing ([how it works](docs/architecture.md)).

> **Beta.** It works every day on the author's setup. Expect rough edges, and please [open an issue](https://github.com/ALi3naTEd0/misalatv/issues) when something is off.

## What you get

- **Where to watch, every country at once.** Search any movie or show and see every service that streams it, free or to rent or buy, country by country, with the services you have marked. If it streams in another country, a VPN gets you there. Works from the first minute, without a TV.
- **A history that doesn't miss things.** Every viewing on the TV is recorded, even when the app doesn't say what is playing (webOS never does; Netflix and Prime Video don't). MiSalaTV reads your Netflix activity and Prime Video watch history to name the exact episode, uses the episode **name** over the app's number, and asks you only when it isn't sure.
- **Trakt and Simkl, done right.** Sent by ID, at the end or live ("watching now"), once you watched enough of it (80 %, 85 % or 90 %). Pauses and reconnects count once. Hide a session that wasn't you ("Not mine") and it comes back out of Trakt and Simkl, progress included.
- **Your list.** One list from your Trakt, Simkl and Plex watchlists plus MiSalaTV's own, telling you what is on your services now and what **just arrived** on one.
- **For you.** Suggestions from what you finished (and what you gave up on), only from services you have.
- **What it costs.** Hours per service and what each hour really costs you, with services shared with you counted as yours at no cost.
- **Now playing** with real quality from the box (4K, HDR / Dolby Vision, Atmos), an "ends at" clock, up next, insights, CSV and Letterboxd export, and your **Discord** status showing what you watch.

| Source | How | What it knows |
|---|---|---|
| LG webOS TV | SSAP over the LAN | app, playing/paused |
| Android TV / Google TV box | ADB over the LAN | app, playing/paused, real position, resolution, codec, HDR and audio format, the title when the app publishes it |
| Roku (stick, box or Roku TV) | ECP over the LAN | app, playing/paused, position and length, resolution, codec and audio format |
| Plex | its own API | exact title and IDs, live position |
| Netflix (optional) | your account's viewing activity | the exact episode |
| Prime Video (optional) | your account's watch history | the exact title and episode |

## Install

Get it from the [latest release](https://github.com/ALi3naTEd0/misalatv/releases): on **macOS** and **Windows** use the installer (see below), which also starts MiSalaTV on its own. On **Linux** (or to try it without installing), download the archive for your system, unpack it and run:

```bash
./misalatv server
```

Then open <http://127.0.0.1:7791>. The first run opens a setup assistant: language and country, your TVs (it finds them on your network), Plex, Netflix, Prime Video, Trakt and Simkl. Every step is optional and saves as you go. Release builds have everything built in: no API keys, no tokens to copy, no files to edit.

**Keep it running on Linux:**

```bash
install -m 755 misalatv ~/.local/bin/misalatv
mkdir -p ~/.config/systemd/user && cp misalatv.service ~/.config/systemd/user/
systemctl --user enable --now misalatv
```

**On macOS:** download `misalatv_…_macos.pkg` and open it. It installs MiSalaTV for Apple silicon and Intel, starts it every time you sign in, and opens the dashboard. MiSalaTV runs in the background with no window of its own: **MiSalaTV** in Applications (or Launchpad) opens the dashboard again, at http://127.0.0.1:7791, and starts MiSalaTV first if it isn't running. It needs macOS 12 (Monterey) or newer. It is not signed yet, so the first time macOS says it can't verify the developer: open **System Settings → Privacy & Security**, click **Open Anyway** next to the MiSalaTV message, and open the package again. When macOS asks whether MiSalaTV may find devices on your local network, say **Allow**: that is how it sees your TVs. Logs are in `~/Library/Logs/MiSalaTV`; to remove it, run `sudo misalatv-uninstall` (add `--all` to delete your history too).

**On Windows:** download `misalatv_…_windows_setup.exe` and run it. It installs MiSalaTV for your user (no administrator needed), starts it in the background every time you sign in, and adds **MiSalaTV** to the Start menu to open the dashboard. It is not signed yet, so SmartScreen may say "Windows protected your PC": click **More info → Run anyway**. If Windows Firewall asks about MiSalaTV, allow it on private networks so it can see your TVs. Logs are in `%LOCALAPPDATA%\MiSalaTV\Logs`; remove it from **Settings → Apps** (your history stays in `%APPDATA%\misalatv`).

Netflix and Prime Video sign in through a window of Chrome, Edge, Brave or Chromium, so one of them must be installed for those two.

The dashboard starts on this computer only (`127.0.0.1:7791`). Two ways to open it somewhere else:

- **From anywhere: misala.tv.** In **Settings → misala.tv**, choose **Connect**: MiSalaTV shows a code. Sign in on the site with a passkey or an email link and type it. From then on, signing in there opens your MiSalaTV on any phone or browser, on mobile data too, and it installs as an app. MiSalaTV opens the connection itself, so there are no ports to forward and no VPN. Your history stays on your computer: the site only passes requests to it.
- **At home, without an account: Remote access.** Turn on **Settings → Remote access**: it opens the dashboard to your home network and shows the address to type on the phone. The dashboard has no password, so each new device is allowed once: it shows a code, and you allow it from the computer (or from a device already allowed). Never forward the port on your router.

[docs/architecture.md](docs/architecture.md) has diagrams of both.

**From source:** you need [Go](https://go.dev/dl/) 1.26+ (the dashboard is already built into the repo, so Node is only needed to change it), plus a free [TMDB API key](https://www.themoviedb.org/settings/api), which Settings asks for:

```bash
git clone https://github.com/ALi3naTEd0/misalatv.git
cd misalatv/misalatv
go build -o ~/.local/bin/misalatv ./cmd/misalatv
```

Settings land in `~/.config/misalatv/config.toml` (secrets in the `.env` next to it); [`config.example.toml`](misalatv/config.example.toml) documents every key.

### Accounts and keys

- **Trakt, Simkl, Plex:** Settings → **Connect** shows a code; type it on trakt.tv/activate, simkl.com/pin or plex.tv/link (or scan the QR) and allow MiSalaTV. MiSalaTV's own apps are built in (their client IDs are public), Trakt and Simkl tokens renew themselves, and **Sign out** forgets them. On a computer without a screen: `misalatv connect trakt|simkl`. MiSalaTV's sign-ins live in `~/.config/misalatv/tokens/` (mode 600).
  Until you connect, MiSalaTV still uses what an older setup had: the token of [trakt-scrobbler](https://github.com/iamkroot/trakt-scrobbler) (renewed by running `trakts auth`) and a Simkl `token.json` + `SIMKL_CLIENT_ID`.
- **TMDB:** MiSalaTV's own key is built into release builds, so you never see it. A build of your own needs `MISALATV_TMDB_KEY` (environment or one of the `env_files`); Settings asks for it only then.
- **Netflix and Prime Video:** optional. You sign in yourself in a browser window MiSalaTV opens, and MiSalaTV keeps that session to read your own viewing history every few minutes while a session waits to be identified. Your password never reaches MiSalaTV. Reading your own account this way is not an official API: if Netflix or Amazon change their pages it can stop working until MiSalaTV is updated.
- **Plex** without Connect: `MISALATV_PLEX_TOKEN`, or "Use a token instead" in Settings.

Secrets never go in `config.toml`, so it can be shared.

## Devices

**LG webOS:** nothing to enable on recent models. Give the TV a fixed IP, add it as a `webos` device, and accept **"Allow this device to connect?"** with the remote the first time. The client key is saved to `key_file`. MiSalaTV only reads; it never sends commands to the TV.

**Android TV / Google TV:** on the box, enable Developer options (press *Build* 7 times) and **USB debugging**, which also opens ADB on port 5555. Add it as an `androidtv` device and tick **"Always allow from this computer"** on the first prompt.

**Settings** in the dashboard scans your network for both (SSDP, DIAL and ADB) and adds them without editing the file.

**Plex:** Settings → Connect Plex. No webhook and no Plex Pass: MiSalaTV asks Plex itself, reading what plays every few seconds and importing what Plex recorded every 5 minutes, from any device on your account. Plex is not captured from the box, to avoid duplicates.

## Commands

```
misalatv server [-listen addr]    listen to the TVs, import Plex, serve the dashboard
misalatv version                  which MiSalaTV this is
misalatv connect netflix          sign in to Netflix in MiSalaTV's own window
misalatv connect trakt|simkl      sign in with a code, like Connect in Settings
misalatv check [-days 7]          what Trakt and Simkl already have (read-only)
misalatv init --from-tvpresence   settings from the old Python version's config
misalatv import [history.db]      bring in the old Python version's history
misalatv compare                  compare against the old Python version, session by session
misalatv replay [-accept] [-v]    the matcher over your real history: what it would now get wrong
```

### Changing the matcher

Automatic identification sends to Trakt without asking, so a rule tried only on made-up titles is not enough. `misalatv replay` runs it over every session you watched and compares with what each one really was (what you confirmed, or what Plex knew):

- **WRONG**: it would name something else. Always a failure, never accepted.
- **NEW**: it names a session nobody identified (a YouTube video, a hidden one).
- **LOST**: it used to name it right and now asks.

NEW and LOST fail until you look and accept them (`-accept`). TMDB's answers are saved, so a change in the result is the code's, not TMDB's (`-refresh` asks TMDB again). The cases and accepted results stay in `~/.config/misalatv/replay/`: they are your watch history and never go in the repository. On your own machine, `misalatv/install.sh` runs the tests and the replay and installs only if both pass.

## Full-history reconciliation

`tvsync_reconcile.py` compares your **whole** Trakt and Simkl histories, with Plex as a witness, and builds batches to make them match. It is a separate Python script (stdlib only); see [docs/reconcile.md](docs/reconcile.md).

## Docs

- [docs/architecture.md](docs/architecture.md): how the program at home and misala.tv fit together, with diagrams
- [docs/go-design.md](docs/go-design.md): the program's design, identification rules, store and API
- [docs/gotchas.md](docs/gotchas.md): what webOS, ADB, Plex, Trakt and Simkl really do
- [docs/reconcile.md](docs/reconcile.md): the reconciliation CLI

## History

MiSalaTV began as two Python services, `tvpresence` (devices + Discord) and `tvhistory` (the dashboard). The Go version replaced them on 2026-11-27. The Python code is kept at the [`python-final`](https://github.com/ALi3naTEd0/misalatv/tree/python-final) tag.

## Credits

Titles, posters and episodes come from [TMDB](https://www.themoviedb.org/); where titles stream comes from [JustWatch](https://www.justwatch.com/), through TMDB. This product uses the TMDB API but is not endorsed or certified by TMDB.

## License

[MIT](LICENSE)
