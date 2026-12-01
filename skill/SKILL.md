---
name: scrobbler-dashboard
description: Operate Couchlog, the self-hosted TV watch-history stack — since 2026-11-27 the Go binary `couchlog server` (dashboard + API on :7791, tailnet :8444; the Python tvpresence/tvhistory are retired), before that tvpresence (LG webOS TV + Android TV box → Discord Rich Presence + session capture), the Couchlog dashboard (:7790, tailnet https :8444, installable PWA) that identifies sessions and sends them to Trakt and Simkl by ID (auto-send when a session ends), the Plex importer and "Now on Plex" card, the Mi Box (ADB, HDMI-CEC, HDR/format info) and tvsync_reconcile.py for full Trakt↔Simkl reconciliation. Trigger when the user says "Couchlog", "dashboard de historial", "scrobbler dashboard", "qué estoy viendo", "no se scrobbleó", "no aparece en Trakt/Simkl", "identifica lo de HBO/Netflix/YouTube", "envía los pendientes", "revisa Trakt/Simkl", "importa de Plex", "now playing", "el Discord no muestra el título", "la Mi Box / Android TV", "resolución / HDR / códec", "el control de la LG", "concilia Trakt y Simkl", or invokes /scrobbler-dashboard.
---

# Couchlog (scrobbler dashboard)

## Since 2026-11-27: the Go version is the live system

