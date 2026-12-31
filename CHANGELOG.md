# Changelog

| Part | Latest release | Where it comes from |
| --- | --- | --- |
| MiSalaTV (Windows, macOS, Linux, Docker) | 0.1.0-beta.9 | a `v…` tag |
| Android TV app | 0.1.0-beta.9 | the same `v…` tag |
| Phone app | 0.1.0-beta.9 | the same `v…` tag |
| Browser extension | 0.1.21 | [`extension/manifest.json`](extension/manifest.json), released as `extension-v…` |

MiSalaTV and its TV and phone apps are released together and share one
version. The browser extension has its own, because the browsers' stores
publish it at their own pace. **About MiSalaTV**, at the end of Settings,
shows the version of each one you have linked.

A build made from the code shows the release it comes from and what it has on
top: `0.1.0-beta.4-dev.12.gaaf5761` is beta 4 plus 12 changes
([`packaging/version.sh`](packaging/version.sh)).

## Next release

- **misala.tv has its own address:** https://misala.tv is the site, your account
  and your dashboard away from home. The earlier address keeps working for what
  is installed and linked already, and nothing needs linking again. A passkey
  belongs to the address it was made on, so sign in once with a link by email
  and add a new one.
- **Connecting Trakt is open to everyone:** Trakt approved misala.tv for the
  public, no longer by invitation only. A Trakt you already connected keeps
  working.
- **Trakt's new logo**, as Trakt draws it, and a page of the privacy policy on
  what misala.tv reads, sends and keeps when you connect Trakt or Simkl.
- **Anyone can create an account now:** sign-in emails come from misala.tv and
  reach any address. The account is optional, as always: it opens your dashboard
  away from home.
- MiSalaTV is now **misala.tv**, all in lowercase: in the logo, the dashboard and
  the apps. Nothing to do on your side: your history, your settings and the
  `misalatv` command stay as they are.
- **More info** under the synopsis, in Now playing and Where to watch, turns the
  title over to its details: who directed and created it, the cast with their photos, how long it is, where it
  comes from, its age rating and TMDB's rating.
- A Netflix title just started is no longer taken for the one you watched before
  it: while Netflix does not list it yet, MiSalaTV checks that the one before
  really plays again, and says it is still looking when it does not. It asks
  Netflix every 30 seconds until it knows, and a wrong guess is put right by
  itself when Netflix lists the real one.
- An episode so new that TMDB does not list it yet is known by its name in
  TheTVDB or Trakt, also when they have the last two the other way round. It was
  taken for the one before it, so finishing a season left its last episode in
  Continue watching.
- Continue watching shows at once when you open the dashboard: it asked the same
  things on the internet every time, one show after another.
- Continue watching no longer suggests an episode that is not out yet: when you
  are up to date the show leaves, and it is back the day the next one airs.
- Looking for devices no longer shows LG and Samsung TVs, which MiSalaTV does not
  read, as Android TVs with debugging off. A box with Kodi on it says the name
  the box has, not Kodi's.
- What you open in VLC, mpv and other video players on the computer MiSalaTV runs
  on is in your history too (Settings, Players on this computer). A file is known
  by its name, in any language, and its length tells films with the same name
  apart. Music and home videos are never recorded. Kodi's loose files are read
  the same way.
- Your queue: what you are going to watch next, in your order, with where. In
  Where to watch pick a service and a country and press Add to queue; without
  picking, MiSalaTV takes the best place (your Plex, your services at home, then
  with your VPN). It is on the dashboard and in List, checks again where each
  title is, and tells you there and on the phone when one left or no longer
  needs the VPN. A series leaves when you start it, a movie when you finish it.
- A film or series that just came out is told apart from older ones with the same
  name, even before any list says which service has it ("They're Here", on HBO
  Max the day it premiered).
- Plex on the box keeps the box's name in Now playing and on Discord with a VPN
  on the box too. Plex saw the VPN's address, so the name Plex gives the player
  showed instead.
- Now playing no longer keeps your show when Netflix goes on to another title,
  such as someone else's on another profile. The TV app could not tell that the
  player had closed, so the other title took your episode's name, marked it
  watched and went on to the next one
- Continue watching suggests the episode you left halfway, with its progress and
  the minutes left, instead of the one after it
- Now playing and Last watched show what the title is about, in two lines
- New seasons of shows you watched before MiSalaTV: with Trakt or Simkl
  connected, it also looks at the shows they say you finished (it only reads
  them) and tells you on the dashboard and the phone when the next season is
  out. Not the ones you left midway or dropped. A season released all at once
  is now news from its first episode.
