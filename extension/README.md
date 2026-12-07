# MiSalaTV browser extension

Adds what you watch on streaming sites in Chrome, Edge, Brave, Vivaldi,
Opera, Firefox or its forks (Zen, LibreWolf, Floorp) to your MiSalaTV
history, like what you watch on TV. One code base: `node build.mjs` writes
`dist/chrome` and `dist/firefox` (Firefox runs the background as a script
and needs an add-on id) and a zip of each for the stores.

- `watch.js` runs on the streaming sites: the page's video (position,
  length, size) and what the page publishes about it, every 5 s.
- `page.js` runs inside those pages: it copies the page's media session
  (title, show or channel), which the extension's own scripts cannot see.
- `link.js` runs on MiSalaTV's dashboard (127.0.0.1, localhost): it says the
  extension is there and keeps the token from "Link" on `#/browser`.
- `background.js` sends MiSalaTV the tab that plays
  (`POST /api/v1/browser/events` with the token).

It asks for nothing else: no history, cookies or other tabs.

## Try it

1. Chrome: `chrome://extensions` → Developer mode → Load unpacked → this
   folder. Firefox or Zen: `node build.mjs`, then `about:debugging` → This
   Firefox → Load Temporary Add-on → `dist/firefox/manifest.json` (it stays
   until the browser closes; a signed build stays for good).
2. The extension's button → Link to MiSalaTV → Link.
3. Play something on a streaming site: it shows in Now playing.

Firefox lets you choose each site an extension reads, and does not allow a
site added in an update by itself: the button shows a **!** and its menu
has **Allow all streaming sites**.

## Releases

Raise `version` in `manifest.json` and push to main: the `extension`
workflow builds both and publishes the GitHub release
`extension-v<version>` (not marked latest, so the server's releases stay
first), which the website links to.

Firefox keeps only extensions Mozilla signed. With the repository secrets
`AMO_JWT_ISSUER` and `AMO_JWT_SECRET` (addons.mozilla.org → Developer Hub →
Manage API Keys) the workflow signs the Firefox build as **unlisted**:
automatic, free, not listed on the store, and the release gets a `.xpi`
that installs with one click. A version can be signed only once, so every
change needs a new version.

Later: the Chrome Web Store (one-time 5 USD; Edge, Brave, Vivaldi and Opera
install from it) and a listed add-on on addons.mozilla.org, which also
update by themselves.
