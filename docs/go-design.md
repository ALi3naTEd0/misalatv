# MiSalaTV in Go: design

> **Status (2026-11-27):** the Go version is the live system on the author's machine: it sends to Trakt and Simkl and shows the Discord status; the Python `tvpresence` and `tvhistory` services are retired, and their code left the repo on 2026-11-28 (it stays at the `python-final` tag). The parallel run ended with `misalatv compare` at 22 matching sessions and 2 that differed only by corrections made by hand in Python.

Status: written at stage 2 (Design); see the note above for where it stands.

## Goals

1. **Installs in one step, anywhere.** One static binary for Linux, Windows and
   macOS on amd64 and arm64, a multi-arch Docker image and an AUR package. No
   Python, no venv, no trakt-scrobbler, no hand-made API keys.
2. **Your own history first, useful with no accounts.** MiSalaTV records what
   you watch on any TV or player and works with zero sign-ins. Trakt, Simkl,
   Letterboxd (CSV export) and Discord are optional *outputs*, never required.
3. **Server anywhere, presence on the desktop.** The history can live on a
   NAS or a Raspberry Pi that is always on, while Discord Rich Presence (which
   only works through Discord's local IPC) runs on the PC where Discord is.
4. **Room for a hosted mode later**, without building it now.

## Product direction

MiSalaTV is not another scrobbler and not another title database. It uses
what already exists (TMDB, TVDB, where-to-watch data) to organize a history
that is captured automatically, for any user, passive or hardcore. The value
is what the history makes possible: time and cost per service, what's next
and where, alerts for new seasons or watchlist titles arriving on a service
you pay for, a yearly summary. The local product is complete and free; a
paid tier, if any, covers infrastructure only (sync across homes and phone,
push alerts, backup). Open question: household profiles (who watched what),
see the project note.

## One binary, two modes

```
misalatv server    24/7: sources, session engine, identification, sync, dashboard
misalatv agent     on the PC with Discord: shows what the server says is playing
misalatv import    one-off: brings an existing tvpresence history.db in
```

Running `misalatv server --with-agent` on a single PC gives today's setup.

```
 LG webOS ──SSAP──┐
 Android TV ─ADB──┤                         ┌── Trakt  (by ID)
 Plex ──HTTP──────┼─▶ Sources ─▶ Engine ─▶ Store ─▶ Sinks ──┤
 Jellyfin/Kodi/…──┘   (server     (sessions) (SQLite)     └── Simkl  (by ID)
        ▲              or agent)        │
        │                               ├─▶ Events bus ─▶ API (HTTP + WebSocket)
   agent-hosted                         │                    ├─▶ Dashboard (Svelte PWA, embedded)
   sources push                         │                    └─▶ Agent ─▶ Discord Rich Presence
   observations                         └─▶ Identify (TMDB, IMDb, TVmaze)
```

## Packages

| Package | Job |
|---|---|
| `cmd/misalatv` | subcommands, flags, signals, wiring |
| `internal/model` | the shared types: `Observation`, `Session`, `Item`, `Delivery`, `Device` |
| `internal/source` | the `Source` interface and one subpackage per device kind (`webos`, `androidtv`, `plex`, later `jellyfin`, `kodi`, `roku`) |
| `internal/engine` | turns a stream of observations per device into sessions, with today's rules |
| `internal/store` | SQLite schema, migrations, queries, the tvpresence importer |
| `internal/identify` | TMDB + IMDb + TVmaze search and ID resolution |
| `internal/sink` | the `Sink` interface, `Live` for scrobbling; `trakt`, `simkl` |
| `internal/deliver` | the send at the end: eligibility (watched %, re-watches), Check before Push, corrections; waits for the live scrobbler |
| `internal/auth` | MiSalaTV's own sign-in to Trakt, Simkl and Plex with a code (device / PIN flows), token renewal, `tokens/*.json` |
| `internal/server` | runs everything: sources, trackers, identification, the scrobbler (`scrobble.go`), deliveries, Plex import, sign-ins (`signin.go`), Settings (`setup.go`) |
| `internal/discover` | finds TVs and boxes on the LAN (SSDP, DIAL, ADB scan), also to follow a device to a new address |
| `internal/web` | the built dashboard, embedded; `Build()` names it so open pages reload after an update |
| `internal/presence` | Discord Rich Presence (agent side) |
| `internal/events` | typed event bus (the one from CatchMe: slow subscribers are dropped, not waited for) |
| `internal/api` | HTTP + WebSocket API for the dashboard and agents; loopback by default, tokens always |

## Sources

A source watches one device and reports **observations**: what the device
says right now. It knows nothing about sessions or the database.

```go
type Source interface {
    Kind() string                                        // "webos", "androidtv", "plex", ...
    Run(ctx context.Context, emit func(model.Observation)) error
}

type Observation struct {
    DeviceID  string
    At        time.Time
    State     PlayState      // off, idle, playing, paused
    App       App            // id + display name
    MediaID   string         // device's own content id, if any (webOS mediaId, Android session id)
    Hint      Hint           // title / subtitle / season / episode the device published, if any
    Position  *time.Duration // real playback position, if the device knows it
    Duration  *time.Duration
    Video     *Video         // codec, size, dynamic range and audio format, when the device reports them
    Identity  *Identity      // set only by sources that already know what it is (Plex)
}
```

`Run` blocks until `ctx` ends and reconnects by itself (backoff, the same
watchdog idea as CatchMe's fetcher). Sources that know exactly what played
(Plex history) also produce finished plays for import; that is a second,
optional interface (`Importer`).

### Implemented sources

- **`source/webos`** (LG): SSAP over WebSocket, `wss://:3001` first (newer
  firmware), then `ws://:3000`. Registers with the public LG Remote App
  manifest, signed first and unsigned when the firmware rejects the signature;
  the first time the TV shows a prompt and the key is saved (tvpresence's
  `~/.config/tvpresence/key` works as is). Subscribes to power, foreground
  app, launch points (app names) and media state, and reports every poll
  (5 s). The TV publishes no titles. HDMI inputs and system apps are not
  apps; unreachable means off, so the engine's grace closes the session.
- **`source/androidtv`**: a small ADB client in Go (no adb binary): RSA auth
  with the box's "Allow USB debugging?" prompt the first time (tvpresence's
  `adbkey` works as is; a new key gets its Android-format `.pub`). One shell
  call per poll reads wakefulness, the resumed activity, uptime and
  `dumpsys media_session` (state, title, subtitle, position advanced to now);
  every 6 polls, decoder records from `media.metrics` (codec, size), the
  content's dynamic range from the Amlogic driver's kernel log, and the audio
  format from `media.audio_flinger`: the passthrough output (OFFLOAD/DIRECT)
  that is not in standby names what goes to the TV (`E_AC3` = Dolby Digital+,
  `E_AC3_JOC`/`MAT` = Atmos, `AC3`, `DTS`…). No such output means the app
  decodes to PCM itself (stereo AAC); the box never says channels or bitrate.
- **`source/plex`**: not polled into sessions; `Plays` imports what Plex
  recorded (history API, IDs from the library's GUIDs, legacy agents too) and
  `store.AddPlay` stores each as a closed, identified session. `NowPlaying`
  lists this account's current sessions with the file's format (Plex writes
  Dolby Vision as "DoVi") and the selected audio stream: codec, channels,
  bitrate, and "Atmos" when its title says so. When Plex's own database is readable (MiSalaTV on
  the Plex machine), plays come from its views table instead: it keeps each
  viewing's GUID after the file is deleted (watch-then-delete is the common
  case), resolved through Plex's metadata provider, or the IDs the library
  stored for titles the provider does not know yet. Same source keys as the
  HTTP history, so both and the tvpresence import dedupe.

