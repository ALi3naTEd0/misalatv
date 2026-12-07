# MiSalaTV browser extension

Adds what you watch on streaming sites in Chrome, Edge, Brave, Vivaldi or
Opera to your MiSalaTV history, like what you watch on TV. One code base;
Firefox comes next with its own manifest.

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

1. `chrome://extensions` → Developer mode → Load unpacked → this folder.
2. The extension's button → Link to MiSalaTV → Link.
3. Play something on a streaming site: it shows in Now playing.