- **Live:** `couchlog server` (`systemctl --user … couchlog`, binary `~/.local/bin/couchlog`, module `~/tv-discord-presence/couchlog`, branch `main`; `go-rewrite` is an old copy, do not push there). Captures LG + Android TV, imports Plex, identifies (TMDB, Netflix activity, auto rules), sends to Trakt/Simkl (`read_only = false`) and shows the Discord status (`presence = "on"`). Config `~/.config/couchlog/config.toml` (backup of the parallel-run version: `config.toml.before-switch`), DB `~/.config/couchlog/couchlog.db`.
- **Dashboard:** Svelte, embedded in the binary: `http://127.0.0.1:7791`, tailnet `https://archlinux.tail3d0a8b.ts.net:8444` (the old URL, now pointed here). Never Funnel (no login). API under `/api/v1` (status, now, history, sessions/{id}/identify|hidden, search, shows, insights, upnext, services, settings, setup, netflix, export). Editing `couchlog/web` needs `npm run build` (output committed in `internal/web/dist`, CI checks it) and a rebuild.
- **Retired:** `tvpresence.service` and `tvhistory.service` are stopped and disabled (2026-11-27). Their history.db stays as an archive; `couchlog compare` still reads it. Their code left the repo on 2026-11-28 (kept at the git tag `python-final`). To roll back: first `git -C ~/tv-discord-presence checkout python-final -- tvpresence.py tvhistory_dashboard.py tvhistory_dashboard.html tvhistory_db.py static` (the units run those paths), then `systemctl --user enable --now tvpresence tvhistory`, set `read_only = true` and `presence = "dry-run"` in the Go config and restart couchlog, point `tailscale serve --https=8444` back to 7790.
- **Now card and sidebar (2026-12-01).** Not identified yet → an "Identifying…" panel with elapsed time and the reason (Netflix: activity lags 2–6 min, polled every 30 s while one is unidentified; title published: looking it up, after 90 s "not sure, pick it"; app says nothing: pick it). The "Goes to Trakt and Simkl" line is gone. Sidebar "Sends to": a green **live** badge next to each live destination, and next to Discord when the Discord app is connected (`/api/v1/status` `live`, `discord_live`). Settings → Where it sends has a **Discord** row with a Status switch (`presence = "on"|"off"`) saying whether Discord is open. Box audio shows channels (Dolby Digital+ 5.1). Netflix gives AAC unless the box's surround setting is Automatic (the user switched it; now DD+ 5.1).
- **Live scrobbling (2026-12-01).** Per destination switch **Live** in Settings → Where it sends (`live = [...]` in config.toml), plus **Counts as watched at 80/85/90 %** (`watched_percent`). Live: `/scrobble/start|pause|stop` from the box and Plex (identified, real runtime + position) → "watching now" on the profile; the usual end-of-session send then only Checks (it waits while the scrobbler follows that session) and sends what the live stop missed. Below the user's threshold the stop goes at 79 % (stays in progress). Log: `watched (live)`, `scrobble … err`. Off by default; turning it on publishes what you watch on the profile — the user's call. Details: `docs/go-design.md` → Two ways to send.
- **Settings, as the user sees it (2026-12-01).** Trakt and Simkl are connected with Couchlog's own sign-in (`edfortuny`; borrowed trakt-scrobbler / Simkl-folder sign-ins are no longer used). The **TMDB key step is hidden** unless the copy has no key at all (it is the app's key, not the user's; release builds embed it from a CI secret, `identify.DefaultKey`). **Plex connects with a code too** (Settings → Connect Plex → plex.tv/link + QR; manual token only as "Use a token instead"; Preferences.xml is not readable on Arch, so auto-detect never worked here). **Plex needs no webhook or Plex Pass**: Couchlog reads Plex with the Plex token — now playing every few seconds, history import every 5 min from Plex's own DB — and Settings says so.
- **Open dashboards update themselves (2026-12-01).** The dashboard is a single-page app: a tab left open kept the old code after an install ("no Connect button"). `/api/v1/status` now says which build the server has (`ui`, the main bundle's name); a page running another one reloads itself on the next status poll (every 60 s, and at once when you come back to the tab/app), unless a dialog is open or you are typing. `/sw.js` now unregisters the old Python dashboard's service worker. If the user sees something missing right after an install: it reloads within a minute; a tab from before this change needs one manual reload.
- **Own sign-in to Trakt/Simkl (2026-12-01).** **Settings** (menu; `#/setup`) → **Connect** (or `couchlog connect trakt|simkl`) shows a code; the user types it on trakt.tv/activate or simkl.com/pin (Simkl app is OAuth 2.0: RFC 8628 device flow, `/oauth2/device` with `scope=media:read media:write` — without it the token is read-only and sends/scrobbles fail 403 `insufficient_scope`; every Simkl request, search too, needs the user token or 401 `user_token_required`; PIN only for old apps); the token lands in `~/.config/couchlog/tokens/{trakt,simkl}.json` (0600, holds the issuing app's client id) and **wins over** the borrowed sign-ins (trakt-scrobbler token, Simkl folder), which stay as fallback until then. New Trakt apps have **no secret** (device code with client ID only, OAuth routes on `auth.trakt.tv`); Couchlog renews Trakt tokens itself a day before expiry. Client IDs (public, committed on purpose, not GitHub Secrets) are in `internal/auth` (`TraktClientID`, `SimklClientID`) and `presence.DefaultClientID` for Discord (Couchlog's own app since 2026-12-01; the borrowed DRPP id was removed from config.toml). Full flow and migration: `docs/go-design.md` → Accounts and keys. Never read the token files' contents.
- **Commas in titles (2026-11-30).** The box prints the media session as `title, subtitle, description` without quoting; an episode named "One Child in Heaven, One in Jail" used to lose the show's name. `splitDescription` anchors on fields that are exactly `null`: description null (HBO) → extra pieces go to the title; subtitle null (Tubi, with a synopsis full of commas) → title is everything before it; no null → first two pieces. The replay only sees stored hints, so raw-line cases live in `androidtv` tests (TestSplitDescription): add one for every new app layout; `identify.Auto` also tries the other splits, and an episode matching show + name there beats a film found by a fragment.
- **Audio, percent, Share (2026-11-29).** Now playing shows a blue audio chip: from the Mi Box the passthrough format (`dumpsys media.audio_flinger`, OFFLOAD/DIRECT output not in standby: `E_AC3` = Dolby Digital+; nothing = the app decodes to PCM, usually stereo AAC, so no chip), never bitrate (the box does not expose it); from Plex the selected audio stream with channels and kbps. Stored in `sessions.audio_*` (schema v4). The progress bar shows the percent. **Share** opens a dialog with a preset post ("I'm watching X S01E03 on HBO Max 📺 via Couchlog" + IMDb link) for X/Bluesky/Threads/WhatsApp/Telegram/Facebook/copy/native share; the text and brand name live in `web/src/lib/share.ts` (`BRAND`), branding still to be decided.
- **Devices follow their own address (2026-11-29).** Each device in `config.toml` has an `id` (Android serial / LG SSDP UUID), learnt on connecting. When a device stops answering, Couchlog looks for it: Android TV by scanning the LAN for ADB (port 5555) and connecting **only with the already-trusted key** (never prompts another box), matching the serial; LG by SSDP, matching the UUID. A new address is saved to `config.toml` and the database (log: `found at a new address` / `device address saved`). VPN/tunnel interfaces on the PC are never scanned. Log `Android TV not found on the local network` = off, on another network (the Telmex repeater), or **a VPN app on the box blocking the local network** (needs the VPN's "allow LAN" or split tunneling; the user's setting). Do not ask the user for an IP first: check that log.
- **trakt-scrobbler.service is disabled (2026-11-29, user decision).** Since 2026-12-01 Couchlog signs in to Trakt itself (`tokens/trakt.json`) and, with **Live** on, Plex shows as "watching now" on Trakt again through Couchlog's scrobbler. The `trakts` program stays installed only as the fallback sign-in (its token is used if Couchlog's own is removed). Do not re-enable the service unless the user asks: it would scrobble Plex twice.
- Auto-identification (Go, `internal/identify/auto.go`): alias → season/episode in the text (the episode's name wins over the app's number) → unique film by name → "episode / show" → **rule 5: unique title with those words on the app's own service in your country** (TMDB watch providers; country from `region`, `language` or the time zone). An app that gives only the show's name gets the next episode in order as a guess (`items.guessed`); it is sent on its own only when watched from the start to 80 % (`deliver.WatchedInOrder`), else it waits in "Needs a look".
- **Installing a change: always `~/tv-discord-presence/couchlog/install.sh`**, never a bare `go build` into `~/.local/bin`. It runs vet, the tests and `couchlog replay` (Auto over the ~140 real sessions in both DBs vs what they really were) and installs + restarts only if all pass. WRONG = the matcher would send something else: fix it, it is never accepted. NEW/LOST: look at each, and only if right `./install.sh -accept`. Replay data (TMDB cache, accepted results) in `~/.config/couchlog/replay/`, never in the public repo. Added 2026-11-28 after "Episode 1 / Stalked" matched a 2003 film.
- The rest of this file describes the Python version; the rules (auto-send, no writes without OK, never Funnel) still apply.

