# Gotchas

Things that cost real debugging time. Check here first.

## LG webOS

- `com.webos.media/getForegroundAppInfo` + `media_state` only give `appId`, `playState`, `type`, `mediaId`, `windowId`. **No title, no position, no duration** for third-party apps. That is why sessions need identifying.
- `mediaId` changes when the content changes, but also on some in-app navigation; the recorder only trusts it after the player was left.
- Hulu in Mexico lives inside the Disney+ app and shows up as Disney+.

## Trakt

- Always send a custom `User-Agent`. urllib's default gets Cloudflare `403 error code: 1010`.
- `/sync/watched` is truncated (100 items, no seasons for some shapes). Use paginated `/sync/history`.
- Only a scrobble **stop above 80 %** writes history. Below that it stays in `/sync/playback` (resume points), which is why "Trakt notified me but nothing is in my history". A `/scrobble/pause` past 80 % is refused ("use stop"), so the live scrobbler skips pauses there.
- Titles that exist on TMDB/IMDb/TVDB can still be missing on Trakt for days; search does not "pull" them on demand and VIP does not change that. Mark them `not_found` and push later.
- **Sign-in (2026-12):** apps created since 2026-10-01 have **no client secret** (PKCE / device code with the client ID alone), and every OAuth route moved to **`auth.trakt.tv`** (`/oauth/device/code`, `/oauth/device/token`, `/oauth/token`); the rest of the API stays on `api.trakt.tv`. Couchlog's own token renews itself a day before it expires.
- **Never refresh a borrowed token.** Refresh tokens are single-use: trakt-scrobbler's token (the fallback before Couchlog's own sign-in) is renewed by running `trakts auth`, never by Couchlog.

## trakt-scrobbler (`trakts`)

- It covers **Plex only** here, not the TV apps. The Universal Trakt Scrobbler browser extension is a different thing.
- `get_trakt_id(title, item_type, year)` takes the top fuzzy hit; its score guard is ineffective, so similar titles mis-match.
- Its cache (`~/.local/share/trakt-scrobbler/trakt_cache.json`) is permanent; `-1` means "no match". Wrong entries stick until removed by hand (back it up first).
- `item_type` must be `episode` or `movie`. Passing `show` silently writes bad cache entries.
- `422` lines in its log are benign (duplicate scrobble).

## Simkl

- `client_id` goes in the query string as well as the header.
- `POST /sync/history` returns `201` even when nothing matched — always read `not_found` in the body.
- ~1 POST/s; free tier ~500 writes/day; no rewatches.
- A title with **no release date on TMDB** is `upcoming` on Simkl; pushing it as watched returns `plantowatch` and only adds it to *Plan to Watch*. Fix the date on TMDB first, wait for Simkl to refresh, then push again.
- Completed shows do not list their episodes in some list endpoints; use `/sync/all-items/{movies,shows,anime}?extended=full&episode_watched_at=yes`.
- **AUTH V2 (OAuth 2.0) apps (2026-12):** the PIN flow (`/oauth/pin`) is refused (`unauthorized_client: use POST /oauth2/device`); use the RFC 8628 device flow (`/oauth2/device`, `/oauth2/token`), which also gives `verification_uri_complete` (a link with the code filled in). V1 client IDs cannot be upgraded and V1 retires around April 2027.
- **Ask for `scope=media:read media:write`.** Without it the token is **read-only**: `/sync/history` and `/scrobble/*` answer `403 insufficient_scope`, while reads keep working, so it looks half-broken. A sign-in saved without write shows "Connect again" in Settings.
- **Every V2 request needs the user's token**, even `/search/id` (`401 user_token_required`), only catalog pages are exempt. `app-name` and `app-version` are required on every request too.
- V2 access tokens last **7 days**; the refresh token 180 days, sliding and not rotating. `/users/settings` is a **GET** (POST is 403). A second `/scrobble/stop` of the same title within an hour is `409` (already watched).

## Plex

