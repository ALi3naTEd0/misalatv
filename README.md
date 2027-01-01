<div align="center">

<img src="docs/img/logo.svg" width="96" alt="misala.tv">

# misala.tv

**The dashboard for everything you watch, on the TV or in the browser.**<br>
What's playing, what's next, where to find it and what it costs you. It fills itself in and stays at home.<br>
Already on Trakt or Simkl? It's their companion too: a scrobbler for your TV, your browser and Plex, and what you watch gets there by itself.

<sub>Called MiSalaTV until beta 10. The Microsoft Store still says so.</sub>

[![Release](https://img.shields.io/github/v/release/ALi3naTEd0/misalatv?include_prereleases&filter=v*&label=beta&color=2dd4bf)](https://github.com/ALi3naTEd0/misalatv/releases)
[![Downloads](https://img.shields.io/github/downloads/ALi3naTEd0/misalatv/total?color=2dd4bf)](https://github.com/ALi3naTEd0/misalatv/releases)
[![Go](https://img.shields.io/github/go-mod/go-version/ALi3naTEd0/misalatv?filename=misalatv%2Fgo.mod)](misalatv/go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)
[![Last commit](https://img.shields.io/github/last-commit/ALi3naTEd0/misalatv)](https://github.com/ALi3naTEd0/misalatv/commits/main)
[![Stars](https://img.shields.io/github/stars/ALi3naTEd0/misalatv?style=flat)](https://github.com/ALi3naTEd0/misalatv/stargazers)
[![Discord](https://img.shields.io/badge/Discord-join-5865F2?logo=discord&logoColor=white)](https://discord.gg/242PSpcWTe)

[**misala.tv**](https://misala.tv) · [**Download**](#install) · [**Create an account**](https://misala.tv/#account) · [**How it works**](docs/architecture.md) · [**Discord**](https://discord.gg/242PSpcWTe) · [**Sponsor**](https://github.com/sponsors/ALi3naTEd0) · [**Ko-fi**](https://ko-fi.com/edfortuny)

<br>

<a href="https://misala.tv/#demo"><img src="docs/img/demo.webp" width="900" alt="Demo: a film plays on the TV, misala.tv shows its title, quality and time left, and sends it to Trakt and Simkl when it ends"></a>

<sub>Demo data. Film: Sintel © Blender Foundation, durian.blender.org (CC BY 3.0)</sub>

</div>

<br>

<div align="center">

[What you get](#what-you-get) •
[How it works](#how-it-works) •
[Install](#install) •
[Open it anywhere](#open-it-anywhere) •
[Devices](#devices) •
[Browser extension](#browser-extension) •
[Commands](#commands) •
[Docs](#docs) •
[License](#license)

</div>

---

misala.tv listens to your **Android TV / Google TV** (a box, or a TV that runs it), your media server (**Plex**, **Jellyfin** or **Emby**), **Kodi**, the **video players** of the computer it runs on (VLC, mpv…) and, with its extension, **your browser**, works out what you watched (even from apps that never say, like Netflix and Prime Video), keeps it in a local database, and sends it to **Trakt** and **Simkl** by ID. It runs on your computer, with a dashboard in the browser, and your history never leaves it. An optional free account opens the dashboard from anywhere; it passes requests to your computer and keeps nothing.

> **Beta.** Tested every day on an Android TV box (Mi Box) and Plex; Jellyfin, Emby, Kodi and the video players on the computer are new. TVs that run Google TV (Sony, TCL, Hisense, Philips…) should work the same way, but have not been tried yet. LG webOS and Roku are not supported: they say only which app is open, or nothing at all. Reports from other devices are welcome.

> **Beta.** It works every day on the author's setup. Expect rough edges, and please [open an issue](https://github.com/ALi3naTEd0/misalatv/issues) when something is off, or ask on [Discord](https://discord.gg/242PSpcWTe).

## What you get

- **Where to watch, every country at once.** Search any movie or show and see every service that streams it, free or to rent or buy, country by country, with the services you have marked. If it streams in another country, a VPN gets you there. Works from the first minute, without a TV.
- **A history that doesn't miss things.** Every viewing on the TV is recorded, even when the app doesn't say what is playing (Netflix and Prime Video don't). misala.tv reads your Netflix activity and Prime Video watch history to name the exact episode, uses the episode **name** over the app's number, and asks you only when it isn't sure.
- **Trakt and Simkl, done right.** Sent by ID, at the end or live ("watching now"), once you watched enough of it (80 %, 85 % or 90 %). Pauses and reconnects count once. Hide a session that wasn't you ("Not mine") and it comes back out of Trakt and Simkl, progress included.
- **Your queue.** Found it on Netflix in Japan? Add it to your queue with that service and country: what is next, in your order, and a notice if it leaves or no longer needs the VPN.
- **Your list.** One list from your Trakt, Simkl and Plex watchlists plus misala.tv's own, telling you what is on your services now and what **just arrived** on one.
- **For you.** Suggestions from what you finished (and what you gave up on), only from services you have.
- **What it costs.** Hours per service and what each hour really costs you, with services shared with you counted as yours at no cost, and plans of free ones (Plex Pass, YouTube Premium…) only if you pay for them, or marked as yours for life.
- **Bring your history** from Letterboxd, IMDb, TV Time or a spreadsheet (Settings → Data). It counts as seen and shapes For you; it is never sent to Trakt or Simkl.
- **Now playing** with real quality from the box (4K, HDR / Dolby Vision, Atmos), an "ends at" clock, up next, insights, CSV and Letterboxd export, and your **Discord** status showing what you watch.

| Source | How | What it knows | Tested |
|---|---|---|---|
| Android TV / Google TV box | ADB over the LAN | app, playing/paused, real position, resolution, codec, HDR and audio format, the title when the app publishes it | daily (Mi Box) |
| Plex app on the box | like any app, over ADB | the title it shows, position | new |
| Your Plex server (optional) | its own API | exact title and IDs, live position, any device on your account | daily |
| Your Jellyfin or Emby server (optional) | its own API, linked with a Quick Connect code (Jellyfin) or your Emby user | exact title and IDs, live position, any app of your user | new |
| Kodi (optional) | its web interface (JSON-RPC) | exact title and IDs, file, position, quality | new |
| Video players on this computer (optional) | Linux: MPRIS (VLC, Celluloid, Haruna, SMPlayer…). VLC on Windows and macOS: its web interface. mpv, anywhere: a small script misala.tv adds to it | the film or episode, by the file's name and length; position; quality from mpv and from VLC's web interface | new |
| Your browser (extension) | the misala.tv extension for Chrome/Firefox | the site, the title it shows, position | new |
| Netflix (optional) | your account's viewing activity | the exact episode | daily, through the Android TV box |
| Prime Video (optional) | your account's watch history | the exact title and episode | daily, through the Android TV box |

## How it works

<table>
<tr>
<td width="46%"><img src="docs/img/story.gif" alt="One night: the TV plays, misala.tv names the episode, counts it, sends it to Trakt and Simkl, and shows it on your phone"></td>
<td>

1. **Press play.** Any app, on any TV you added. misala.tv hears it from the TV over your home network.
2. **It works out what it is.** Netflix only says "Netflix": misala.tv lines the TV up with your own profile's activity until it has the exact episode.
3. **It knows when you really watched it.** It counts at 80, 85 or 90 %. Pauses and reconnects count once.
4. **It tells whoever you want.** Trakt and Simkl by ID, once, and your Discord status. All optional.
5. **It's in your pocket.** Sign in to your account and your dashboard opens on your phone, anywhere, as an app.

</td>
</tr>
</table>

<p align="center"><img src="docs/img/architecture.svg" width="860" alt="Your home: TVs report to misala.tv on your computer, which keeps the history. The cloud signs you in and relays requests over a connection misala.tv opened from home."></p>

The full picture, with linking and the relay step by step: [docs/architecture.md](docs/architecture.md).

## Install

<div align="center">

| | Download | Notes |
|:-:|:-:|:--|
| **Windows** | [Microsoft Store](https://apps.microsoft.com/detail/9N2NGKQZN9P2) · [`windows_setup.exe`](https://github.com/ALi3naTEd0/misalatv/releases) | Windows 10 and 11, 64-bit, starts at sign-in |
| **macOS** | [`macos.pkg`](https://github.com/ALi3naTEd0/misalatv/releases) | Apple silicon and Intel, macOS 12+, starts at login |
| **Linux** | [`.deb`](https://github.com/ALi3naTEd0/misalatv/releases) · [`.rpm`](https://github.com/ALi3naTEd0/misalatv/releases) · [AUR](https://aur.archlinux.org/packages/misalatv-bin) · [`.tar.gz`](https://github.com/ALi3naTEd0/misalatv/releases) | x86-64 and ARM (Raspberry Pi), starts at sign-in |
| **Docker** | [`ghcr.io/ali3nated0/misalatv`](https://github.com/ALi3naTEd0/misalatv/pkgs/container/misalatv) | x86-64 and ARM, for a NAS or home server |
| **Android phone** | [`misalatv-phone_….apk`](https://github.com/ALi3naTEd0/misalatv/releases) | Android 8+; with Remote access on, it links to your computer with a code |
| **Android TV** | [`misalatv-androidtv_….apk`](https://github.com/ALi3naTEd0/misalatv/releases) | your computer installs it on the TV itself; by hand only without a computer |

</div>


Get it from the [latest release](https://github.com/ALi3naTEd0/misalatv/releases): use the installer or package for your system (see below), which also starts misala.tv on its own. To try it without installing, download the `.tar.gz` (Linux, macOS) or `.zip` (Windows), unpack it and run:

```bash
./misalatv server
```

Then open <http://127.0.0.1:7791>. The first run opens a setup assistant: language and country, your TVs (it finds them on your network), Plex, Netflix, Prime Video, Trakt and Simkl. Every step is optional and saves as you go. Release builds have everything built in: no API keys, no tokens to copy, no files to edit.

**On Linux:** one line on Ubuntu, Debian, Mint, Pop!_OS or Fedora. It adds [misala.tv's repository](https://ali3nated0.github.io/misalatv/) ([the script](packaging/repo/install.sh)), so new versions come with your system's updates:

```bash
curl -fsSL https://ali3nated0.github.io/misalatv/install.sh | sudo sh
```

Arch, Manjaro, EndeavourOS (`misalatv` instead builds it from source, and asks for your own TMDB key):

```bash
yay -S misalatv-bin
```

The `.deb` and `.rpm` on the [releases page](https://github.com/ALi3naTEd0/misalatv/releases) add the repository too: install one with `sudo apt install ./misalatv_*_amd64.deb` or `sudo dnf install ./misalatv-*.x86_64.rpm`. (`arm64` / `aarch64` for ARM, like a Raspberry Pi.) misala.tv runs as a service of your user and starts every time you sign in; installed with `sudo`, the package also starts it right away (otherwise run `systemctl --user enable --now misalatv`). **misala.tv** in your app menu opens the dashboard (and starts misala.tv first if it isn't running). Logs: `journalctl --user -u misalatv`. Removing the package keeps your history in `~/.config/misalatv`.

On any other distribution, unpack the `.tar.gz` and keep it running with the service inside:

```bash
install -m 755 misalatv ~/.local/bin/misalatv
mkdir -p ~/.config/systemd/user && cp misalatv.service ~/.config/systemd/user/
systemctl --user enable --now misalatv
```

**On macOS:** download `misalatv_…_macos.pkg` and open it. It installs misala.tv for Apple silicon and Intel, starts it every time you sign in, and opens the dashboard. misala.tv runs in the background with no window of its own: **misala.tv** in Applications (or Launchpad) opens the dashboard again, at http://127.0.0.1:7791, and starts misala.tv first if it isn't running. It needs macOS 12 (Monterey) or newer. It is not signed yet, so the first time macOS says it can't verify the developer: open **System Settings → Privacy & Security**, click **Open Anyway** next to the misala.tv message, and open the package again. When macOS asks whether misala.tv may find devices on your local network, say **Allow**: that is how it sees your TVs. Logs are in `~/Library/Logs/MiSalaTV`; to remove it, run `sudo misalatv-uninstall` (add `--all` to delete your history too).

**On Windows:** get it from the [Microsoft Store](https://apps.microsoft.com/detail/9N2NGKQZN9P2) (or with `winget install 9N2NGKQZN9P2 --source msstore`) and open it: no warnings, and the Store keeps it up to date (a new version arrives there once Microsoft has checked it). Uninstalling the Store's misala.tv deletes your history with it: save a copy first in **Settings → Backup**.

Without the Store, download `misalatv_…_windows_setup.exe` and run it. It installs misala.tv for your user (no administrator needed), starts it in the background every time you sign in, and adds **misala.tv** to the Start menu to open the dashboard. It is not signed yet, so Edge may hold the download back (**… → Keep → Keep anyway**) and SmartScreen may say "Windows protected your PC" (**More info → Run anyway**). If Windows Firewall asks about misala.tv, allow it on private networks so it can see your TVs. Logs are in `%LOCALAPPDATA%\MiSalaTV\Logs`; remove it from **Settings → Apps** (your history stays in `%APPDATA%\misalatv`).

Either way misala.tv has no window of its own: its icon beside the clock opens the dashboard, and its right button also offers to quit.

**Updates:** the Microsoft Store updates its own. Installed with the Windows installer or from an archive, misala.tv updates itself while nothing plays. Installed as a package or in Docker, **About misala.tv** says when a new version is out and how to get it. The phone and TV apps update themselves too, once you allow it.

**In Docker** (a NAS, Unraid, a home server): the image is the same Linux build and nothing else, about 20 MB, for x86-64 and ARM.

```bash
docker run -d --name misalatv --restart unless-stopped --network host \
  -v misalatv:/config -e TZ=America/Mexico_City ghcr.io/ali3nated0/misalatv
```

`--network host` lets it find your TVs (SSDP, ADB) and reach Plex, Jellyfin, Emby and Kodi; `TZ` sets your clock and, from it, your country for where-to-watch. Your settings and history live in the `/config` volume. Open `http://<server>:7791` from your phone or laptop: there is no screen on the server to let it in, so the page asks for the key in misala.tv's log (`docker logs misalatv`, or the log your NAS shows). It works once; you allow the next devices from the first. With a terminal, `docker exec misalatv misalatv allow <code>` lets in the 4-digit code a page shows (`misalatv allow` alone lists who is waiting), on any server without a screen. With Docker Compose:

```yaml
services:
  misalatv:
    image: ghcr.io/ali3nated0/misalatv
    network_mode: host
    restart: unless-stopped
    environment:
      TZ: America/Mexico_City
    volumes:
      - misalatv:/config
volumes:
  misalatv:
```

**Umbrel and Home Assistant** have [our own store](https://github.com/ALi3naTEd0/misalatv-apps), and **Unraid and CasaOS** a template each: [`packaging/homeserver`](packaging/homeserver/README.md).

Connecting Netflix and Prime Video from the dashboard opens a browser window on the same computer, which a container doesn't have: connect them from the phone app instead, signing in on the service's own page.

Netflix and Prime Video sign in through a window of Chrome, Edge, Brave or Chromium, so one of them must be installed for those two.

### Open it anywhere

<p align="center"><img src="docs/img/account.jpg" width="760" alt="Create a free misala.tv account with an email link or a passkey"></p>

The dashboard starts on this computer only (`127.0.0.1:7791`). Two ways to open it somewhere else:

- **From anywhere: your account.** In **Settings → Your account**, choose **Connect**: misala.tv shows a code. Sign in on the site with a passkey or an email link and type it. From then on, signing in there opens your dashboard on any phone or browser, on mobile data too, and it installs as an app. misala.tv opens the connection itself, so there are no ports to forward and no VPN. Your history stays on your computer: the site only passes requests to it. If you want, **Settings → Backup** keeps an encrypted copy in your account every day, which only your recovery code opens.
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

- **Trakt, Simkl, Plex:** Settings → **Connect** shows a code; type it on trakt.tv/activate, simkl.com/pin or plex.tv/link (or scan the QR) and allow misala.tv. misala.tv's own apps are built in (their client IDs are public), Trakt and Simkl tokens renew themselves, and **Sign out** forgets them. On a computer without a screen: `misalatv connect trakt|simkl`. misala.tv's sign-ins live in `~/.config/misalatv/tokens/` (mode 600).
  Until you connect, misala.tv still uses the Simkl sign-in of an older setup, if there is one: a `token.json` + `SIMKL_CLIENT_ID`.
- **TMDB:** misala.tv's own key is built into release builds, so you never see it. A build of your own needs `MISALATV_TMDB_KEY` (environment or one of the `env_files`); Settings asks for it only then.
- **Netflix and Prime Video:** optional. You sign in yourself in a browser window misala.tv opens, and misala.tv keeps that session to read your own viewing history every few minutes while a session waits to be identified. Your password never reaches misala.tv. Amazon ends its session every so often: when a viewing waits for its title, misala.tv opens that window again by itself, usually for a few seconds, and only needs you if Amazon asks for the password. Reading your own account this way is not an official API: if Netflix or Amazon change their pages it can stop working until misala.tv is updated.
- **Plex** without Connect: `MISALATV_PLEX_TOKEN`, or "Use a token instead" in Settings.
- **Jellyfin:** Settings → Jellyfin shows a Quick Connect code; type it in Jellyfin (your profile → Quick Connect). **Emby** has no Quick Connect: Settings → Emby signs in with your Emby user once and keeps only the sign-in Emby gives back.
- **Kodi:** turn on Settings → Services → Control → *Allow remote control via HTTP* in Kodi, give it a password, and add its address, user and password in Settings → Kodi.
- **Players on this computer:** Settings → Players on this computer → Turn on. Files are known by their name (`Heat.1995.1080p.BluRay.x264-GRP.mkv`, `Dark/Temporada 2/03.mkv`), in any language TMDB has, and their length tells namesakes apart. Music and home videos are never recorded. VLC on Windows and macOS needs its web interface on, with a password; Settings says where. In Docker there are no players to read.
- **Kodi, Emby or Jellyfin on the box** are the box's session: the box says that you watch, the app says exactly what. Played anywhere else, the app's own source records it.

Secrets never go in `config.toml`, so it can be shared.

## Devices

Step by step, from the TV to Trakt or Simkl: [Android TV](https://misala.tv/android-tv-to-trakt), [Netflix](https://misala.tv/netflix-to-trakt) and [Prime Video](https://misala.tv/prime-video-to-trakt).

**Android TV / Google TV:** on the box, enable Developer options (press *Build* 7 times) and **USB debugging**, which also opens ADB on port 5555. Add it as an `androidtv` device and tick **"Always allow from this computer"** on the first prompt.

**Settings** in the dashboard scans your network for both (SSDP, DIAL and ADB) and adds them without editing the file.

**Plex:** the Plex app on the box is read like any other app, nothing to set up. If you have your own Plex server, Settings → Connect Plex links it (optional): no webhook and no Plex Pass, misala.tv asks Plex itself, reading what plays every few seconds and importing what Plex recorded every 5 minutes, from any device on your account. A viewing on the box stays one viewing: the server's record joins the box's session and gives it the exact IDs.

## Browser extension

The extension adds what you watch on streaming sites in the browser to the same history: Netflix, Prime Video, YouTube, HBO Max, Disney+, Tubi, Pluto TV, ViX, USA Network and more ([the full list](docs/services.md)), with the stream's quality (codec, HDR when the stream says it, audio). The browser shows up in Devices like a TV, with its own test mode. It reads only those sites: no history, cookies or other tabs. Titles that a page gives in another language are found by their other names on TMDB, and by the director and cast the page publishes.

- **Chrome, Edge, Brave, Vivaldi, Opera:** [MiSalaTV in the Chrome Web Store](https://chromewebstore.google.com/detail/misalatv/npeodimajnbbafihhmaddnoeoofninfj), and it updates itself. (Each version is also an `extension-v…` [release](https://github.com/ALi3naTEd0/misalatv/releases): unzip `misalatv-chrome-….zip` and **Load unpacked** it in `chrome://extensions` with Developer mode on.)
- **Firefox, Zen, LibreWolf, Floorp (140+):** [misala.tv in Firefox Add-ons](https://addons.mozilla.org/firefox/addon/misalatv/), and it updates itself. Firefox asks for each site: when the button shows a **!**, its menu has **Allow all streaming sites**.
- Then the extension's button → **Link to misala.tv** → **Link**.

Building it: `node build.mjs` in [`extension/`](extension/) writes both builds and their zips; see [extension/README.md](extension/README.md).


```
misalatv server [-listen addr]    listen to the TVs, import Plex, serve the dashboard
misalatv allow [code]             let in a device waiting with a code (a server with no screen, Docker)
misalatv version                  which misala.tv this is
misalatv connect netflix          sign in to Netflix in misala.tv's own window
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

NEW and LOST fail until you look and accept them (`-accept`). TMDB's answers are saved, so a change in the result is the code's, not TMDB's (`-refresh` asks TMDB again). The cases and accepted results stay in `~/.config/misalatv/replay/`: they are your watch history and never go in the repository. On your own machine, `misalatv/install.sh` runs the tests and the replay and installs only if both pass. If you have the package (AUR, `.deb`, `.rpm`), your build runs over it and the package stays as it is: `misalatv/install.sh -back` returns to it.

## Full-history reconciliation

`tvsync_reconcile.py` compares your **whole** Trakt and Simkl histories, with Plex as a witness, and builds batches to make them match. It is a separate Python script (stdlib only); see [docs/reconcile.md](docs/reconcile.md).

## Docs

- [Changelog](CHANGELOG.md): the version of each part, and what changed
- [docs/services.md](docs/services.md): the services it supports on each device, and what is left to test
- [docs/architecture.md](docs/architecture.md): how the program at home and the cloud fit together, with diagrams
- [docs/go-design.md](docs/go-design.md): the program's design, identification rules, store and API
- [docs/gotchas.md](docs/gotchas.md): what ADB, Plex, Trakt and Simkl really do
- [docs/reconcile.md](docs/reconcile.md): the reconciliation CLI

## History

misala.tv began as two Python services, `tvpresence` (devices + Discord) and `tvhistory` (the dashboard). The Go version replaced them on 2026-11-27. The Python code is kept at the [`python-final`](https://github.com/ALi3naTEd0/misalatv/tree/python-final) tag.

## Credits

Titles, posters and episodes come from [TMDB](https://www.themoviedb.org/); where titles stream comes from [JustWatch](https://www.justwatch.com/), through TMDB. This product uses the TMDB API but is not endorsed or certified by TMDB.

misala.tv uses Trakt but is not endorsed or certified by Trakt.

## License

[MIT](LICENSE)
