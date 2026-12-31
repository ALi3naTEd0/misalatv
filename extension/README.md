# misala.tv browser extension

Adds what you watch on streaming sites in Chrome, Edge, Brave, Vivaldi,
Opera, Firefox or its forks (Zen, LibreWolf, Floorp) to your misala.tv
history, like what you watch on TV. One code base: `node build.mjs` writes
`dist/chrome` and `dist/firefox` (Firefox runs the background as a script
and needs an add-on id) and a zip of each for the stores.

- `watch.js` runs on the streaming sites: the page's video (position,
  length, size) and what the page publishes about it, every 5 s.
- `page.js` runs inside those pages: it copies the page's media session
  (title, show or channel), which the extension's own scripts cannot see.
- `link.js` runs on misala.tv's dashboard (127.0.0.1, localhost): it says the
  extension is there and keeps the token from "Link" on `#/browser`.
- `background.js` sends misala.tv the tab that plays
  (`POST /api/v1/browser/events` with the token).

It asks for nothing else: no history, cookies or other tabs.

## Try it

1. Chrome: `chrome://extensions` → Developer mode → Load unpacked → this
   folder. Firefox or Zen: `node build.mjs`, then `about:debugging` → This
   Firefox → Load Temporary Add-on → `dist/firefox/manifest.json` (it stays
   until the browser closes; the one from Firefox Add-ons stays for good).
2. The extension's button → Link to misala.tv → Link.
3. Play something on a streaming site: it shows in Now playing.

Firefox lets you choose each site an extension reads, and does not allow a
site added in an update by itself: the button shows a **!** and its menu
has **Allow all streaming sites**.

## Tests

`node --test test/*.test.mjs` (Node 22+ and a Chrome or Chromium; `CHROME=/path` if it is
elsewhere). It loads the real extension in a Chrome with a throwaway profile, on made-up
pages at the sites' addresses: nothing reaches the network or your misala.tv. When a site
changes its page, change the made-up one too. GitHub runs them on every change here, and
before a version goes to the stores.

## Releases

Raise `version` in `manifest.json` and push to main: the `extension`
workflow builds both and publishes the GitHub release
`extension-v<version>` (a pre-release, so it is never GitHub's "latest").

The same run submits each build to its store, which updates everyone once it
approves the version:

- [Chrome Web Store](https://chromewebstore.google.com/detail/misalatv/npeodimajnbbafihhmaddnoeoofninfj)
  (Edge, Brave, Vivaldi and Opera install from it): repository secrets
  `CWS_SERVICE_ACCOUNT` and `CWS_PUBLISHER_ID`.
- [Firefox Add-ons](https://addons.mozilla.org/firefox/addon/misalatv/)
  (Zen, LibreWolf and Floorp too): repository secrets `AMO_JWT_ISSUER` and
  `AMO_JWT_SECRET`, from addons.mozilla.org → Developer Hub → Manage API
  Keys. The license and the notes for Mozilla's reviewers are in
  `store/firefox-version.json`. The `firefox-listing` workflow, run by
  hand, puts `store/icon-128.png` and `store/screenshot*.png` in the listing.

Without a store's secrets the release still goes out, and that store's zip
is uploaded by hand. A store takes each version number once, so every change
needs a new version.
