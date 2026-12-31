# Services

What misala.tv records today, and what is left to try. Updated 2026-12-13.

- **Android TV / Google TV:** any app that plays video is recorded. The apps
  below are the ones it knows by name.
- **Browser:** only the sites in this table, through the
  [extension](../extension/README.md).
- **Phone:** only the apps in this table, through the phone app.

## Supported

| Mark | Meaning |
|---|---|
| ✅ | tested: real viewings recorded and identified |
| 🟡 | in the code, not confirmed yet with a real viewing |
| – | not there |

| Service | Android TV | Browser | Phone | Notes |
|---|:-:|:-:|:-:|---|
| Netflix | ✅ | ✅ | ✅ | the app on the TV does not say the title: it comes from your account's activity |
| Prime Video | ✅ | ✅ | ✅ | same, from your watch history |
| HBO Max | ✅ | ✅ | 🟡 | |
| Disney+ | ✅ | 🟡 | 🟡 | |
| YouTube | ✅ | ✅ | 🟡 | |
| Tubi | ✅ | ✅ | 🟡 | the app on the TV names the episode and not its show: misala.tv looks the show up on the title's public page at tubitv.com |
| Pluto TV | 🟡 | ✅ | 🟡 | |
| ViX | 🟡 | ✅ | 🟡 | |
| USA Network | 🟡 | ✅ | – | |
| CBC Gem | ✅ | – | – | one viewing so far |
| NRK TV | 🟡 | 🟡 | – | TV: playback, position and quality are right, but the app does not say the title, so you pick it. Browser: from a later extension version (its site, `https://tv.nrk.no/*`, is not in the manifest yet); series tested with a test server, films not (the ones tried play only in Norway) |
| Vidio | 🟡 | – | – | TV: title, position and quality are right on the one title tried; not yet tried with one TMDB has |
| Stremio | 🟡 | – | – | TV: title, position, pause and quality are right (app 1.14.1, no account, a public-domain film). The app says only the title, with no year or length: a name several films share (*Night of the Living Dead*) waits for you to pick |
| Apple TV | 🟡 | 🟡 | 🟡 | |
| Crunchyroll | 🟡 | 🟡 | 🟡 | |
| Paramount+ | 🟡 | 🟡 | 🟡 | |
| Peacock | 🟡 | 🟡 | 🟡 | |
| Hulu | 🟡 | 🟡 | 🟡 | |
| MUBI | 🟡 | 🟡 | 🟡 | |
| Channel 4 | 🟡 | – | – | |
| Claro Video | 🟡 | – | 🟡 | |
| Mercado Play | 🟡 | – | 🟡 | |

**Your own library:** Plex (✅, also the Plezy app), Jellyfin, Emby and Kodi
(✅, few viewings so far), each through its own API: see
[Devices](../README.md#devices). Files opened in VLC, mpv and other video players on
the computer misala.tv runs on (✅, few viewings so far) are known by their name and length.

**Free, with a paid plan:** Plex (Plex Pass), Emby (Emby Premiere), YouTube
(YouTube Premium), ViX (ViX Premium), CBC Gem (CBC Gem Premium) and Channel 4
(Channel 4+). misala.tv counts them as free and never asks; **What you pay** lets
you add the price, or say your Plex Pass or Emby Premiere is for life.

## To test

A service moves up once a real viewing is recorded with the right title,
season and episode, and the right position.

### Free, no account

| Service | Country | Android TV app | What is left |
|---|---|:-:|---|
| NRK TV | Norway | yes | a way to know the title on the TV; a film that plays outside Norway; a show numbered by date (*Nytt på nytt*) |
| Fawesome | United States and others | yes | a way to see it at all: tried on the TV while a video played (app 21.7), it opens no media session, shows no text Android can read and adds nothing to the continue-watching row. The box only says that it has sound on, so there is no title, position or length |
| Vidio | Indonesia | yes | on the web only the first 7 minutes play without paying: that piece must not count as watched before the site can be added. Whether the TV app cuts it too |
| Stremio | any | yes | a series (how it names the episode) and a film with a name of its own, on the TV. On the web it needs its own streaming server, and the page gives the title |

### Needs a subscription, an account or to be in the country

Nobody on the project has these. **If you do, you can help:**
[open an issue](https://github.com/ALi3naTEd0/misalatv/issues) saying what
misala.tv shows while you watch.

| Service | Country | What stopped the test (from Mexico, 2026-12-13) |
|---|---|---|
| VRT MAX | Belgium | asks to confirm Belgian nationality or residence; has an Android TV app |
| Play (was GoPlay) | Belgium | account |
| Streamz | Belgium | subscription |
| VTM GO | Belgium | only its privacy page was reached |
| TV 2 Play | Norway | subscription; has an Android TV app |
| Viaplay | Nordic countries | only its front page was opened |
| ADN | France | not available in the country |
| KIJK | Netherlands | not available in the country |
| Player.pl | Poland | not available in the country |
| Polsat Box Go | Poland | only its front page was opened |
| SkyShowtime | Europe | not available in the country |
| Go3 | Baltic countries | subscription; its free films were not tried |
| Tet | Latvia | only its front page was opened |
| Hotstar | India | not available in the country |
| discovery+ | several | not available in the country |
| AMC+ | several | not available in the country |
| Crave | Canada | the site answered with an error |

"Has an Android TV app" is said only where Google Play lists the app for TV;
for the others it was not confirmed.

### Not planned

- **Star+** is now in Disney+, **Wakanim** in Crunchyroll, and **HBO Go**'s
  site no longer answers.
- **Kinopub** and **AniLibria**: it is not clear that they have the rights to
  what they show.

## Adding one

- **Browser:** the site in `extension/manifest.json` (both lists) and `SITES`
  in `extension/watch.js`. Check it on the next episode too: some pages keep
  the previous one's data. A new site reaches people with the extension's next
  version, and the browser may ask them to allow it.
- **Android TV:** usually nothing. `KnownApps` in
  `misalatv/internal/source/androidtv/androidtv.go` gives the app its name.
- **Phone:** its package in `PhoneListener.kt`.
- **Everywhere:** name and logo in `misalatv/internal/api/service.go`,
  `misalatv/internal/presence/activity.go` and `misalatv/web/src/lib/logos.ts`,
  and for the browser `Sites` in `misalatv/internal/source/browser/browser.go`.