## Before 2026-11-27 (Python)

Repo: `~/tv-discord-presence` (GitHub `ALi3naTEd0/tv-discord-presence`, public, MIT). Full docs live there:
`docs/gotchas.md`, `docs/reconcile.md` (the Python README and `docs/architecture.md` are at the `python-final` tag). `tvsync_reconcile.py` is the one Python piece still in the repo; its helpers moved to `tvsync_common.py`. **Read `docs/gotchas.md` before debugging anything.**

**If `local.md` exists next to this file, read it first**: this machine's specifics (tailnet URL, `tailscale serve` map, which Discord app, config quirks). It is git-ignored on purpose. Other sessions may commit to this repo too: `git pull --rebase` before editing, and check `git log` for changes you did not make.

## Pieces

| Piece | Where |
|---|---|
| Capture + Discord presence | `tvpresence.py`, `systemctl --user … tvpresence` (venv `~/.local/share/tvpresence/venv`, has `aiowebostv`, `pypresence`, `adb-shell`) |
| Dashboard + Plex importer + auto-send | `tvhistory_dashboard.py` + `.html` + `static/`, `systemctl --user … tvhistory`, `http://127.0.0.1:7790` |
| Remote access | `https://<machine>.<tailnet>.ts.net:8444` via `tailscale serve`, tailnet only. **Never Funnel.** (exact URL in `local.md`) |
| LG webOS TV | SSAP (`tv_host`, key `key` in the config dir): app + playing/paused only |
| Android TV box | Mi Box over ADB (`[androidtv] host`, key `adbkey`): app, state, real position, title when published, resolution/codec. Reader: `AndroidTv` in `tvpresence.py` |
| Shared DB | `~/.local/share/tvpresence/history.db` (SQLite WAL); `source = tv` (LG) / `androidtv` / `plex` |
| Config | `~/.config/tvpresence/config.toml` (`[history]`, `[androidtv]`), secrets in `.env` or `[history] env_files` |
| Discord app | Couchlog's own application (`presence.DefaultClientID`, since 2026-12-01; `discord_client_id` in config.toml overrides it, now unset). DRPP's id is no longer used. Presence needs Discord desktop on the same machine (local IPC) |
| Full reconciliation | `tvsync_reconcile.py`, output in `reconcile/` (git-ignored, personal data; known mismatches in `reconcile/known-mismatches.json`) |

