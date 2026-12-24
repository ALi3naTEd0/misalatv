import { app, needsYou } from './store.svelte'

// MiSalaTV's mark, a TV over a sofa, on a 64 grid (docs/brand/make.py draws
// the icons from the same shapes). The screen says what goes on.
export const SOFA = 'M2 41a4.5 4.5 0 0 1 9 0v7h42v-7a4.5 4.5 0 0 1 9 0v11a5 5 0 0 1-5 5H7a5 5 0 0 1-5-5zM15.5 38h13a2.5 2.5 0 0 1 2.5 2.5v3a2.5 2.5 0 0 1-2.5 2.5h-13a2.5 2.5 0 0 1-2.5-2.5v-3a2.5 2.5 0 0 1 2.5-2.5zM35.5 38h13a2.5 2.5 0 0 1 2.5 2.5v3a2.5 2.5 0 0 1-2.5 2.5h-13a2.5 2.5 0 0 1-2.5-2.5v-3a2.5 2.5 0 0 1 2.5-2.5z'
export const SCREEN = { x: 14, y: 7, w: 36, h: 21, r: 3 }
export const TILE = '#1a1a1d', CLOTH = '#f5f4f1', LIT = '#2dd4bf', ASK = '#f5b95b'

export type MarkState = 'on' | 'ask' | 'rest'
export const markLight = (s: MarkState) => (s === 'on' ? LIT : s === 'ask' ? ASK : '')

/** What the mark says: something plays; else a title or a TV waits for you; else nothing does.
 * Playing goes first: what waits can wait until it ends. */
export function markState(): MarkState {
  if (app.offline) return 'rest'
  if (app.now.length) return 'on'
  return needsYou(app.history).length || app.status?.devices.some(d => d.state?.state === 'waiting') ? 'ask' : 'rest'
}

/** The tab's icon in that state, on its tile: a tab strip can be light or dark. */
export function tabIcon(s: MarkState) {
  const light = markLight(s)
  // drawn for the 16 px of a tab: no cushions
  const screen = light ? `<rect x="4" y="3" width="8" height="5" rx="1" fill="${light}"/>`
    : `<rect x="4.5" y="3.5" width="7" height="4" rx=".5" fill="none" stroke="${CLOTH}"/>`
  return 'data:image/svg+xml,' + encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><rect width="16" height="16" rx="4" fill="${TILE}"/>${screen}`
    + `<path d="M2 10a1 1 0 0 1 2 0v1h8v-1a1 1 0 0 1 2 0v2a1 1 0 0 1-1 1H3a1 1 0 0 1-1-1z" fill="${CLOTH}"/></svg>`)
}
