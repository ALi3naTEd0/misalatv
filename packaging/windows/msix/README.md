# misala.tv in the Microsoft Store

`build.ps1` packs misala.tv as an `.msix` and `test.ps1` tries it on Windows.
The workflow [`windows-store.yml`](../../../.github/workflows/windows-store.yml)
runs both. A release also sends the package to the Store, once the four
secrets below exist.

In the Store: https://apps.microsoft.com/detail/9N2NGKQZN9P2

The Store signs the package, so Windows shows no "unknown publisher" warning
and no certificate has to be bought.

## Before the first submission (only you can do these)

1. **Create the developer account** at https://storedeveloper.microsoft.com
   (individual). Microsoft checks your identity, and you accept its agreement.
2. In Partner Center, **reserve the name** misala.tv as an *MSIX or PWA app*. (It was MiSalaTV
   until beta 10: both names are reserved for the app, and the package's
   `DisplayName` has to be one of them. The identity, `edfortuny.MiSalaTV`, and the
   startup task's id never change: Windows would take it for another app.)
3. Open **Product management → Product identity** and copy three values to the
   repository's **Settings → Secrets and variables → Actions → Variables**
   (they are public, not secrets):

   | Variable | Partner Center calls it |
   |---|---|
   | `STORE_NAME` | Package/Identity/Name |
   | `STORE_PUBLISHER` | Package/Identity/Publisher (`CN=…`) |
   | `STORE_PUBLISHER_NAME` | Package/Properties/PublisherDisplayName |

## Sending it from CI (once)

The app must already be in the Store (it is). Then, following
[Microsoft's guide](https://learn.microsoft.com/en-us/windows/apps/publish/msstore-dev-cli/github-actions):

1. Partner Center → **Account settings → Tenants**: create a Microsoft Entra ID
   (free), and check it is in the list there; if not, **Associate** it.
2. https://entra.microsoft.com → **App registrations → New registration**, then
   **Certificates & secrets → New client secret**. The secret expires: note when.
3. Partner Center → **User management → Microsoft Entra applications**: add that
   app with the **Manager** role.
4. In the repository, **Settings → Secrets and variables → Actions → Secrets**:

   | Secret | Where it is |
   |---|---|
   | `AZURE_AD_TENANT_ID` | Entra → Overview → Tenant ID |
   | `AZURE_AD_APPLICATION_CLIENT_ID` | the app's Application (client) ID |
   | `AZURE_AD_APPLICATION_SECRET` | the client secret's **Value** |
   | `SELLER_ID` | Partner Center → Account settings → Legal info → Developer |

To try it: **Actions → windows-store → Run workflow** with the release in `ref`
and `draft` in `publish`. It leaves the submission in Partner Center, not sent.

## For each version

Publish the release as always (a `v…` tag). The same **release** run makes the
package, tries it and submits it; Microsoft certifies it and it goes live by
itself. Without the secrets the run only warns. While a version is still in
certification the Store may refuse the next one: when it is done, run
**windows-store** with that release and `submit`.

CI sends only the package. When the texts or the pictures below change, run it
with `draft`, change them in Partner Center, and submit there.

By hand: download **Microsoft Store package** from the run (kept for 14 days),
unzip it, and upload the `.msix` in Partner Center → **Packages**. It says "not
signed": that is right. Beta 5 and older do not have the package's code.

The Store wants versions like `1.1.6.0`; `build.ps1` works them out from the
release (0.1.0-beta.6 → 1.1.6.0, 0.1.0 → 1.1.99.0).

## What to fill in

- **Price:** free. **Category:** Entertainment.
- **Privacy policy:** https://github.com/ALi3naTEd0/misalatv/blob/main/PRIVACY.md
- **Website:** https://misala.tv
- **Support:** https://github.com/ALi3naTEd0/misalatv/issues
- **Age ratings:** answer the questionnaire. misala.tv shows titles and posters
  of films and shows, plays no video, and users cannot talk to each other.

**Short description**

```
The dashboard for everything you watch: Android TV, Plex and your browser in one history, on your own computer.
```

**Description** (what it needs goes first: Store policy 10.2.4)

```
misala.tv needs something to listen to: an Android TV or Google TV, or a Plex, Jellyfin, Emby or Kodi server on your home network. It does not play or download video.

The dashboard for everything you watch. misala.tv notices what plays on Android TV, Plex and your browser, and keeps it in one history on your own computer. It works out the exact film or episode, even when the TV app does not say it.

Already on Trakt or Simkl? It's their companion too: a scrobbler for your TV, your browser and Plex, and what you watch gets there by itself.

• Your day as a timeline, what to continue, and what comes next
• How much you watch, where, and what an hour of each service costs you
• Sends the same history to Trakt and Simkl, if you connect them
• Shows what you are watching on Discord, if you turn it on
• Opens on your Android phone too, and away from home with an optional free account
• Keeps an encrypted daily copy of your history in that account, if you turn it on

It starts when you sign in to Windows (turn that off in Settings → Apps → Startup), runs in the background and opens its dashboard in your browser. No ads and no tracking. Free and open source.

Good to know: Windows deletes an app's data when you uninstall it, and your history goes with it. Save a copy first in Settings → Backup.

Called MiSalaTV until beta 10: same app, same history.

Not affiliated with any streaming service, Trakt, Simkl, TMDB or TheTVDB.
misala.tv uses Trakt but is not endorsed or certified by Trakt.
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
misala.tv is a desktop (Win32) program packaged as MSIX. It runs a local web server for its dashboard on 127.0.0.1, finds and talks to the user's own TV and media server on the home network, and opens the user's installed browser for its dashboard and for signing in to services the user chooses to connect. It needs no administrator rights, installs no driver or service, and changes nothing outside its own data folder.
```

**Notes for certification**

```
misala.tv (called MiSalaTV in earlier versions) has no window of its own: opening it from the Start menu opens its dashboard, http://127.0.0.1:7791, in the default browser. The first screen is the setup. No account is needed. Without a TV or media server on the network the dashboard opens and works, with an empty history. It starts at sign-in through a startup task, which can be turned off in Settings → Apps → Startup.
```

**Screenshots:** `screenshots/*.png` in this folder (1600×900; the titles are
the Blender open movies and the history is invented). `screenshots.mjs` takes them.

## If you already use the normal Windows version

The two keep separate histories. Before changing over: **Settings → Backup →
save**, uninstall the old one, install the Store's, and restore the copy there.