Each has a live test that runs only with the device's address and key.

## Engine

The engine keeps one open session per device and applies today's rules
(the Python recorder's, unchanged; see the `python-final` tag):

- opens when a recorded app reports `playing`; excluded apps never record
- counts only time spent `playing`; gaps over 30 s are not counted
- closes after `close_grace` (60 s) in another app, or `pause_timeout` (30 min) paused
- splits when the media id changes after leaving the player
- drops sessions under `min_seconds` (120 s); hides unidentified ones under an app's own minimum (YouTube 20 min) as *short*
- resumes the open session after a restart within `resume_window` (10 min)
- on Android TV, coming back to the same title within 6 h continues the session

The engine is a state machine over observations: time comes from each
observation, never the wall clock, so every rule has a test with made-up
times, no TV needed (`internal/engine`, done). The database stays the source
of truth, because the dashboard can close or split a session at any moment.
The Python version's behaviour is the reference: the parallel run compares both.

The autoplay split is ported too: with a real position (Android TV), when the
identified episode passed 80 % of its TMDB runtime (not an estimate), at least
half of it was played, and the position restarts under 5 min, the tracker
asks `identify` for the next episode and `store.SplitNext` closes the session
and opens the next one with `auto_next_from` set. `store.UndoNext` gives the
time back when it was the same episode from the start.

## Identification

`internal/identify` uses what already exists, TMDB, instead of a catalog of
its own. One key per MiSalaTV build (the v4 read token or a v3 key), responses
cached 6 h.

- **Search** (the picker): a pasted IMDb id, TMDB link / `tmdb:movie:123` or
  TheTVDB link / `tvdb:123` resolves directly; anything else searches movies
  and shows by title.
- **Item**: the picked title becomes an item with TMDB, IMDb and TVDB ids,
  poster, the episode's title and runtime. When TMDB has no runtime for the
  episode yet, the show's usual length is used and marked *estimated* (never
  auto-sent).