- `metadata_item_views` keeps `guid`/`grandparent_guid` after files are deleted; resolve with `https://metadata.provider.plex.tv/library/metadata/<id>` to get IMDb/TMDB/TVDB. That is why the importer runs every few minutes: it survives deletions, but the HTTP history alone does not.
- Brand-new titles can get a Plex GUID that `metadata.provider.plex.tv` still 404s, and episodes that only carry a `tmdb://` ID (no TVDB/IMDb). Simkl's Plex webhook then fails to match them silently; refreshing the show's metadata in Plex later usually fills the missing IDs.
- `/status/sessions` includes every account on the server and music; filter by `User.id` and type.
- The Plex webOS app (`cdp-30`) is ignored by the TV recorder to avoid duplicates.
- **Sign-in without a token hunt:** `POST plex.tv/api/v2/pins` (`strong=false`) gives a 4-character code for **plex.tv/link** and a QR image (**white on transparent**: show it on a dark background), then poll `/api/v2/pins/{id}` for `authToken`. Requests carry `X-Plex-Product` and a stable `X-Plex-Client-Identifier`. On Arch, `Preferences.xml` (where the server's own token lives) belongs to the `plex` user with mode 600, so reading it never works there.

## Android TV (Mi Box)

- **HDMI-CEC (LG remote controlling the box):** the box reads its CEC *physical address* from the TV only at boot or HDMI hotplug. Turning `hdmi_control_enabled` on at runtime leaves it at `0xFFFFFFFF` (no address), and in that half state Netflix lost its sound. Fix: `settings put global hdmi_control_enabled 1`, then **reboot the box**; it comes back with `physical_address: 0x1000` and the TV's key presses show up as `<User Control Pressed>` in `dumpsys hdmi_control`. SIMPLINK must be on in the LG (it was, the whole time).
- YouTube uploads of films often carry a misleading first line and the real title in the second one (e.g. `Bodega El Capricho de José Gordón` · `nº1 en Steak Revolution` = *Steak (R)evolution*). Both lines are stored (`hint_title`, `hint_extra`) and the now card offers the second line as one-click searches. Never match automatically from these titles: the user decides.
- HBO Max (and likely Disney+ / Prime Video) publish the **episode** name first and the **show** second (`Duty Calls` · `The Mad Pooper`). The dashboard pre-fills the search with the show for those apps and pre-checks the episode whose TMDB name matches; the user still confirms.
- **Resolution/codec**: `dumpsys media.metrics` logs a decoder record (codec, mime, width, height) when an app releases the decoder (end, pause, seek), so the dashboard's `4K · AV1` chip appears after the first release, not instantly. Classify by width: scope films are 3840×1606.
- **HDR of the content** (not the output, which is always HDR on the Mi Box): the Amlogic video driver logs `DV: [0,<ts>,<bitdepth>,<SDR|HDR10|HLG|DV>,0,0]` in the kernel log each time a video starts (`logcat -d -b kernel -v epoch`, readable over ADB without root). Matched to the session by time; the best format seen wins, since trailers and intros are often SDR. The kernel ring buffer is 256 KiB, so it is polled with the formats (~30 s).
- **HDR on the Mi Box (MiTV-AFKR0, Android 11)**: the output is always HDR ("Match content dynamic range" only offers *Always HDR*); SDR is converted. The switch exists internally (`setHdrPolicySource`, stored in `ubootenv.var.hdr_policy`) but is not reachable without root, and the LG's HDR picture mode therefore does not tell whether the content is HDR.
- Netflix registers a media session but with `metadata: null`: state and position only, no title.
- **`dumpsys media_session` prints `description=title, subtitle, description` unquoted.** A comma in a name looks like a separator (HBO: `One Child in Heaven, One in Jail, Evil Lives Here: …, null`; Tubi: `S03:E05 - Trent, null, <synopsis with commas>`). A field that is exactly `null` is the only sure boundary. Raw lines from every app go in `TestSplitDescription`: the replay only sees stored hints, never the raw line.
- **Audio format:** `dumpsys media.audio_flinger` shows a passthrough output (`OFFLOAD`/`DIRECT`) with `HAL format: AUDIO_FORMAT_E_AC3` (Dolby Digital+) while HBO plays. That output **stays open after you switch apps**, with `0 Tracks`: only one with an active track is what plays. Apps that decode themselves (YouTube: Opus/AAC) go through the mixer as PCM; their codec shows up in `media.metrics` when the app releases the decoder. The box never says the bitrate, and `Channel count: 2` on a passthrough output is the transport, not the content.
- **Surround on the box decides what Netflix sends:** with *Surround sound: PCM / Never* (`encoded_surround_output`, `FORCE_ENCODED_SURROUND_NEVER`) the box tells apps there is no surround, Netflix's own capabilities (`settings get global nrdp_audio_platform_capabilities`) say `ddplus enabled:false` and it streams **AAC stereo**. On *Automatic* (formats the TV reports over HDMI) Netflix sends **Dolby Digital+ 5.1** (`E_AC3` on an OFFLOAD output). Atmos stays off (`atmos enabled:false`) unless the TV reports it. The channels come from the output's effect buffer mask (`0000003f` = 5.1).
- **YouTube's position clock skips the box's sleep (2026-12-01).** A media session publishes `position` with `updated`, meant to be elapsed time since boot, and Couchlog advances it to now while playing. YouTube stamps it with a clock that does not count the time the box slept: after ~71 min of sleep, a film five minutes in read 88 %, and Live scrobbling marked *Meet Me Where I Am* watched on Trakt and Simkl after 18 min (taken back out). Each app's skew is learned when its stamp changes (play, pause, seek, new video), since Couchlog reads within seconds; under a minute counts as polling delay. Right after a Couchlog restart there is nothing to learn from: a stamp more than a minute old is then **unsure** (`Observation.PositionUnsure`). It still shows on the Now card, but it never raises the furthest point that counts as watched and Live scrobbling skips it, until the app publishes again (pause, seek, next video).
- YouTube's film store is called **"Películas y TV de YouTube"** in Mexico (also "Películas y series de YouTube"). Only that subtitle lets a YouTube title be identified automatically, and only with a single exact-name match.
- **The box changes address** (DHCP, a VPN app on it): Couchlog finds it again by its serial (`ro.serialno`), scanning the LAN for ADB with the already-trusted key only. A box behind a VPN that blocks the local network is simply not found.

## Netflix

- It says nothing on the TV, so Couchlog reads your Netflix **viewing activity**, which Netflix fills in a few minutes after you start: identification takes **2–6 min** (other apps: under a second). While an unidentified Netflix session plays, Couchlog asks every 30 s instead of every 2 min; the Now card says "Identifying…" with the reason.

- **Netflix's bookmark is the best evidence (2026-12-03).** The viewing activity has only title and date, but each title's metadata (`/nq/website/memberapi/release/metadata?movieid=`) carries `bookmark: {watchedDate, offset}` per movie and per episode (and `currentEpisode` for shows). Netflix moves it while playing on any device: seen 7 s old at 5023 s while the box said 5030 s. So a session is the movie or episode whose bookmark moved during it, at the TV's position (`netflix.AtBookmark`, logged `by="netflix (bookmark)"`): it answers resumes weeks later, titles started on another TV or at someone else's house on this account, A→B→A, down to the episode. Order: own entry (`Match`) → bookmark → position (`identifyByPosition`) → Continuations. Cost: one metadata read (`Client.Fresh`) per title, for the 8 newest titles in the activity, only while a session waits; a closed session is tried twice. The box itself says nothing more: media session `metadata: null`, no Netflix logcat, the intent is only `/browse`, `watch_next_program` is not readable from the shell, and port 9080 is Netflix's encrypted second-screen protocol (not to be used).
- **Resuming a title adds no activity entry and does not move its date (2026-12-03).** *Marcos* started at 15:28, stopped at 51 min, and was picked up at 23:48 from minute 52: the activity still said 15:28, so the 6 h continuation rule missed it and the session sat unidentified (no Live). Now a session that starts mid-title (furthest position minus played ≥ 3 min), with no newer entry and at least 6 min old, takes the title of the earlier identified Netflix session that stopped within 3 min of that point, on any TV and up to 120 days back, even with other titles watched in between (`netflix.ResumeStart` + `Store.StoppedNear`, logged `by="netflix (resumed)"`). If sessions of two different titles stopped there, it does not guess: the session stays for the picker.
- **Back to A after B (2026-12-03).** Continuations take the newest entry, so A picked up mid-way after watching B was taken as B. Order now: own entries (`Match`), then by position (`identifyByPosition`), then Continuations only for sessions that start from the top (`netflix.MidTitle` false).
- **Position matching is shared with Prime** (`internal/server/resume.go`): backwards (starts where an earlier session stopped) and forwards (stopped where a later session started). Forwards matters for Prime, whose history keeps one entry per title at the time it was last watched: picking a title up again before the first session was matched moves its entry away. It needs no request, so it also works while Amazon refuses.
- **A title finished weeks later is one viewing.** `deliver.PartsWindow` went from 24 h to 120 days: the earlier unsent parts of the same title are absorbed when the last one is sent. On Android TV the furthest position across parts counts; where the TV gives no position (LG), the parts' played time adds up.
- **Runtime from Netflix (2026-12-02):** brand-new titles often have no runtime on TMDB yet (*Marcos: Another World Is Possible*, out that week), and without one there is no progress bar, no end time on Discord and no live scrobble. Netflix's metadata carries `runtime` in seconds (movies and episodes), so it fills in when TMDB has none or only an estimate. The viewing activity itself has no duration.

## HBO Max

- There is no watch-history endpoint at all (only *Continue Watching*, ~90 days). The legacy `api.hbo.com` endpoints browser scrobblers used are dead. The TV recorder + dashboard is the workaround.

## Borrowed runtimes are estimates (2026-11-20)

When an episode has no runtime on TMDB, the show's typical length is used; failing that, for a
one-episode series, the runtime of TMDB's *movie* listing with the same IMDb id. That last one is
often a placeholder (The Mad Pooper S1E1: a 120-min movie listing for a docuseries episode, so
Discord showed an end of 2:00:00 and auto-send saw 15 %). Such items get `items.runtime_est = 1`:
Discord shows elapsed time only, the Now card says `of ~120 min`, and auto-send skips them with a
note ("send it if you finished it"). The Mi Box media session does not expose the duration
(`dumpsys media_session` prints position and title only), so there is no device-side fallback.

## Played time vs. position on Android TV (2026-11-20)

`played_seconds` adds up every playing interval of a session. Coming back to the same title within
6 h resumes the session, so restarting the episode (or rewinding) counted the same minutes twice:
18 min watched, back to YouTube, then the episode from 0 again showed "42 min played" at 23:00.
`sessions.position` keeps the furthest point reached and `sessions.live_position` the last sample.
For an Android TV session with one title the furthest point is the watched amount (list rows and
auto-send); the Now card shows the live position (`at 24:10 of ~120 min`) plus `reached …` when you
went back more than a minute.

## Dashboard (2026-12-01)

- It is a single-page app: a tab left open keeps the code it loaded. After an install it used to miss new buttons ("no Connect button"). `/api/v1/status` now carries the build (`ui`), and a page with another one reloads itself on the next status poll or when you come back to it, unless a dialog is open or you are typing.
- The old Python dashboard registered a service worker at `/sw.js` on the same address (`:8444`); `/sw.js` now serves one that unregisters itself.

## Prime Video (2026-12-02)

- **Why Amazon kept signing the session out (2026-12-03).** Amazon rotates `session-token` (and others) on its answers and treats an older one used again as a stolen session: it answers 503 and then signs the whole session out (the browser profile's copy too, so connecting again needs the password). Three ways Couchlog reused old tokens: renewals on a 503 or error answer were never written to `prime-session.json` (a restart went on with the replaced ones: the 22:55 refusal, then six restarts, then signed out); cookies Amazon deleted were kept; and the running client never reread the file when something else saved it (00:39 the service read, 00:40 a probe read and saved, 00:44 the service used its older token: 503, then signed out). Now every answer is saved (`fetch` defers `keepSession`), deletions are removed, and the jar is rebuilt when the file's `saved_at` is not its own. Connecting had the same flaw: it checks the session by reading the history, Amazon rotates the token in that answer, and the cookies saved were the ones from before the check, so the loop's first read (1 s later) used a replaced token and got 503 (00:49:54). It now saves `Client.current` (with the check's renewals) and counts the check as `last_read`. The window's profile is the other copy of the session: after Couchlog's reads its tokens are replaced ones, so opening it (Choose another profile, Connect) would send them. `Connect` first hands Couchlog's session back (`handBack` → `chromium.WriteCookies` over the debugging protocol, only when the saved session is newer than the profile's cookies), and the loop does not read while the window is open (`primeAllowed`). The browser target has no `Network.deleteCookies`; an expiry in the past deletes. **Never read Prime with a second client (probes, tests on the real session) while the service runs.** The last read and the refusal wait are also kept in the file (`last_read`, `wait_until`, `refusals`), so restarts do not ask Amazon in bursts.
- **No position from Amazon (checked 2026-12-03).** Unlike Netflix's bookmark, the watch-history entries carry only `gti`, title, type and `time` (episodes: `children` the same way). The detail page (`/detail/<id>`) ships only the string template `{minutesRemaining} min left`; the progress is filled in by the browser from Amazon's player APIs, which Couchlog does not call (tokens, rate limits, and a session Amazon already signs out easily). Prime stays on the entry's `time` (it moves to the last viewing, which is live enough) plus position matching on the box (`identifyByPosition`).
- **The box says nothing.** Prime's media session description is just `PrimeVideo` (the app's name; dropped as a title), and the app (`IgnitionActivity`, web-based) leaves nothing in windows, notifications or logcat. Identification comes from the account's watch history, like Netflix.
- **Connect Prime Video** (Settings) opens Couchlog's own Chrome profile (`prime-browser/`) on `primevideo.com/settings/watch-history`; the session is saved to `prime-session.json` (0600). Signed in = an `at-*-av` cookie on primevideo.com.
- **The history is JSON in the page**, in `<script id="dv-web-page-hydration-data" type="application/json">` (older pages: `type="text/template"`): widget `watch-history` → `content.content.titles[]` (date sections) → `titles[]` with `title.text`, `titleType` (movie | season), `time` (epoch ms) and, for a season, `children[]` episodes ("Episode 6: SIX"). Season titles read "Show - Season 3" or "Show, Season 1"; none = season 1. Movies carry the year: "The Odyssey (2026)".
- **`time` is when you stopped, not when it started**: tonight's S1E1 said 20:25:24, the box's last playback was 20:25:21, the session started 20:16. So a session matches entries from its start to 5 min after its last playback; a title appears only once you stop or finish it.
- **Each profile has its own history, and Couchlog reads only one.** Pick it in Couchlog's own window: **Choose another profile** in Settings opens it on the history page, you switch in Prime's own profile menu and close the window; Couchlog saves the profile that window ended on. With several profiles the card asks once, "Which Prime profile is used on the TV?", until you confirm (no request to Amazon) or choose another; with one profile it is confirmed by itself. If Prime sessions that ended more than 10 min before the last read are still unidentified, the card warns that they may be in another profile. Do not switch profiles from the script on every read: each switch (`/profiles/switch` → `na.primevideo.com/ap/k/pickactor` → `auth/return`) goes through Amazon's sign-in and replaces the session tokens. Doing it every 2 minutes on 2026-12-02 got the session signed out within an hour and the page answered HTTP 503 for a while after.
- **Keep every renewed cookie, from every host.** The new tokens come on `na.primevideo.com`; a jar read back only for `www` saves tokens Amazon already replaced. The client records every Set-Cookie on a primevideo.com host.
- **503 = Amazon refusing for now.** Couchlog waits 30 min, never retries in a loop. A sign-in page = signed out: no more requests until you connect again. Back-to-back requests (status + profile choice) got 503 too: reads are at least 90 s apart and the dashboard status uses what the loop last read. The wait after a 503 grows 10, 20, 30 min and resets on the next answer. Nothing is lost while waiting: the session stays pending (7 days) and is matched and sent (≥ 80 %) once Amazon answers; only the live "watching now" is missed. Never dress requests up as a browser to get past the 503.
- **A UK VPN on the box changes nothing:** the history is per account and profile, not per country (identified fine with the box on a UK VPN).

