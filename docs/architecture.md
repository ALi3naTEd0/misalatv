# How misala.tv fits together

misala.tv is two pieces:

- **misala.tv**, the program on a computer at home. It keeps your history.
- **The cloud**, an optional site on Cloudflare with your account. It signs you in and passes requests to your computer, so you can open it from anywhere.

Your history lives only on the computer at home. The cloud knows who you are and which computer is yours, and nothing about what you watch. If you turn on the daily copy, it also keeps that, encrypted, without the code that opens it.

![misala.tv: the computer at home, the cloud, and the services it talks to](img/architecture.svg)

## At home: the program

misala.tv is a single Go binary (`misalatv server`) that runs in the background on a computer that stays on.

- **Sources** listen to each device on the home network:
  - Android / Google TV, over ADB or through misala.tv's own app on the TV
  - Plex, Jellyfin, Emby and Kodi, each through its own API
  - the video players of this computer (VLC, mpv…), known by the file's name
  - your browser, through the extension
  - your phone, through the phone app

  Each source reports what plays, and the engine turns those reports into sessions. See [go-design.md](go-design.md#sources).
- **Identification** names each session: the exact movie or episode, by TMDB ID. When the app doesn't say what plays, it uses your own Netflix activity or Prime Video history, read with your sign-in.
- **The store** is one SQLite file, `misalatv.db`, in the data folder (`~/.config/misalatv` on Linux).
- **Sinks** send what you finished to Trakt and Simkl by ID, and show it on Discord.

  These calls go straight from your computer to each service. The cloud is never in between.
- **The dashboard** is a Svelte app built into the binary, at `http://127.0.0.1:7791`. On its own it answers only on this computer.

## Three ways to open the dashboard

| | On the computer | Remote access | Your account |
|---|---|---|---|
| Where from | The computer itself | Phone or tablet on the same Wi-Fi | Anywhere, mobile data too |
| Account | No | No | Yes (passkey or email link) |
| Needs internet | No | No | Yes |
| Your data passes through | Nothing | Your home network | Cloudflare, in transit (never stored) |
| Install as an app (Android/iPhone) | n/a | No (plain http) | Yes (https) |
| Turn on | Always on | Settings → Remote access | Settings → Your account → Connect |

**Remote access** opens the dashboard to the home network. It has no password, so each new device asks once, and you allow it from the computer or from a device you already allowed. Turning it off keeps the allowed devices for the next time.

**Your account** is for everything else. The rest of this page explains how it works.

## The cloud

It is one Cloudflare Worker (`cloud/`) with three parts:

- **The Worker** serves:
  - the landing page, `site/`, at `/`
  - the account page at `/account`
  - the sign-in API (`/auth/…`)
  - linking (`/link/…`, `/connector/…`)
  - your dashboard, through the relay (`/c/<home>/…`)
- **D1**, a SQLite database, holds:
  - accounts, with their email, passkeys and sessions
  - link codes
  - which computer ("connector") belongs to which account
  - a hash of each phone's notification token, with the computer it belongs to
  - the encrypted copies of those who turn them on
  - episode lengths and names from TheTVDB, the same for everyone, with no trace of who asked

  It holds no history, and nothing that ties a title to you.
- **The relay** is a Durable Object, one per linked computer. misala.tv keeps a WebSocket open to it, and the relay passes each request from your phone down that socket and the answer back. It stores nothing.

### Accounts

You sign in with a **passkey** (Face ID, fingerprint or screen lock) or with a **link sent by email**. The link lasts 15 minutes and is used only when you tap the button on the page, so mail scanners that open links cannot spend it.

A browser that cannot keep passkeys, such as Firefox on Linux, falls back to the email link. The session is an HttpOnly cookie that lasts 30 days. Only its SHA-256 hash is stored.

Writes from the account page must come from the site itself: the Origin must match and the body must be JSON.

### Linking a computer to your account

![Linking: misala.tv asks for a code, you type it in your account, misala.tv picks up the link](img/linking.svg)

The first time you link, misala.tv makes an **Ed25519 key** and keeps it in `cloud.key` in its data folder. The private half never leaves the computer, and the cloud keeps only the public half.

Every call misala.tv makes after linking is signed with that key, over `misalatv:<action>:<id>:<timestamp>`, and the signature is only good for 5 minutes. Those calls are:

- the hello, every 15 minutes
- unlinking
- opening the relay
- sending, listing, bringing back and deleting encrypted copies (what is signed also covers the copy's hash, or which copy it is)

The code you type lasts 10 minutes, and its alphabet leaves out characters that look alike.

### The daily encrypted copy

Off until you turn it on in **Settings → Backup**. It is a copy, not a sync: no computer ever changes because of one until you restore it.

- **The recovery code** is 24 random characters (118 bits) and one more that catches typing mistakes. It stays in the computer's own settings, never travels inside the copies, and is neither shown nor accepted through the relay, only at home.
- **Sealing**, on the computer (`misalatv/internal/cloud/seal.go`): the database without its sign-ins, gzip, then AES-256-GCM with a key made from the code and a new random salt each time (HKDF-SHA256).
- **Keeping** (`cloud/src/copies.ts`): in D1, in pieces of 1 MB, up to about 6 MB in all. Of each computer stay the last two, one of this week and one older than a week. Up to 6 computers per account.
- **Bringing one back**: any computer linked to the same account lists them; the code opens them there, and the restore is the same as from a file.

### Two other things it does

- **Notifications on the phone app.** misala.tv writes the notice (a device wants to come in, a new episode is out) and the cloud passes it to Google's Firebase, which delivers it. The text goes through and is not kept.
- **Episode lengths.** When TMDB doesn't know how long an episode is, misala.tv asks the cloud, which asks TheTVDB with misala.tv's own key. The question is only a show's number, season and episode. It carries no account and works without one; like any website, Cloudflare sees the address it comes from.

### Opening your misala.tv from anywhere

![The relay: your phone asks the cloud, the cloud checks it's you and passes the request to your computer](img/relay.svg)

- **The socket is opened from home.** misala.tv dials out to the relay, so there are no ports to open on the router and no VPN.
  - It pings every 15 seconds. When a ping goes unanswered, it reconnects: at once if the connection had been up a while, and from 2 seconds up to 2 minutes apart if it keeps failing.
  - Cloudflare's hibernation keeps the idle socket free.
- **The Worker checks the request is yours.**
  - Not signed in: you go to `/account`.
  - The computer isn't linked to your account: 404.
  - Cookies never go down to your computer, and only a short list of safe headers does.
- **Your computer answers with its own dashboard**, the same one you use at home. The answer can be up to 64 MB, and what you send up to 8 MB.
  - If the connection has just dropped, the relay waits 10 seconds for misala.tv to come back.
  - If the connection drops with a request on it, the Worker asks once more on the new one, with a new pass. Only for what reads: a change may already have been made, so it is never sent twice.
  - While it stays away, opening the dashboard shows a page that tries again every 4 seconds and opens by itself.
  - No answer within 25 seconds: the cloud says your computer is offline, because the computer is off, asleep or without internet.
- **The phone's widget reads two things without your sign-in**: what plays now and Up next (`/p/<home>/…`). Home is tried first, and once a minute while away.
  - It does not send the phone's own token. It sends a key made from it, which reads only those two and only this way.
  - Your computer checks that key. Unlinking the phone ends it, and the phone learns this way in from your computer, at home.
- **Some files are public.** Browsers fetch the app's manifest and icons without cookies when you install it, so those few files are served for any linked computer.
- **One build serves both places.** The dashboard uses relative paths, so it works at `/` at home and at `/c/<home>/` through the cloud.

## What the cloud knows, and what it doesn't

| Knows | Doesn't know |
|---|---|
| Your email and your passkeys' public keys | Your history (a daily copy, if you turn it on, is there but encrypted: it sees its size and date) |
| When you last signed in | Your Trakt, Simkl, Plex, Netflix or Prime accounts |
| Which computers are linked to you, their name and version, when they last said hello | Your TVs, or your home network |

While you use the dashboard through your account, its pages and data pass through Cloudflare on the way to your phone, the same way any website does, and are not kept. To keep them off Cloudflare entirely, use Remote access at home and leave the account unlinked.

## Where the code is

| Piece | Path |
|---|---|
| Program (Go) | `misalatv/` |
| Cloud link and relay client | `misalatv/internal/cloud/` |
| Remote access | `misalatv/internal/server/remote.go` |
| Dashboard (Svelte) | `misalatv/web/`, built into `misalatv/internal/web/dist` |
| Worker, D1 migrations, relay | `cloud/` |
| Landing page | `site/`, served by the Worker; a change on main publishes it (`.github/workflows/landing.yml`) |

The diagrams are SVG files in `docs/img/`. They follow the reader's light or dark theme.
