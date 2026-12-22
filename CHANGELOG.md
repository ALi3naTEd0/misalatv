# Changelog

| Part | Latest release | Where it comes from |
| --- | --- | --- |
| MiSalaTV (Windows, macOS, Linux, Docker) | 0.1.0-beta.4 | a `v…` tag |
| Android TV app | 0.1.0-beta.4 | the same `v…` tag |
| Phone app | 0.1.0-beta.4 | the same `v…` tag |
| Browser extension | 0.1.19 | [`extension/manifest.json`](extension/manifest.json), released as `extension-v…` |

MiSalaTV and its TV and phone apps are released together and share one
version. The browser extension has its own, because the browsers' stores
publish it at their own pace. **About MiSalaTV**, at the end of Settings,
shows the version of each one you have linked.

A build made from the code shows the release it comes from and what it has on
top: `0.1.0-beta.4-dev.12.gaaf5761` is beta 4 plus 12 changes
([`packaging/version.sh`](packaging/version.sh)).

## Next release

- The dashboard has a new look: what plays fills the top of the page with its
  own picture, and the menu, the lists and the numbers step back. One search
  for everything (`/` opens it), your day as a timeline, history by title, what
  each service costs you by the hour, and Settings as a short list that opens
  where you touch it. IMDb, TMDB, Trakt and Simkl keep their links, in one
  colour.
- The TV app, the phone app and its widget look like the dashboard now. On the
  phone there is one bar on top instead of two, with This phone in it.
- Insights shows what you pay for each service beside what an hour of it costs
  you, and you change a price right there. Plezy counts as Plex, with its own
  logo while it plays.
- Away from home, a short drop in the connection no longer says your MiSalaTV
  is offline: what you were opening is asked for again, and if it really is
  off, the page waits and opens by itself when it is back.
- Free services that also sell a plan (Plex Pass, Emby Premiere, YouTube
  Premium, ViX Premium, CBC Gem Premium, Channel 4+) let you add what you pay,
  or that yours is for life.
- Plex, Jellyfin, Emby and Kodi are Your libraries, apart from the streaming
  services, in Settings and in What you pay.
- History says under each title whether Trakt and Simkl have it, without opening
  it. Only the services you connected show: with one, that one; with none,
  nothing, and no Sent or Not sent either. A start you came back to later is part of the viewing that was sent, a
  few seconds of a film no longer keep the whole viewing from Trakt, and an
  episode played whole while its app's position stood still is sent when the
  next one started by itself, or asks you.
- Opening Settings no longer asks Amazon for your Prime Video history just to say
  it is connected.
- Settings explains the VPN question, in a place of its own.
- Prime Video stays connected: when Amazon closes the session, MiSalaTV opens it
  again by itself as soon as something you watch needs its title. A window shows
  on the computer for a few seconds; it asks you only if Amazon wants the
  password.
- A film or episode left paused at its very end counts as finished a minute
  later, instead of staying as what plays for half an hour (Prime Video does
  that). If it goes on, it is still the same one.
- "Can't reach MiSalaTV" no longer comes up when the phone wakes up, and away
  from home a link to misala.tv that died is noticed in some 20 seconds, not a
  minute.
- Settings: Your devices closed by itself a few seconds after you opened it.
- Phone app: leaving This phone before Up next had loaded closed the app.
- A title Trakt or Simkl does not list yet no longer counts as something for you
  to review: MiSalaTV asks again every day, and says so in the panel.
- A browser can have the name you want (Work, Laptop, Home): Settings → Your
  devices → Rename. What it already played shows the new name too.
- Android TV: when an app goes on to the next episode by itself without saying
  it starts over (Tubi), "now playing" starts over too. It sat at 100 % of the
  new episode, which also told Trakt and Simkl it was at its end.
- A film TMDB has no length for takes the one the browser's player gives, so it
  is followed live and sent to Trakt and Simkl like any other.
- USA Network shows its own logo.
- Plex playing on the box shows the box's name in Now playing and on Discord
  ("on Android TV"), not the name Plex gives it ("on Xiaomi Box").
- An episode TMDB has not named yet ("Episode 3") is identified when it is
  the show's only unnamed one and the app's name for it matches no other.