## Hard rules

1. **No writes to Trakt or Simkl without the user's explicit OK** for that specific push/delete, except the dashboard's own **auto-send** of identified sessions (user-approved 2026-11-20). `/api/push`, `apply --yes` and `delete --yes` all write. Verify (`/api/verify`) and dry runs are fine.
2. **Never match/identify automatically, not even via the API.** The user picks every match (YouTube/HBO titles are unreliable). Pre-filling the search, pre-checking an episode and offering chips is fine; calling `/identify` yourself is not, unless the user explicitly tells you which match to set.
3. **Never refresh a token by hand through the API, and never read the token files.** Couchlog's own Trakt/Simkl tokens (`~/.config/couchlog/tokens/`) renew themselves; a broken sign-in is fixed with Settings → Connect (again). Only the fallback trakt-scrobbler token is renewed by `trakts auth`.
4. Never print tokens or `.env` contents.
5. Keep the dashboard bound to `127.0.0.1`; expose only via `tailscale serve`.
6. Device changes on the Mi Box (settings, reboots) and the LG: ask first, and warn when it interrupts playback (HDMI re-sync blanks the screen).
7. Do not commit or push unless asked.

## Dashboard — Couchlog

Logo `static/icon.svg`, favicon, `manifest.webmanifest`, pass-through `sw.js` served from `/`: installable as a PWA (Chrome *Install app*; iOS *Add to Home Screen*) over HTTPS (Tailscale URL) or localhost. UI in English, refreshes every 5 s.

- **Header:** stats incl. `auto-send on (≥80% watched)` · *Check Trakt/Simkl* (read-only) · *Import from Plex* · *Send pending (N)* (writes).
- **Device tabs:** All · LG TV · Android TV · Plex (remembered per browser). Each device has its own *Now on…* card.
- **Now on Plex:** poster, state, device, position bar, `Trakt ✓/Simkl ✓` match chips, `● scrobbling to Trakt` when trakt-scrobbler is live, and the file format from the Plex session (`4K · HEVC` `HDR10+` `EAC3 5.1` `direct play`/`transcode`, bitrate on hover). The box capture skips the Plex app, so this comes from the server, not ADB.
- **Now on LG TV / Android TV:** app, state, time (Android TV: real position, progress bar against the TMDB runtime, `4K · AV1` format chip). Unidentified → search pre-filled from the device's title (HBO-style apps: the **show** from the second line; YouTube: the title, with the second line as *Search instead* chips). Identified → what Discord shows, *Next episode*, *Change*.
- **Filters:** All · Unidentified · Pending · Sent · Ignored · **Short** (YouTube under 20 min, kept 7 days in case one was a short film).
- **Status chips:** `unchecked`, `to send`, `✓`, `✓ already there`, `not listed yet`, `held · N% watched` / `held · runtime unknown` (auto-send waiting; *Send* forces it), `error`.
- **Search:** TMDB + IMDb merged, Trakt/Simkl ✓/✗ per hit, IDs/links resolve directly. The **same work listed twice** (TMDB movie + one-episode series, same IMDb id) is one card; the main listing is the one on most services, or the **series** when the device reported an episode; the other is an *Also listed as… →* button.
- **Episode picker:** episodes merged from **TMDB + TVmaze** (`/api/show/{tmdb}/episodes`), season tabs; an episode the app reported (or picked earlier) that no catalog lists yet appears as a row "reported by …"; manual entry behind *+ Episode not listed?*. TheTVDB integration is pending a `TVDB_API_KEY` the user must request (free tier, attribution, needs approval).