## Identifying by service: VPN, exact name, and titles with no data (2026-12-03)

- The country comes from the timezone (MX), but behind a VPN the app shows **another country's catalog**. HBO Max's "Seized" (2026) is on HBO Max in 21 countries, none of them Mexico. With nothing on the service here, the one title named **exactly** that on the service in any country wins.
- The published name, whole, beats titles that only share a word. "Contraband: Seized at the Border" and "...at the Airport" are on HBO Max MX, and the old rule saw two hits and gave up.
- A title with no provider data at all (brand-new) is identified by elimination among the exact-name titles:
  - drop the ones known to stream only on other services (Seized 2020 → Prime);
  - drop films shorter than what was already watched (a 9-minute short once you reach minute 10).
  - If exactly one remains, it is identified.
- `follow` retries Auto every 10 minutes of position, not just once per title, so the elimination fires during playback rather than in the hourly retry.
- Tubi's "I Spit on Your Grave" (11/22, tvpresence session 75) was not the user's (someone else watching on the same TV): marked ignored in the old database, so replay leaves it out.

## Tubi: autoplay doesn't publish a new playing state (2026-12-03)

- When Tubi moves to the next episode, it updates only the media session title ("S03:E09 - Ashley"). The PlaybackState keeps the old one: `position=306000, updated=<when E08 started>`.
- Extrapolating from that stamp makes E08's clock keep running through E09, which showed 58 min, 7 min in.
- Fix (`reanchor` in the androidtv source): a title that changes on an unchanged stamp starts at 0 where it changed. Any new state Tubi publishes (pause, seek) clears the anchor.
- Limit: after a Couchlog restart the reader has no memory of the change. The position reads as unsure (shown, but not counted) until Tubi publishes again; pausing and resuming fixes it on the spot.