- **Auto**, when a device publishes a title (Android TV): an alias wins;
  otherwise exactly one TMDB title whose name or original name is the
  published one, a show when the device gave episode numbers and a movie when
  not. Two films with that name (remakes) or no exact match: left for the
  user, because a wrong guess reaches Trakt. YouTube titles are video names,
  so there only aliases identify.
- **Next**: the episode after this one, rolling over to the next season with
  episodes.

Not ported (yet): the IMDb suggestion search the Python picker merges in (an
unofficial endpoint) and TVmaze as a fallback for episodes TMDB has not added.

## Corrections and aliases (instead of a remap file)

trakt-scrobbler needs `remap_rules.toml` because it sends *titles* and lets
Trakt's search pick the item, which picks wrong for foreign titles,
remakes and same-name films. MiSalaTV sends **IDs** (TMDB / IMDb / TVDB), so
that whole class of error does not happen: the films in the current remap
file that also went through MiSalaTV are in Trakt and Simkl correctly with no
rule at all.

What can still be wrong is the identification itself: Plex matched the wrong
film, the picker's first result was the wrong one, or you chose badly. Two
pieces cover it:

1. **Correcting reaches the services.** `store.Identify` replaces a session's
   items. An old item that is the same title (same ID) is kept with its
   deliveries, so fixing a year or poster sends nothing again. An old item
   never sent is deleted. An old item already *added* somewhere is kept as
   replaced and those deliveries become `remove`: the sync takes that one play
   (at its watched time, never other viewings) back out of Trakt / Simkl,
   then `removed`, and the item is deleted once no service has it.
   The Python dashboard today deletes the old items and leaves the wrong
   entry in Trakt; this fixes that.
2. **Aliases remember a correction.** "What this app (or any app, or Plex)
   calls *X* (in year *Y*, or any year) is *this ID*." Made from the dashboard
   when you correct something ("remember for next time"), matched with
   normalized titles (case, accents, punctuation do not matter), the most
   specific first (this app over any, this year over any), with a hit count so
   dead ones can be cleaned up. They always resolve to an external ID.
   Identification checks aliases before searching; the Plex importer checks
   `plex` aliases before trusting Plex's own match.

Importing `remap_rules.toml` is not worth it: its rules point at Trakt slugs,
the files are a handful, and those plays are already correct.