- Of two shows with the same name, the one on the app's service is picked
  ("Infamia" on HBO Max). When TMDB has no names yet for several of its
  episodes, the one after your last is suggested.
- An episode is matched by its name in any language TMDB has, and by
  TheTVDB's name when TMDB has none. When no one lists the app's name for it,
  the one after your last (the first, if you have seen none) is suggested,
  unless its length says it is another.
  A name or place the two names share ("Ockham's Razor", "La navaja de
  Ockham") picks the episode before the order does.
- The episode right after the one you just finished in the same app is no
  longer a suggestion to confirm, even when its name matches none.
- An episode the app names as its show with a number after ("Love Has Won 02")
  is that episode, with nothing to confirm.
- The length comes first from the app or player showing the title (Android TV,
  phone, browser, Netflix, Plex, Kodi, Jellyfin, Emby), and from TMDB, TheTVDB
  or Trakt only when it gives none.
- Android TV: an episode no longer takes the resolution of the one before it
  (a 1440p one opened after a 4K one read as 4K).
- Android TV: the audio says its channels and bitrate when the app sends Dolby
  or DTS to the TV (Dolby Digital+ 5.1 · 256 kbps). The box does not say the
  bitrate: MiSalaTV measures it, so it shows about half a minute in.
- Going back to the start of an episode near its end no longer counts as the
  next one when the app still gives the same episode name.
- An episode's length from TheTVDB or Trakt counts as an estimate when they
  too only call it "Episode 3", and the box's app gives the real one while it
  plays: Colosio's last episode, 44 minutes watched to the end, was held as
  79% of a made-up 55.
- A Netflix play still missing from your activity after 10 minutes says why
  it may never show (another profile, or a VPN) and asks you to pick it,
  instead of "Identifying…" with no end.
- A film with no length yet (out today, not on TMDB) gets one: TMDB is asked
  again every 6 hours, and a film played in Netflix takes Netflix's own,
  found by the Netflix link TMDB lists. Progress and the send need it.
- MiSalaTV asks Trakt about an episode's length and name once every few
  hours instead of each time it needs them (Up next on every dashboard, the
  week's episodes): the many repeats got Trakt to make it wait, and to block
  your home's address for a while.
- Away from home, a short drop of the link to misala.tv no longer brings up
  "Can't reach MiSalaTV": the dashboard waits 15 seconds before saying so, and
  misala.tv waits for MiSalaTV to connect again instead of failing at once.
- A title with no poster on TMDB takes IMDb's also when IMDb calls it a
  mini-series and TMDB a film.
- macOS: opening MiSalaTV right after it was stopped or updated starts it again.
- A viewing is no longer held back as already watched because of a wrong one you
  hid or corrected: once that one is taken out of Trakt or Simkl, the others of
  the same title are checked again. The wrong one goes out first, so the real
  one is never taken with it.
- Phone widget: at home it follows what plays every few seconds while the
  phone's screen is on (with notification access). Before, it could be 15
  minutes behind.
- Phone app: the widget has MiSalaTV's colours, a large poster and larger text,
  and shows the resolution, HDR, codec and audio of what plays.
- Picture and sound labels are cleaner everywhere, each thing on its own: `4K`
  `UHD` `HDR` `HEVC` `Dolby Digital+ 5.1`. 1080p and 720p are marked `HD`.
- The Trakt link opens the title's own page also while Trakt asks to wait, and
  is trakt.tv's own address once Trakt has named the title. Requests
  no longer hang when the computer's connection changes.
- When Trakt or Simkl ask to wait, or there is no connection, what is due keeps
  its turn and goes afterwards. Before, it was given up after five tries.
- What plays shows as "watching now" on Trakt or Simkl once their wait is over.
  Before, a title found while they asked to wait was never shown there.
- MiSalaTV asks Trakt far less: your lists are read once, shared by every
  screen, and read again only when Trakt says they changed. Trakt also limits
  requests per internet address, for everything in your home together.
- MiSalaTV asks Simkl far less. A free Simkl account has 500 requests a day for
  all its apps, and every start used dozens to look at titles that only wait.
- Trakt and Simkl links show only on titles they have, and Simkl's opens the
  page directly too.
- Share has new pictures: what plays, on a TV in a dark room lit by its scene,
  with the service, picture and sound quality and how far it is; and your year.
  Three shapes (Story, Post, Wide), seen before they go, to any app or saved,
  with several ways to say it.
- Prime Video connected from the computer looks the title up at once, with what
  connecting just read, instead of asking Amazon again. The session also covers
  your Amazon site, and its cookies go out exactly as the browser had them.
- A film an app names slightly wrong is found by what its service has: Disney+
  calls Terror at the Mall (2014) "Terror in the Mall", a 1998 film it does
  not carry.
- When Amazon signs Prime Video out, Now playing has a Connect button: a window
  opens on the computer and often closes by itself, with no password.
- Connect Prime Video opens the window to sign in when Amazon no longer takes
  the session. Before, a refusal from Amazon could pass for a connection.
- While Amazon only asks to wait, Prime Video no longer shows as disconnected,
  so nobody signs in again for nothing.
- Phone widget: while a title is being looked up it says so and since when it
  plays, with a larger logo.
- Browser extension: NRK TV (tv.nrk.no), from its next version. Series with
  their season and episode, and films; trailers are left out.
- Trakt is only connected from MiSalaTV (Settings → Connect). The token of an
  installed trakt-scrobbler is no longer used, nor anything else of it.
- The browser extension is in Firefox Add-ons, for Firefox, Zen, LibreWolf and
  Floorp (140 or newer), and updates itself from there. Its next version needs
  142 or newer.
- Restarting or updating MiSalaTV no longer waits several seconds for a
  connection a browser opened and never used.
- The settings are saved whole or not at all: a power cut while saving no
  longer leaves them cut in half.
- Remote access is turned on only from the computer running MiSalaTV, as the
  switch says; the server now checks it too.

## 0.1.0-beta.4 (2026-12-11)

### Apps
- **Android TV app**: new. What plays, Up next, For you, your list and Where to
  watch on the TV, each opening its app. It records what plays by itself, or
  sends it to the MiSalaTV on your computer and keeps it while that is off.
- **Phone app**: new. The dashboard, what plays on the phone, Netflix and Prime
  Video sign-in, Play on TV, notices, a home screen widget, and sharing to
  Instagram.

### MiSalaTV
- Jellyfin, Emby and Kodi.
- Settings → Backup: download your history and restore it from a file.
- Installs and updates its TV app on an Android TV box by itself.
- Where to watch, the dashboard, Settings and the apps share one look; dates
  are always in English, with 12 or 24 hours as your device has them.
- About shows the version of every part.
- A Docker image, for a computer without a screen.
- The next episode's title arriving early no longer records one episode too
  many.
- Security: the findings of a full audit are fixed; the apps talk to MiSalaTV
  over HTTPS.

## Browser extension 0.1.19 (2026-12-11)

- Says its own version, for About.
- Chrome: the menu no longer asks again for the streaming sites you allowed
  when installing it, and the "!" on the button is gone.

## Browser extension 0.1.18 (2026-12-09)

- Keeps reporting away from home, through misala.tv.
- 0.1.15 to 0.1.17: each browser is named by its family and says which one it
  is.
- 0.1.14: link a browser on another computer with a code.
- 0.1.12: the popup writes its status as text, not HTML.
- 0.1.11: Firefox asks for consent before anything is sent.

## 0.1.0-beta.3 (2026-12-09)

- The browser extension: what you watch on streaming sites joins the same
  history.
- Linux packages (`.deb`, `.rpm`, Arch).
- The Plex app on the box is read like any other; a linked Plex server is
  optional.
- Episode names and lengths from TheTVDB and Trakt when TMDB has none.
- "I finished it", for a viewing MiSalaTV saw only part of.
- Android 14 boxes, and ad breaks no longer count as watched.

## 0.1.0-beta.2 (2026-12-05)

- misala.tv: open your MiSalaTV from anywhere, with a passkey or an email link.
- The dashboard on your home network, each device allowed once, and installable
  on a phone's home screen.
- Test mode per device.
- Couchlog is now MiSalaTV.

## 0.1.0-beta.1 (2026-12-04)

- First release.
