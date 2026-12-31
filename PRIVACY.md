# misala.tv: privacy

misala.tv keeps the history of what you watch on your own computer. It has no
analytics, no ads and no telemetry, and its developer receives nothing of
what you watch. If you choose to keep a daily copy in your account, it arrives
encrypted, and only you can open it.

This covers the program (Windows, macOS, Linux, Docker), its Android TV and
phone apps, and the optional account. The browser extension has
[its own page](extension/PRIVACY.md).

## What it reads

- **Your TV or box, media server and browser**, only the ones you add: the
  app in front, what it says is playing, its position, and the picture and
  sound quality.
- **Your viewing history on Netflix and Prime Video**, only if you connect
  them. You sign in yourself in a browser window; misala.tv never sees your
  password, and keeps the resulting session on your computer.

## What it keeps, and where

On your computer, in its data folder: your history, your settings, and the
sign-ins of the services you connect. On Windows that is `%APPDATA%\misalatv`,
or the app's own private folder if you installed it from the Microsoft Store.

## What it sends, and to whom

| To | What | When |
|---|---|---|
| TMDB, IMDb, Wikidata | The titles or numbers it looks up, and requests for posters | To identify what you watch |
| The cloud | A show's number, season and episode, with no account, passed on to TheTVDB | When TMDB lacks an episode's length or name |
| The cloud | A copy of your history, lists, ratings and settings, encrypted on your computer | Once a day, only if you turn it on in **Settings → Backup** |
| Trakt, Simkl | What you watched and when, what is playing, and your ratings and lists as you use them | Only if you connect them |
| Netflix, Prime Video | Requests for your own viewing history | Only if you connect them |
| Plex, Jellyfin, Emby, Kodi | Requests for what is playing and your library | Only if you add them |
| Discord | What you are watching, through the Discord app on your computer | Only if you turn it on |
| GitHub | A request for the list of misala.tv's releases, and the download of a new one | Every few hours, to keep misala.tv and its TV and phone apps up to date (not in the Microsoft Store version) |

Each of them sees your internet address, as any website does, and has its own
privacy policy. misala.tv sells nothing and shares nothing with anyone else.

## Trakt and Simkl, if you connect them

- **What it reads, and why:** your name there, to show which account is
  connected; what you already marked as watched, so nothing is sent twice;
  what you left halfway, to clear it once you finish; and your watchlist and
  ratings, to show and change them in misala.tv.
- **What it sends, and why:** what you watch, to keep your history there; and
  the ratings and watchlist changes you make in misala.tv.
- **Where it stays:** on your computer only. The cloud and the developer never
  get your sign-in, and the cloud keeps none of this: it only passes your
  dashboard along while you use it from away.
- **How long:** the sign-in, until you press **Sign out**. Your lists are read
  again when needed, not stored. A note of what was already sent stays with
  your history, until you delete it.
- **To disconnect:** **Settings → Trakt, Simkl and Discord → Sign out** deletes
  the sign-in from your computer. You can also remove misala.tv from the
  connected apps in your Trakt or Simkl account.
- **To delete:** what was sent is yours, in your Trakt or Simkl account:
  delete it there, or hide the viewing in misala.tv to take it out. Everything
  else is on your computer, for you to delete.

misala.tv uses Trakt but is not endorsed or certified by Trakt.

## The cloud, if you create an account

The account is optional. It lets you open your misala.tv away from home.

- **It keeps** your email, your passkeys' public keys, your sign-in sessions,
  the name and version of each computer you link and when it last connected,
  and a hash of your phone's notification token.
- **It does not keep** your history, or anything that ties a title to you,
  unless you turn on the daily copy below.
- **The daily encrypted copy** is off until you turn it on in
  **Settings → Backup**. Your computer encrypts it (AES-256) with a recovery
  code that misala.tv never sends anywhere, so nobody here can open it, and
  nobody can recover it if you lose the code and the computer. It has no
  passwords or sign-ins. What the cloud can see is which computer made it,
  when, and its size. It keeps up to four per computer: the last two, one of
  this week and one older than a week.
- **Your dashboard passes through it** while you use it from away, and phone
  notices pass through it and Google's Firebase to reach your phone.
- It runs on Cloudflare. Sign-in emails are sent by Resend.

[How it works](docs/architecture.md) has the details.

## How it is protected

- What misala.tv exchanges with the services on the internet, the cloud
  included, goes over HTTPS. It asks your TV and media servers over your home
  network, in the way each one offers.
- The files with your sign-ins can be read only by your own user on the
  computer; on Windows they are in your user's own folder. They are not
  encrypted: anyone who can use your computer as you can read them.
- The dashboard opens only on your computer. If you turn on **Remote access**,
  each new device asks first and you allow it.
- Your account has no passwords to steal: you sign in with a passkey or a link
  sent to your email. It keeps only hashes of sign-in sessions, links and
  phone tokens.

## Your choices

- Hide or correct any viewing, and disconnect any service, in misala.tv.
- Save a copy of everything, or restore one, in **Settings → Backup**.
- Delete the copies in your account there, or on your account's page. Turning
  the daily copy off, or unlinking the computer, stops new ones and leaves
  the ones already kept until you delete them.
- Unlink a computer from your account at any time, or delete the account with
  **Delete account** on its page: your email, passkeys, linked computers
  and encrypted copies are erased from its database at once. Your history stays on your computer.
- Uninstall misala.tv to stop everything. The Microsoft Store version deletes
  your history with it; the other versions leave it in the data folder, for
  you to keep or delete.

## Questions

https://github.com/ALi3naTEd0/misalatv/issues (public: leave personal data
out of it).
