# Chrome Web Store: what to fill in

Dashboard: https://chrome.google.com/webstore/devconsole → **New item** →
upload `extension/dist/misalatv-chrome-0.1.12.zip` (run `node build.mjs` in
`extension/` first if it is not there).

## Store listing

Don't list the supported sites in the description: the first submission
(2026-12-09) was rejected as keyword spam ("Yellow Argon") for that list.

**Description**

```
MiSalaTV keeps the history of what you watch on your TV by itself, on your own computer, and can send it to Trakt and Simkl. This extension adds what you watch in the browser to the same history.

How it works
• On the streaming sites it supports, it reads what is playing: the title, and the video's position and length.
• It sends that only to MiSalaTV on your own computer (127.0.0.1). Nothing goes to the developer or anyone else.
• MiSalaTV identifies it and adds it to your history like anything you watch on TV.

You need MiSalaTV (free and open source, for Linux, macOS and Windows): https://github.com/ALi3naTEd0/misalatv
Install it, open its dashboard, then the extension's button → Link to MiSalaTV.
```

- **Category:** Entertainment (or Productivity → Tools if Entertainment is missing)
- **Language:** English
- **Store icon (128×128):** `extension/store/icon-128.png`
- **Screenshots (1280×800), in this order:** `extension/store/screenshot.png`, `screenshot-history.png`, `screenshot-quality.png`, `screenshot-link.png`, `screenshot-private.png` (each from its .html with `shot.css`; the titles are the Blender open movies)
- **Small promo tile (440×280):** `extension/store/promo.png`
- **Homepage URL:** https://github.com/ALi3naTEd0/misalatv
- **Support URL:** https://github.com/ALi3naTEd0/misalatv/issues

## Privacy practices

**Single purpose**

```
Adds what the user watches on streaming sites to their own MiSalaTV watch history, a program running on their own computer.
```

**Permission justifications**

- `storage`:
  ```
  Keeps the address of the user's MiSalaTV (127.0.0.1 by default), the token created when the user links the extension, and the last thing sent, to show in the extension's menu.
  ```
- `alarms`:
  ```
  With the optional "Prime Video on the TV" setting on, asks the user's own MiSalaTV once a minute whether a title is missing. Unused while it is off.
  ```
- Host permissions (`http://127.0.0.1/*`, `http://localhost/*`):
  ```
  The only place the extension sends data: MiSalaTV, running on the user's own computer. It also lets the MiSalaTV dashboard page see that the extension is installed and hand it the link token.
  ```
- Optional host permissions (`http://*/*`, `https://*/*`, since 0.1.18; if asked):
  ```
  Optional, never asked at install. Requested only when the user links the extension to MiSalaTV running on another computer of their home (for example from a laptop): the browser asks the user to allow that one address, and misala.tv, MiSalaTV's own service that passes the reports on while the laptop is away from home. No other site is requested or read.
  ```
- Content scripts on the streaming sites (if asked):
  ```
  Reads, only while a video plays on these streaming sites, the title the page shows and the video's position and length, to add it to the user's history.
  ```
- **Remote code:** No, I am not using remote code.

**Data usage** — tick:

- **Web history** (the streaming pages where something plays and, only if the user turns it on, their Prime Video watch history list)
- **Website content** (the title of what plays and the video's position)

Then tick all three certifications:

- I do not sell or transfer user data to third parties, outside of the approved use cases
- I do not use or transfer user data for purposes that are unrelated to my item's single purpose
- I do not use or transfer user data to determine creditworthiness or for lending purposes

**Privacy policy URL:**
https://github.com/ALi3naTEd0/misalatv/blob/main/extension/PRIVACY.md

## Distribution

- **Visibility:** Public
- **Regions:** All regions

## Test instructions (if the form asks)

```
The extension talks only to MiSalaTV, a free, open source program the user runs on their own computer (https://github.com/ALi3naTEd0/misalatv). To test: install MiSalaTV from the releases page, which serves a dashboard at http://127.0.0.1:7791 (no account needed); click the extension's button → Link to MiSalaTV → Link; play a video on youtube.com: it shows in the dashboard's "Now playing".
```

Then **Submit for review**. Google usually reviews within a few days.