## Capture and auto-send (what to expect)

- Sessions are per device. LG: no title ever. Android TV: Netflix and izzi publish no title; YouTube, HBO Max (episode · show), Spotify do.
- **YouTube** (LG + box) is recorded but kept only if ≥20 min or identified; shorter → *Short* 7 days, then purged. No automatic promotion.
- **Android TV resume:** coming back to the same title within 6 h reopens the old session (identification and time kept).
- **Autoplay next episode (Android TV, user-approved 2026-11-23):** an identified episode past 80 % of its TMDB runtime whose real position drops back under 5 min (without leaving the app), with at least 50 % of the runtime actually played in that session (a seek to the end does not count: Netflix can jump back to an earlier episode while you are away), is split onto the next episode automatically (`api_next(auto=True)`, `sessions.auto_next_from`). The Now card then offers **Change** (wrong episode or show) and **Undo** (same episode restarted: time merged back, new session dropped). Format (resolution/HDR) carries over. This is the one sanctioned automatic identification: it only follows a show the user identified.
- **Auto-send** every 2 min: closed + identified + something pending. LG/Android TV need ≥80 % of the TMDB runtime watched (Android TV counts the furthest real position); Plex always qualifies. Verify runs first, so nothing already present is re-sent; `not_found` retried once a day. Runtimes borrowed from a movie listing are estimates (`~`) and never gate auto-send.
- **Plex + Trakt/Simkl:** with **Live** on, Couchlog's scrobbler shows Plex as "watching now" and the stop past 80 % adds it; the Plex import every 5 min then only checks (dedupes against the history, ±12 h by ID) and fills what the live stop missed. Simkl's own Plex webhook drops new titles without TVDB/IMDb, so Couchlog is the reliable path.

## Mi Box / LG facts (verified 2026-11)