- A new mark: a TV over a sofa, on the dashboard, the phone and TV apps, the extension and the desktop icons. Its screen says what goes on: green while something plays, amber when something waits for you, an outline at rest. The dashboard's header, its browser tab and the Windows icon beside the clock follow it
- Share: WhatsApp gets the picture. The phone app opens it with the picture and its words; on a computer each site opens with the words, and the picture is copied to paste there. Before, WhatsApp got only the words
- Phone widget: away from home it goes on following what plays, with its progress, through misala.tv when your MiSalaTV is linked to it. It stopped at the last reading once the phone left the home Wi-Fi
- Phone app: its icon fills the launcher's shape, and follows the phone's colours where icons do
- TV app: when the box is off as MiSalaTV starts, its app is looked at again minutes after the box is on; it waited six hours, and could stay a version behind for days. A MiSalaTV built from the code (the AUR's `misalatv-git`) also updates it, to the release it comes from
- Now playing: the progress line has a point where you are, which breathes while it plays, and a light that runs along what you have watched. Paused or in an ad it rests, in grey; with reduced motion set on the device, nothing moves
- About: the version of MiSalaTV says it is the one on your computer, and the browser extensions are listed together
- The logos of Hulu, Peacock, NRK TV, izzi tv, Claro Video, Vidio and Stremio. Now playing shows Netflix, YouTube, Paramount+, Apple TV, Crunchyroll, MUBI and CBC Gem by their full logos, as it did the others
- A device of a kind this version does not read is left out with a notice, instead of keeping MiSalaTV from starting
- The Linux packages no longer say MiSalaTV reads LG TVs
- TV app on its own, with no computer: the next episode in the same app starts its own entry (it stayed on the one before), and what plays shows live on Trakt and Simkl
- An episode watched on the TV app or the phone is measured by its furthest point, as on a TV read over ADB, so rewinding does not count twice
- Prime Video: while a title is being identified, the dashboard says each step as it happens: reading your history and when it reads again, getting the session back, or waiting because Amazon asked to
- Prime Video: a title your history names but TMDB does not have for sure now shows its name and says that MiSalaTV keeps tracking it and looking for it, and Identify starts from it. Before, MiSalaTV knew the name and did not say it
- Prime Video: the name is kept too when your history gives it after you finished watching
- Prime Video: after the window that gets the session back opens by itself, it does not do so again for an hour, also after a restart. It never opens while the session works, nor for a viewing whose name is already known
- Prime Video: on Hyprland, the window that gets the session back opens out of sight and never takes the focus. It comes to the front only if Amazon asks you to sign in
- Linux: the window that gets a Prime Video session back opens also when MiSalaTV started with the computer, before the desktop. It closed at once, and MiSalaTV asked you to connect by hand. A window that cannot open is tried again in five minutes, not a day later
- Prime Video: after connecting again, the first reading leaves Amazon a minute and a half since the last one instead of coming seconds later, which it refused and cost ten minutes more. Connect no longer tries first a session Amazon already ended
- Share: the upright pictures (Story and Post) show the poster, with the title as drawn and the facts over it. When there is no poster without words, the usual one is shown whole. Wide keeps the TV
- Netflix: what someone plays on another profile of the TV is no longer taken for a title you left at the same minute. Before saying you picked a title up again, MiSalaTV checks that it moved on your own profile
- A place in the video past the title's end no longer counts as watched: it belongs to something else that plays in an app that does not say its titles
- Hiding or correcting a viewing keeps the mark on Simkl when you watched the same film or episode another time. Simkl has one mark for all of them, and it went away
- Prime Video: Amazon is no longer asked every two minutes about a viewing it already answered for, which it refused with a wait
- Phone and TV apps: when Android or the phone refuses an update, the app says why instead of doing nothing. Samsung's Auto Blocker refuses every app from outside the stores
- Fire TV: the app says how to give it access there, and MiSalaTV gives it also when the app was installed by hand, Fire OS 6 included
- Tubi on the TV: the first episode of a show you had not watched there is identified by itself. Its app says the episode and not the show, which now comes from the title's public page on tubitv.com, with its exact length; films are found there by their IMDb id
- On a server with no screen (a NAS, Docker, Home Assistant), the first phone or
  laptop gets in with a key written in misala.tv's log, with no terminal. It
  works once; the next devices are allowed from the first.
- Home servers: our own store for Umbrel and Home Assistant
  (github.com/ALi3naTEd0/misalatv-apps), and templates for Unraid and CasaOS
  (`packaging/homeserver`).

## 0.1.0-beta.9 (2026-12-24)

- **About looks for a new version when you open it**, instead of saying "Up
  to date" from what it knew hours before.
- **MiSalaTV is in the [Microsoft Store](https://apps.microsoft.com/detail/9N2NGKQZN9P2)**: no "unknown
  publisher" warning, and each release goes there by itself.
- **On Windows, MiSalaTV has an icon beside the clock**: a click opens it, and
  the right button also offers to quit. An update or the uninstaller now asks
  it to close instead of stopping it by force.
- **On Linux, MiSalaTV updates with the rest of the system**: `apt` and `dnf`
  take it from [its own repository](https://ali3nated0.github.io/misalatv/),
  which the `.deb` and the `.rpm` add, and Arch has `misalatv-bin` and
  `misalatv` (built from source) in the AUR. If you have an older package,
  install this one by hand once.
- **`checksums.txt` names the `.deb` and `.rpm` files as you download them**,
  so `sha256sum -c` can check them.

## 0.1.0-beta.8 (2026-12-23)

- **The phone's widget shows what the TV plays**, not a video without a known
  title that started later on another device (a music video on the phone).
- **A video put aside while it loads is paused**, not playing for ever: its
  app can go on saying it plays at a place that does not move.

## 0.1.0-beta.7 (2026-12-23)

- **MiSalaTV updates itself.** Installed with the Windows installer or from
  the Linux and macOS archives, it looks for a new version every few hours,
  checks the download and puts it in place while nothing plays. **About**
  shows it, with **Update now** and a switch to turn it off. Installed as a
  package (.deb, .rpm, Arch, macOS) or in Docker, About says when there is a
  new version and how to get it; the Microsoft Store updates its own.
- **So do the phone and TV apps.** Allow it once ("This phone" on the phone,
  the **Update** button on the TV) and from Android 12 on new versions
  install with nothing to press; before that, Android asks you to confirm.
  This version is the last one to install by hand.
- **The TV and phone apps no longer close on Android 10 or older** as soon as
  something plays: they asked Android for something only 11 has. A release is
  no longer built with a call like that in it.
- Fire TV's own versions of Prime Video, YouTube, Apple TV and Hulu are told
  apart (Apple TV read as Prime Video), and what Amazon's home screen plays by
  itself is not recorded. Tried on an emulator with stand-in apps, not yet on
  a Fire TV.

## 0.1.0-beta.6 (2026-12-22)

### Fixed
- **Prime Video on Android TV is seen even when it says nothing.** After a
  trailer its app can go on playing a film while telling Android it plays
  nothing. MiSalaTV now looks at the box itself: Prime in front, protected
  video being decoded, and sound. (Needs USB debugging allowed, as for the
  picture's quality.)
- **It has a progress bar too.** With no place given by the app, MiSalaTV goes
  by where you left the title and what has played since, and says "About". It
  is only shown: it never marks something as watched. Prime's ads do not move
  it on, and it goes away rather than say the title is over while it plays.
- **Ads on Tubi no longer count as the show.** Tubi's clock runs on through its
  breaks, so the bar went ahead and a title could be marked as watched too
  soon. MiSalaTV now takes the breaks out. (Needs USB debugging allowed.)
- An episode is found when the app gives only part of its name with its number
  (Tubi's "Jason" is "Jason & Joy").
- **Two browser tabs playing at once** no longer take turns as what is on: the
  first one stays until it stops.
- **A show an app started by itself no longer shows in Up next**,
  nor as what you watched last. A title you
  left within its first minutes stays in your history, and no longer counts as
  watched for Up next, For you, your list, news or the year's recap.

### Behind the scenes
- MiSalaTV can be packed for the Microsoft Store and is tried on Windows by
  itself ([how](packaging/windows/msix/README.md)). It is not in the Store yet.
- [What MiSalaTV reads, keeps and sends](PRIVACY.md), in one page.
- The misala.tv account has a **Delete account** button.

## 0.1.0-beta.5 (2026-12-22)

### Highlights
- **A new look**, the same in the dashboard, the TV app, the phone app and its
  widget. What plays fills the top of the page with its own picture; one search
  finds everything (`/` opens it); your day is a timeline, history goes by
  title, and Settings is a short list that opens where you touch it.
- **Titles are found on their own far more often**: by their name in any
  language, by the service they play on, and by the episode you were on.
- **Nothing gets lost on the way to Trakt and Simkl.** History says under each
  title whether they have it, and what they do not list yet is asked again
  every day.
- **Away from home it holds**: a short drop in the connection no longer says
  your MiSalaTV is offline.
- **What you pay**: Insights shows each service's price beside what an hour of
  it costs you, and you change it right there.

### Dashboard
- Only the services you connected show. With no Trakt or Simkl, nothing is said
  about sending.
- Free services that also sell a plan (Plex Pass, Emby Premiere, YouTube
  Premium, ViX Premium, CBC Gem Premium, Channel 4+) let you add what you pay.
  Plex Pass and Emby Premiere can be yours for life.
- Plex, Jellyfin, Emby and Kodi are Your libraries, apart from the streaming
  services. Plezy counts as Plex.
- Settings explains the VPN question, in a place of its own.
- Picture and sound labels are cleaner, each thing on its own: `4K` `UHD` `HDR`
  `HEVC` `Dolby Digital+ 5.1`. 1080p and 720p are marked `HD`.
- Share has new pictures: what plays, on a TV in a dark room lit by its scene,
  and your year. Three shapes (Story, Post, Wide), to any app or saved.
- A browser can have the name you want (Work, Laptop, Home): Settings → Your
  devices → Rename.
- A title with no poster on TMDB takes IMDb's also when IMDb calls it a
  mini-series and TMDB a film.
- "Can't reach MiSalaTV" no longer comes up for a short drop, or when the phone
  wakes up.
- Your devices no longer closes by itself in Settings.

### Finding titles
- An episode is matched by its name in any language TMDB has, and by
  TheTVDB's when TMDB has none. When no one lists it, the one after your last
  is suggested, unless its length says it is another.
- The episode right after the one you just finished in the same app needs no
  confirming, nor does one the app names with a number ("Love Has Won 02").
- Of two shows with the same name, the one on the app's service is picked
  ("Infamia" on HBO Max). A film an app names slightly wrong is found by what
  its service has.
- The length comes first from the app or player showing the title, and from
  TMDB, TheTVDB or Trakt only when it gives none. A made-up length gives way to
  the real one, and a film out today gets one from Netflix or the browser.
- A Netflix play still missing from your activity after 10 minutes says why it
  may never show (another profile, or a VPN) and asks you to pick it.

### Prime Video
- When Amazon closes the session, MiSalaTV opens it again by itself as soon as
  something you watch needs its title. A window shows on the computer for a few
  seconds; it asks you only if Amazon wants the password.
- Connecting looks the title up at once, and a refusal from Amazon no longer
  passes for a connection, nor a wait for a disconnection.
- Opening Settings no longer asks Amazon for your history just to say it is
  connected.

### Trakt and Simkl
- A start you came back to later is part of the viewing that was sent, and a
  few seconds of a film no longer keep the whole viewing back.
- An episode played whole while its app's position stood still is sent when the
  next one started by itself, or asks you.
- A viewing is no longer held back because of a wrong one you hid or corrected.
- When they ask to wait, or there is no connection, what is due keeps its turn
  and goes afterwards; "watching now" shows once the wait is over.
- MiSalaTV asks both far less, so they make it wait far less.
- Their links show only on titles they have, and open the title's own page.
- Trakt is only connected from MiSalaTV (Settings → Connect). The token of an
  installed trakt-scrobbler is no longer used: **if yours came from there,
  connect Trakt once.**

### Android TV
- The audio says its channels and bitrate when the app sends Dolby or DTS to the
  TV. MiSalaTV measures the bitrate, so it shows about half a minute in.
- An episode no longer takes the resolution of the one before it.
- When an app goes on to the next episode by itself without saying so (Tubi),
  "now playing" starts over too. Going back to the start of an episode near its
  end no longer counts as the next one.
- A film or episode left paused at its very end counts as finished a minute
  later, instead of staying as what plays for half an hour.
- Plex playing on the box shows the box's name in Now playing and on Discord.

### Phone
- One bar on top instead of two, with This phone in it.
- The widget has a large poster and larger text, shows the picture and sound of
  what plays, and at home follows it every few seconds while the screen is on
  (with notification access).
- Leaving This phone before Up next had loaded no longer closes the app.

### Browser extension
- In Firefox Add-ons, for Firefox, Zen, LibreWolf and Floorp (140 or newer), and
  it updates itself from there. Its next version needs 142 or newer.
- NRK TV (tv.nrk.no), from a later version.

### Computer
- macOS: opening MiSalaTV right after it was stopped or updated starts it again.
- Restarting or updating no longer waits several seconds for a connection a
  browser opened and never used.
- The settings are saved whole or not at all: a power cut while saving no
  longer leaves them cut in half.
- Remote access is turned on only from the computer running MiSalaTV; the
  server now checks it too.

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