## Sinks

```go
type Sink interface {
    Name() string                                             // "trakt", "simkl"
    Check(ctx context.Context, e []Entry) ([]Result, error)  // already in your history? on the service?
    Push(ctx context.Context, e []Entry) ([]Result, error)
    Remove(ctx context.Context, e []Entry) ([]Result, error) // a correction's wrong play
}
```

`internal/sink/trakt` and `internal/sink/simkl` go by external ID only
(IMDb, TMDB, TVDB for shows), at most one write per ~1 s, waiting out
`Retry-After`. Trakt: a play is "yours" if your history has it within
±12 h; Remove takes out only that play by its history id. Simkl keeps one
mark per title or episode, so Check reads your lists and Remove unmarks.

`internal/deliver` keeps today's rules: Plex plays always; TV sessions
once you watched ≥ 80 % of a real (not estimated) runtime, otherwise a
note says why; always Check before Push, so nothing is sent twice;
`not_found` asked again daily; five failures stop retries. The same title
again within 24 h of an earlier viewing that was sent (same movie, or
same episode, by ID) is not sent on its own (a start that never went out
does not count): it is usually one viewing resumed or recorded
twice, so the dashboard says so and its Send button confirms a real
second viewing. Statuses:
`pending`, `ready`, `added`, `not_found`, `skipped`, `error`, `remove` /
`removed`.

### Two ways to send: at the end, or live

Per destination (Settings → Where it sends → **Live** switch; `live = ["trakt"]`):

