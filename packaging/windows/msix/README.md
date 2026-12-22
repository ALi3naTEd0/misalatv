# MiSalaTV in the Microsoft Store

`build.ps1` packs MiSalaTV as an `.msix` and `test.ps1` tries it on Windows.
The workflow [`windows-store.yml`](../../../.github/workflows/windows-store.yml)
runs both, and **publishes nothing**: you upload the package by hand.

The Store signs the package, so Windows shows no "unknown publisher" warning
and no certificate has to be bought.

## Before the first submission (only you can do these)

1. **Create the developer account** at https://storedeveloper.microsoft.com
   (individual). Microsoft checks your identity, and you accept its agreement.
2. In Partner Center, **reserve the name** MiSalaTV as an *MSIX or PWA app*.
3. Open **Product management → Product identity** and copy three values to the
   repository's **Settings → Secrets and variables → Actions → Variables**
   (they are public, not secrets):

   | Variable | Partner Center calls it |
   |---|---|
   | `STORE_NAME` | Package/Identity/Name |
   | `STORE_PUBLISHER` | Package/Identity/Publisher (`CN=…`) |
   | `STORE_PUBLISHER_NAME` | Package/Properties/PublisherDisplayName |

## For each version

1. Publish the release as always (a `v…` tag). Its Store package is made by
   itself, by the workflow **windows-store**. To make one again: **Run
   workflow** there, with the release in `ref` (like `v0.1.0-beta.6`; beta 5
   and older do not have the package's code).
2. Download **Microsoft Store package** from that run (kept for 14 days), unzip it, and upload the
   `.msix` in Partner Center → **Packages**. It says "not signed": that is right.

The Store wants versions like `1.1.6.0`; `build.ps1` works them out from the
release (0.1.0-beta.6 → 1.1.6.0, 0.1.0 → 1.1.99.0).

## What to fill in

- **Price:** free. **Category:** Entertainment.
- **Privacy policy:** https://github.com/ALi3naTEd0/misalatv/blob/main/PRIVACY.md
- **Website:** https://github.com/ALi3naTEd0/misalatv
- **Support:** https://github.com/ALi3naTEd0/misalatv/issues
- **Age ratings:** answer the questionnaire. MiSalaTV shows titles and posters
  of films and shows, plays no video, and users cannot talk to each other.

**Short description**

```
Keeps the history of what you watch on your TV by itself, on your own computer.
```

**Description** (what it needs goes first: Store policy 10.2.4)

```
MiSalaTV needs something to listen to: an Android TV or Google TV, or a Plex, Jellyfin, Emby or Kodi server on your home network. It does not play or download video.

MiSalaTV keeps the history of what you watch, by itself. It sees what your TV plays, works out the film or the episode, and adds it to a history that stays on your own computer.

• Your day as a timeline, what to continue, and what comes next
• How much you watch, where, and what an hour of each service costs you
• Sends what you watched to Trakt and Simkl, if you connect them
• Shows what you are watching on Discord, if you turn it on
• An optional free account opens your dashboard away from home

It starts when you sign in to Windows (turn that off in Settings → Apps → Startup), runs in the background and opens its dashboard in your browser. No ads and no tracking. Free and open source.

Good to know: Windows deletes an app's data when you uninstall it, and your history goes with it. Save a copy first in Settings → Backup.

Not affiliated with any streaming service, Trakt, Simkl, TMDB or TheTVDB.
```

**Search terms** (policy 10.1.3: at most seven, and no other product's name)

```
watch history
tv tracker
episode tracker
movie log
scrobbler
media center
what i watched
```

**Why `runFullTrust`** (Submission options → Restricted capabilities)

```
MiSalaTV is a desktop (Win32) program packaged as MSIX. It runs a local web server for its dashboard on 127.0.0.1, finds and talks to the user's own TV and media server on the home network, and opens the user's installed browser for its dashboard and for signing in to services the user chooses to connect. It needs no administrator rights, installs no driver or service, and changes nothing outside its own data folder.
```

**Notes for certification**

```
MiSalaTV has no window of its own: opening it from the Start menu opens its dashboard, http://127.0.0.1:7791, in the default browser. The first screen is the setup. No account is needed. Without a TV or media server on the network the dashboard opens and works, with an empty history. It starts at sign-in through a startup task, which can be turned off in Settings → Apps → Startup.
```

**Screenshots:** `screenshots/*.png` in this folder (1600×900; the titles are
the Blender open movies).

## If you already use the normal Windows version

The two keep separate histories. Before changing over: **Settings → Backup →
save**, uninstall the old one, install the Store's, and restore the copy there.