## "Not mine": someone else watched it (2026-12-03)

- Hiding a session used to leave it on Trakt and Simkl if it had already gone. Now `SetHidden(Ignored)` turns the session's pending/ready/added/skipped/error deliveries into `remove`. `Replaced` also lists items of ignored sessions, so the usual removal loop takes them out. Showing it again turns `remove`/`removed` back into `pending`.
- Only sessions hidden from now on are retracted. Sessions ignored before this change keep their old statuses (`Replaced` picks only `remove`), so nothing old is pulled out by surprise.
- Live: `livePlays` skips sessions hidden in the database, and `scrobbler.forget` drops them without a stop. A stop at ≥80 % would mark the title watched. What was already in Trakt's playback progress (the start) stays there.
- "Not mine" on an episode saves `notmine:show:<tmdb>`. `identifyTx` hides later episodes of that show automatically. Showing any of them again deletes the rule.
- "Probably not yours": a Netflix or Prime session that is closed, ≥5 min, from the last week, and still unidentified after the profile's history was read ≥15 min after it ended gets `not_in_profile`. Needs a look offers Not mine / It was me. Prime counts only once its profile is confirmed as the TV's; otherwise every session would look foreign. The Netflix read time lives in memory, so after a restart nothing is flagged until the next read.

## Your list and arrivals (2026-12-03)