- **Remote (HDMI-CEC/SIMPLINK on):** LG remote arrows/OK/Back/play keys drive the box; **Home is the LG's** (switches input). Direct jump: long-press a number on the LG remote while on HDMI 1 to assign it. Box home: press Back repeatedly. If CEC is ever toggled on the box, **reboot the box** afterwards or audio breaks.
- **Volume:** box media volume on HDMI at 15/15 (verified); the LG sets the level.
- **Two Bluetooth headphones:** Android TV can't; pair both to the **LG** and disconnect them from the box, so the box's audio goes HDMI → LG → both.
- **HDR:** the box outputs **Always HDR** (its "Match content dynamic range" page only offers that; the internal switch needs root — don't). The LG's HDR picture mode therefore says nothing about the content. Real content data: resolution/codec from `dumpsys media.metrics` decoder records (after the app releases the decoder); **content dynamic range** from the Amlogic video driver's kernel log, `logcat -b kernel | grep 'DV: \['` → `[.., bitdepth, SDR|HDR10|HLG|DV, ..]`, one line per video start (an SDR trailer/intro often precedes the HDR title; the session keeps the best). Shown as an `HDR10`/`SDR` chip. The LG accepts HDR10 + HLG (no Dolby Vision/HDR10+). **4K needs *HDMI Ultra HD Deep Color* on for the box's LG input** (2026-11-23, box moved to HDMI 2: Netflix capped at 1080p until it was turned on). LG settings readable via SSAP `settings/getSystemSettings` (`other`/`uhdDeepColorHDMIn`, `simplinkEnable`); writable only through the `createAlert`→`closeAlert` luna trick (`com.webos.settingsservice/setSystemSettings`); `tvpower/power/reboot` is blocked on this firmware.
- **Streaming catalogs via VPN (US):** Netflix, Tubi, Plex free, YouTube free, HBO follow the IP; Disney+'s Hulu content needs a US Disney+/Hulu bundle (the "Hulu" hub in a LatAm Disney+ is the LatAm catalog).

## Common tasks

```bash
systemctl --user is-active tvpresence tvhistory
journalctl --user -u tvpresence -n 30 --no-pager
journalctl --user -u tvhistory -n 30 --no-pager
curl -s 127.0.0.1:7790/api/state | python3 -m json.tool | head -80   # nows, sessions, pending, plex_now
H=(-H 'Content-Type: application/json' -H 'Origin: http://127.0.0.1:7790')
curl -s "${H[@]}" -X POST 127.0.0.1:7790/api/verify -d '{}'          # read-only
curl -s "${H[@]}" -X POST 127.0.0.1:7790/api/push -d '{"session_ids":[ID],"dry_run":true}'   # preview
```

Mi Box over ADB (read-only checks): use the venv's `adb_shell` with `~/.config/tvpresence/adbkey`; useful dumps: `dumpsys media_session` (state/title), `dumpsys activity activities | grep mResumedActivity` (app), `dumpsys media.metrics | grep mediacodec.height` (resolution/codec), `dumpsys hdmi_control` (CEC), `dumpsys audio` (volume).

**Full Trakt↔Simkl reconciliation:** `docs/reconcile.md`. `report` → show the user → `apply BATCH` (dry run) → `--yes` only on their OK. Simkl free: ~500 writes/day.

## Troubleshooting map

| Symptom | Look at |
|---|---|
| Nothing recorded | `tvpresence` logs; device IP; app in `exclude_apps`; < 120 s dropped; YouTube < 20 min → *Short* |
| App shown with a weird name ("Byod") | add the package to `ANDROID_APPS` in `tvpresence.py` (izzi was one) |
| Two shows merged in one session | LG autoplay without menu gap → *Next episode* |
| Not auto-sent | chip `held · N%` (under 80 %) or `runtime unknown`; or Trakt `not listed yet` |
| Episode missing in the picker | TMDB/TVmaze lag: use the reported row or manual entry; TVDB needs a key |
| Trakt 403 `error code: 1010` | missing custom User-Agent |
| Trakt 401 / "token … expired" | Couchlog should auto-run `trakts auth`; if the log shows `token renew` failing, run `trakts auth` by hand |
| Simkl 201 but nothing added | read `not_found`; `plantowatch` = Simkl thinks it's unreleased (fix the date on TMDB) |
| Plex not in Discord | `tvpresence` shows Plex from `/api/plex_now` (dashboard must be up) only when the LG has no app/console in front; `[plex] presence`. DRPP is retired (it needed Litterbox to upload posters and shares the Discord app): keep `drpp.service` stopped |
| Wrong match by trakt-scrobbler | its remap file / cache `~/.local/share/trakt-scrobbler/trakt_cache.json`; back up, fix only the wrong keys, with the user's OK |
| No sound on the box after a settings change | CEC toggled without reboot → reboot the box |

## Editing the code

Stdlib only for the dashboard (`/usr/bin/python3`). After edits: `python3 -c "import ast;ast.parse(open(F).read())"`, restart `tvhistory` / `tvpresence`, check the journal, and check the UI in the browser pane. UI, comments and docs are English. Never put a `<button>` inside the result `<button>` (use a `span[role=button]`).