- **At the end** (default): each title goes to your history once the
  session ends and you watched `watched_percent` of it (80, the default and
  Trakt's and Simkl's own rule; 85; or 90, Plex's default).
- **Live** (scrobble): `server.scrobbler` follows, every 5 s, what the box
  (identified, real runtime and position) and Plex play, and calls the
  service's `/scrobble/start` on play, resume and seek, `/pause` on pause
  (not past 80 %: the services only take a stop there), `/stop` when it
  ends or the device moves on. Your profile shows "watching now"; a stop
  past the service's 80 % adds it to your history. Below *your*
  `watched_percent` the stop is sent at 79 % so it stays "in progress".
  The send at the end still runs, after the stop (`Deliverer.Live` holds a
  session the scrobbler follows): Check finds the play and marks it added,
  and only a title the live stop missed (Netflix identified afterwards, a
  failed call, an LG session without a position) is sent the usual way.
  Nothing is added twice: Trakt's history window and Simkl's one-hour
  duplicate guard (409 on stop) back that up.

Thresholds checked against the services (2026-12): Trakt scrobbles a stop
above 80 % and treats one below as a pause; Simkl marks watched at ≥ 80 %
and keeps a resumable playback below; Plex marks played at 90 % by
default (70–95 % configurable).

**Read-only** (`read_only = true`): only Check, never Push or Remove. The
parallel run uses it with the credentials tvpresence already has
(trakt-scrobbler's token, your Simkl folder), and `misalatv check` lists
what Trakt and Simkl have for what MiSalaTV identified. Sending is on since
the switch-over (2026-11-27); where the credentials come from is in
[Accounts and keys](#accounts-and-keys).

## Discord status

`internal/presence` talks to the Discord app over its local IPC (a Unix
socket: native, Flatpak, Snap, Vesktop; a named pipe on Windows) and shows
what tvpresence shows: an identified title with its poster, the episode
line or "Movie", and a progress bar when the device knows the real
position and the runtime is not an estimate; what the app published
(YouTube's title and channel); or just "Watching Netflix". It runs inside
`misalatv server` when the server is on the computer with Discord
(`presence = "on"`); the separate agent for a server elsewhere comes with
the API. Order: the LG's own app, then the box (minus Plex and music),
then Plex on any player. A status is sent only when it changes or after a
seek. `presence = "dry-run"` logs it instead (the parallel run, while
tvpresence owns the status). MiSalaTV's Discord application id, like its
TMDB key, goes into release builds at compile time from CI secrets
(`-ldflags -X …presence.DefaultClientID`, `…identify.DefaultKey`), so
nobody installing it sets either. Settings → Where it sends has a Discord
row: a Status switch (`presence = "on"|"off"`) and whether the Discord app
is open; the runner connects even while nothing plays so that can be told,
and the sidebar marks Discord "live" while it is connected.

## Netflix

Netflix publishes nothing on the TV (no media session metadata on Android
TV, an opaque media id on webOS), but the account keeps the viewing activity
with the exact start time of each title (only the latest viewing per title).
MiSalaTV reads it with the user's Netflix session through Netflix's internal
web API (as Universal Trakt Scrobbler does), matches each title to the TV
session that started within 5 min (a session with no entry of its own,
6+ minutes in, is the newest entry's title when that entry is from the
last 6 h: picking a title up again adds no entry), and identifies it through TMDB with
Netflix's English titles and real season/episode numbers
(`internal/netflix`; the server runs it every 2 min while Netflix sessions
from the last week wait, with `netflix = true` in the settings).

Getting the session, universally, in the same binary (no extension, no
password, no separate app):

1. **Automatic:** a readable browser on the same machine already has it
   (Firefox family: plain cookie store; Chromium on Linux/macOS; not
   Chrome/Edge on Windows, which use App-Bound Encryption).
2. **Connect Netflix** (`misalatv connect netflix`, also a dashboard
   button): an installed Chrome, Edge, Brave or Chromium opens with an
   empty profile of MiSalaTV's own, as a plain window with nothing
   watching or driving it. If that profile is still signed in, no window
   opens at all. Chrome keeps cookie names and times unencrypted on disk,
   so MiSalaTV sees the sign-in (NetflixId) and the profile choice
   (profilesNewSession) and closes the window itself (where the store is
   locked, as on Windows, closing it yourself continues). Then the same
   profile is opened again with no window and no page,
   and the browser itself hands over its netflix.com cookies (CDP
   `Storage.getCookies`), which also works where the cookie file is
   encrypted (Windows). Watching the sign-in through the debugging port
   does not work: the browser then reports itself as automated and
   Netflix refuses the sign-in, and hiding that would be evading its bot
   detection, which MiSalaTV does not do. The session is saved (0600)
   next to the database, renewed cookies are written back, and it is the
   first source from then on.

There is deliberately no third, technical way (pasting cookies, editing
files): the dashboard explains, next to each unidentified Netflix session,
what Netflix does not tell the TV and that one sign-in fixes it. A home
with only a phone and a headless server needs a computer once for that
sign-in.

A PWA cannot do 2 (cross-site cookies), which is why it lives in the
binary, not the dashboard.

To verify: whether Netflix accepts a session signed in on another machine
or network and used from the home IP, whether it rotates the cookie on
use, how long it lasts, and that recent Chrome allows its debugging port
with a separate profile (it refuses it on the default one since 2025).

## Store (SQLite)

Pure-Go SQLite (`modernc.org/sqlite`, no CGO, so it cross-compiles). Times are
Unix milliseconds. Every row belongs to a user, so a hosted mode later is a
matter of more users, not a new schema.

```
users        id, name, created_at
devices      id, user_id, kind, name, address, created_at
sessions     id, user_id, device_id, source_key UNIQUE, app_id, app_name,
             started_at, last_seen_at, last_play_at, ended_at, played_ms,
             state (open|closed), hidden (''|ignored|short),
             media_id, hint_title, hint_extra, hint_season, hint_episode,
             position_ms, live_position_ms,
             video_codec, video_width, video_height, video_hdr, video_hdr_ms (JSON),
             auto_next_from, audio_codec, audio_channels, audio_kbps (v4)
items        id, session_id, kind (movie|episode), title, year, season, episode,
             episode_title, tmdb, tvdb, imdb, poster, runtime_min, runtime_estimated,
             replaced_at (a correction replaced it; kept until every service removed it)
deliveries   item_id, sink, status, error, attempts, updated_at   PRIMARY KEY (item_id, sink)
aliases      id, user_id, app_id, match_title, match_year, kind, title, year,
             tmdb, tvdb, imdb, hits, created_at   UNIQUE (user_id, app_id, match_title, match_year)
credentials  user_id, service, data (JSON), updated_at            PRIMARY KEY (user_id, service)
schema_version
```

`deliveries` replaces the `trakt_status` / `simkl_status` columns: adding a
destination is new rows, not a new column.

## API and the agent protocol

Same security model as CatchMe: loopback by default, `Authorization: Bearer`,
Origin and Host checks. Listening on the LAN (for a NAS) is an explicit flag
and then requires HTTPS or a reverse proxy.

- Dashboard: REST for actions (`identify`, `next`, `ignore`, `push`, …) plus
  `/v1/ws` for live events, with a full snapshot on connect.
- Agent: `/v1/agent` WebSocket. The server sends the *presence state* per
  device (title, poster, position, playing/paused); the agent may also host
  sources and send their observations up the same connection, which is what a
  hosted mode would need: the TVs stay on the home network.
- Agents pair with a one-time code shown in the dashboard and get their own
  token, revocable per agent.

## Accounts and keys

Users never edit files or paste tokens:

| Service | How MiSalaTV gets in |
|---|---|
| Trakt | MiSalaTV's own Trakt app, **device code**: code on screen, approve on trakt.tv. New Trakt apps (since 2026-10) have **no client secret** (PKCE / client ID only); an older app's secret is optional (`MISALATV_TRAKT_APP_SECRET`) |
| Simkl | MiSalaTV's own Simkl app (an **OAuth 2.0** app): standard device flow (RFC 8628, `POST /oauth2/device`, `/oauth2/token`), code on simkl.com/pin with a link that has it filled in; no secret. It must ask for `scope=media:read media:write` (without it Simkl grants read only, and sending and scrobbling get 403 `insufficient_scope`); every request, search included, carries the user's token (`401 user_token_required` otherwise). Access tokens last 7 days and are renewed with the refresh token (180 days, sliding). A sign-in without write shows "Connect again" in Settings. Older Simkl apps get the PIN flow (`/oauth/pin`) as a fallback |
| Plex | **plex.tv/link** PIN (`POST plex.tv/api/v2/pins strong=false`, poll `/api/v2/pins/{id}` for `authToken`), with Plex's own QR image; no registered app — the client identifier is this copy's `install_id` (store setting), so Plex lists MiSalaTV under authorized devices. The server is the one on this computer if it answers, else your owned server from `clients.plex.tv/api/v2/resources` (local connections first). The token is saved as `MISALATV_PLEX_TOKEN` in the settings' `.env`, as before. Fallbacks: read Plex's own `Preferences.xml` when readable (not on Arch: it is the `plex` user's, mode 600), or paste a token |
| TMDB | MiSalaTV's own API key, with the attribution TMDB requires in the UI; the setup step shows only in a copy with no key at all |
| Discord | MiSalaTV's own application id (public by design) |

The client IDs are public (every request carries them, and any build
contains them), so they are **committed in the source**, not CI secrets:
a copy built by anyone signs in the same way. Only what grants access is
secret (the TMDB key, tokens). They live as `auth.TraktClientID`, `auth.SimklClientID` and
`presence.DefaultClientID`; release builds may set them with `-ldflags -X`.
`MISALATV_TRAKT_APP_ID` / `MISALATV_SIMKL_APP_ID` (environment or an env
file) override them for a build of your own.

### Sign-in flow

```
Settings → Connect ──POST /api/v1/signin/{service}──▶ auth.Provider.Start
                                                   (Trakt: auth.trakt.tv/oauth/device/code;
                                                    Simkl: api.simkl.com/oauth2/device)
   dialog shows code + link ◀── {user_code, url, direct, expires_at}
   you type the code on the service's page (any phone or computer)
   dialog asks GET /api/v1/signin/{service} every 3 s
                           server: Provider.Wait polls the service every `interval`
                           → token → auth.Save(<settings dir>/tokens/{service}.json, 0600)
                           → ApplySetup({service: on}): sinks += service, read_only off,
                             config saved → restart
   dialog sees "connected" (or, after the restart, setup.{service}.own) → closes
```

Plex uses the same endpoints and dialog (`service = plex`): on the code,
the server finds the Plex server and runs ApplySetup({plex: url, token}).
`misalatv connect trakt|simkl` does the same in a terminal (a server
without a screen). Sign out (`DELETE /api/v1/signin/{service}`, the Sign
out button) deletes the token file and turns the service off.

A token file holds the **client id of the app that issued it**: requests
name that app, whatever the build's defaults are later. `auth.Source`
hands out the access token and renews one a day before it expires (Trakt:
`auth.trakt.tv/oauth/token`; Simkl, if its OAuth 2.0 tokens carry an
expiry: `/oauth2/token`); a refresh token is single-use, so the new pair is
saved at once.

### Which credentials a destination uses

`deliver.Sinks`, per destination in `sinks`:

1. **MiSalaTV's own sign-in** (`tokens/{service}.json`) — always wins.
2. **Borrowed** (until you connect): Trakt from trakt-scrobbler's token
   (`[trakt] client_id` + `token_file`; when it expires MiSalaTV runs
   `trakts auth` so trakt-scrobbler renews it, since its refresh token is
   not MiSalaTV's to spend); Simkl from your Simkl folder (`token.json` +
   `SIMKL_CLIENT_ID`).
3. Neither: the destination is left out with a warning in the log.

### Migration (borrowed → own), done once per service

1. Register the app on the service (done by the owner of the project; the
   name shown on the consent page is the app's, renamable later).
2. Put its client ID in the source (`auth.*ClientID`) — public, committed.
3. Set up → Connect → type the code. From then on the own token is used;
   nothing else changes (history, deliveries and their statuses stay).
4. The borrowed settings (`[trakt]`, `[simkl]` in config.toml, the Simkl
   folder, trakt-scrobbler) are no longer read for that service and can be
   removed; leaving them is harmless. **Rollback:** Sign out, and the
   borrowed sign-in is used again when you turn the service on.

**Status (2026-12-01):** done on the owner's setup for Trakt (`edfortuny`)
and Simkl (`Eduardo`, after a second Connect: the first token was read-only,
see `docs/gotchas.md` → Simkl), and Plex connected with a code. Discord uses
MiSalaTV's own application; the borrowed DRPP id was removed. Both
destinations run Live, watched at 80 %.

## Migration from tvpresence

`misalatv import ~/.local/share/tvpresence/history.db` (also offered by the
setup wizard when it finds one):

- one device per old `source` (`tv` → LG webOS, `androidtv`, `plex`)
- seconds → milliseconds; `ignored` / `auto_hidden` → `hidden`
- `trakt_status` / `simkl_status` (+ errors, `pushed_at`) → `deliveries` rows
- read-only on the old file; running it twice imports nothing new
  (`source_key` and a stable mapping of old ids)

Parallel run: both versions record the same TVs for a week, each in its own
database, MiSalaTV sending nothing (no sinks):

```
misalatv init --from-tvpresence     # same TV, box, keys and Plex; no new pairing
systemctl --user enable --now misalatv
misalatv compare -since 24h -diff   # Go vs tvpresence, session by session
```

`compare` matches TV sessions by device, app and a start within 2 min (only
from when MiSalaTV started listening) and Plex plays by source key, and flags
played time off by more than 30 s (2 min for Plex runtimes), hidden-as-short,
open/closed and identification differences.

## Distribution

GoReleaser on a tag: binaries for linux/windows/darwin × amd64/arm64, a
multi-arch image on GHCR, AUR package, systemd/launchd/Windows service
install via `misalatv service install`. Self-hosting templates (Unraid,
CasaOS, Umbrel, Home Assistant add-on) come after the first release. CI
copies CatchMe's: tests with race and leak checks on three systems, and an
install-and-run smoke test of every package.