- The list is the one kept in Couchlog (table `watchlist`, + on For you) merged with Trakt's watchlist, Simkl's "plan to watch" and Plex's watchlist (discover.provider.plex.tv, IDs from Plex's metadata provider). All of them are read only; nothing is written back to those services.
- Plex items carry an IMDb id at times and no TMDB one: they are resolved with TMDB /find. Watched titles (Couchlog + Trakt/Simkl Seen) are left out whatever the list says.
- "Arrived": the table `availability` keeps since when each of your services has a title. The first look at a title stores 0 (what was there from the start is not news); a service that drops it loses its row, so it can arrive again. New = arrived ≤14 days ago.
- The first computation looks up ~190 titles on TMDB (~90 s on 2026-12-03); later reads come from TMDB's cache (~1.5 s). The result is cached for 1 h.
- "Not mine"/Hide also drops Trakt's playback progress for the items (GET/DELETE /sync/playback), 10 s later so a Live update in flight does not put it back.
- A list that fails to read (Trakt timed out on 2026-12-03, "TLS handshake timeout" / truncated JSON) uses its last good read instead of dropping out for the hour the list is cached. After a restart there is no last read yet, so that list is missing until it answers.
- "Shared with me" in Services (setting `shared:<service>`): someone else pays (a relative's Prime with your own profile). It counts as yours for For you and your list, with no price or cost per hour. Setting a price removes it.

## Where to watch (every country)

- `GET /api/v1/where/{movie|show}/{tmdb}` reads TMDB's watch/providers (JustWatch data) for every country at once, rentals and purchases included; the #/where screen groups it by service. Services are merged by name, because TMDB lists Prime Video under two ids (9 and 119). "You have it · with a VPN" means a service you pay for or someone shares, but not in your country's catalog for that title.
- A service's plans get their own TMDB provider ids ("Amazon Prime Video with Ads" 2100, "Netflix Standard with Ads" 1796, "Paramount Plus Premium" 2303). Matching is by name (`identify.ServiceOfProvider`: the brand alone or plus a plan), and `TMDB.Providers` adds the service's usual ids next to a plan's own, so For you, your list and Where to watch all keep up. Channels sold inside another service ("HBO Max Amazon Channel"), stores ("Apple TV Store", "Amazon Video") and other companies' bundles ("HBO Max on U-Next", "Disney+ Hotstar") do not count.
- Prime signed out twice (2026-12-02 21:42, 2026-12-03 20:36), both after bursts of restarts. A stop cancelled the request to Amazon mid-flight, so a token Amazon had just renewed was lost, and the next run used the replaced one, which Amazon treats as a stolen session. Now a request to Amazon is never cancelled (`context.WithoutCancel`, still bounded by the client timeout), the renewed cookies are saved as soon as the headers arrive, and `Server.Run` waits for an in-flight Prime request (`prime.Client.Wait`) before exiting. A sign-out is saved with the session (`signed_out_at`), so a restart does not ask Amazon again with a dead session. Now Playing says "Connect Prime Video again" instead of "wait" and checks the status every 2 min, since the status may ask Amazon.
- The Prime window did not close by itself (2026-12-03): the session Couchlog handed back still worked for the browser, so the window opened already signed in and there was never a new sign-in cookie to see. It now closes as soon as its own history (`chromium.LastVisit`) shows a Prime Video page that is not Amazon's sign-in (`signedInPage`), and a sign-in cookie counts by Updated as well as Created (Chrome keeps Created when it overwrites a cookie). A session Amazon signed out is never handed back to the window.
- The dashboard has no password, so `server.guard` keeps other websites out. `http.CrossOriginProtection` refuses cross-site requests that change something (curl, scripts and n8n send no Sec-Fetch-Site or Origin, so they pass). The Host check refuses names that are not this computer's, which stops DNS rebinding. Allowed are localhost, IP addresses, the hostname (and .local), *.ts.net, and `allowed_hosts` from config.toml; anything else gets 421.
- "Is it worth what you pay?" (Insights and Home) only judges services with a price in Services, never shared ones, and only once Couchlog has 14 days of history, with the 30-day window. Unused = 0 h, barely used = under 3 h, costly per hour = an hour costs 2.5× or more than the cheapest paid service you watched 3 h or more. Launchers, settings, app stores and JustWatch itself are not services (`notAService`), so they never show up in the services list either. Couchlog never cancels anything; it only says so.
- Imports (Settings → Bring your history) go to the `imported` table, never to Trakt or Simkl, and never into sessions: they do not count in hours, Insights or the recap. For you uses them as taste (an imported film weighs 0.7, a bit less than one finished here) and as "seen". Letterboxd has no IDs, so its films are matched by name and year on TMDB (search, then original/alternative names); IMDb by its tt id; TV Time by the show's TVDB id plus season and episode. TV Time's export format was taken from what other importers document (`tracking-prod-records-v2.csv`, rows whose `key` starts with `watch-`/`rewatch-`) and has not been tried on a real export. An IMDb *list* export is refused: it can't tell watched from want-to-watch. Lookups skip the replay cache (`Cache.Uncached`), and run 4 at a time, about a title a second each.
- Ratings are 1–10 (half stars). One you give in Couchlog always wins over an import; Trakt's and Simkl's are read (every 10 min) and count for For you, but go back to them only with "Send ratings" on in Settings (off by default). For you multiplies a title's weight by the rating (10 = ×1.5, 5 or less turns it against what's like it); a title only rated somewhere counts 0.4 × that, like something seen long ago.
