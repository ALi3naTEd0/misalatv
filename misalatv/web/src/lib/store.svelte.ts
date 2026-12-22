// App-wide state: where you are, and the data every screen shares, polled
// from the API. Screens load their own extra data (insights, services).
import { api, type Link, NeedsPairing, type RatingView, type Result, type Session, type Status } from './api'
import { syncClock } from './clock.svelte'

export type Route = 'home' | 'history' | 'list' | 'where' | 'insights' | 'recap' | 'services' | 'about' | 'setup' | 'browser' | 'test'
const ROUTES: Route[] = ['home', 'history', 'list', 'where', 'insights', 'recap', 'services', 'about', 'setup', 'browser', 'test']

function parse(): Route {
  const r = location.hash.replace(/^#\/?/, '') as Route
  return ROUTES.includes(r) ? r : 'home'
}

export const app = $state({
  route: parse(),
  status: undefined as Status | undefined,
  now: [] as Session[],
  history: [] as Session[], // last 30 days
  testHistory: [] as Session[], // the same, from devices in test mode
  offline: false,
  pairing: false, // this phone or tablet waits to be allowed in (remote access)
  identifying: undefined as Session | undefined, // the Identify dialog's session
  toast: '',
  lookup: undefined as Result | undefined, // picked in the search: Where to watch opens on it
  ratings: {} as Record<string, RatingView>, // "movie:603": your rating, 1–10
})

addEventListener('hashchange', () => { app.route = parse(); scrollTo(0, 0) })

/** Opens a title: where to watch it, your rating, your list. */
export function openTitle(r: Result) { app.lookup = r; go('where') }
/** A title of a shelf or your list, as the search gives it. */
export const asResult = (t: { kind: 'movie' | 'show'; tmdb: number; title: string; year?: number; poster?: string; overview?: string }): Result =>
  ({ kind: t.kind === 'show' ? 'tv' : 'movie', tmdb: t.tmdb, title: t.title, year: t.year, poster: t.poster, overview: t.overview })

export function go(r: Route) { location.hash = r === 'home' ? '/' : `/${r}` }

// "Can't reach MiSalaTV" only once nothing has answered for a while: a
// restart or the misala.tv relay reconnecting (a few seconds, often several
// times an hour on some connections) is not worth the banner
const OFFLINE_AFTER = 15_000
// A page that slept (the phone locked, another tab in front) asked nothing
// meanwhile: that time is not time without an answer. Awake it asks every 5 s.
const ASLEEP = 20_000
let failingSince = 0
let lastFailure = 0
async function poll(fn: () => Promise<void>) {
  try { await fn(); failingSince = 0; app.offline = false; app.pairing = false } catch (e) {
    if (e instanceof NeedsPairing) { app.pairing = true; return }
    const now = Date.now()
    if (!failingSince || now - lastFailure > ASLEEP) failingSince = now
    lastFailure = now
    if (now - failingSince >= OFFLINE_AFTER) app.offline = true
  }
}
// The history changed (a title identified, a session closed, a send done):
// reload it now, and tell the screens that load their own data.
let rev: string | undefined
export const loadNow = () => poll(async () => {
  const r = await api.now(); syncClock(r.server_time); app.now = r.sessions
  if (r.rev && rev && r.rev !== rev) { loadHistory(); dispatchEvent(new Event('history-changed')) }
  if (r.rev) rev = r.rev
})
export const loadHistory = () => poll(async () => {
  app.history = (await api.history(30)).sessions
  app.testHistory = app.status?.devices.some(d => d.test) ? (await api.history(30, true)).sessions : []
})
export const loadStatus = () => poll(async () => { app.status = await api.status(); reloadIfUpdated(app.status.ui) })

// This page's own build: the bundle it was loaded from (none in development).
const mine = document.querySelector<HTMLScriptElement>('script[type="module"][src*="/assets/"]')?.src.split('/').pop()

/** After MiSalaTV is updated, a page left open reloads itself to get the new
 * dashboard, unless you are in the middle of something (a dialog, typing). */
function reloadIfUpdated(ui?: string) {
  if (!mine || !ui || ui === mine) return
  const el = document.activeElement
  if (document.querySelector('dialog[open]') || app.identifying || el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement) return
  location.reload()
}

// Coming back to the tab or the installed app checks at once.
addEventListener('visibilitychange', () => { if (document.visibilityState === 'visible') { loadNow(); loadStatus() } })

/** Put a changed session back into the lists without waiting for the next poll. */
export function replaceSession(s: Session) {
  const swap = (l: Session[]) => l.map(x => (x.id === s.id ? s : x))
  app.history = swap(app.history)
  app.testHistory = swap(app.testHistory)
  app.now = swap(app.now)
}

let toastTimer: ReturnType<typeof setTimeout>
export function toast(msg: string) {
  app.toast = msg
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => (app.toast = ''), 4000)
}

/** Sessions worth a look: finished, shown, not identified (and long enough to matter). */
export function toIdentify(list: Session[]) {
  return list.filter(s => !s.open && !s.hidden && !s.items.length && s.played_secs >= 300)
}

const sendIs = (status: string) => (s: Session) => !s.hidden && s.items.some(it => Object.values(it.deliveries).some(d => d.status === status))

/** Items whose sending went wrong. */
export const sendProblems = (list: Session[]) => list.filter(sendIs('error'))

/** Items a service does not list yet: the server asks again by itself, so nothing here waits for you. */
export const notListed = (list: Session[]) => {
  const mine = new Set(needsYou(list))
  return list.filter(s => sendIs('not_found')(s) && !mine.has(s))
}

/** Played for its whole length while the app's position stood still: only you know if you finished it. */
export const maybeFinished = (list: Session[]) => list.filter(s => !s.hidden && !s.open
  && s.items.some(it => Object.values(it.deliveries).some(d => d.status === 'pending' && d.error?.startsWith('Played '))))

/** Sessions whose episode is a guess from your progress, waiting for you to confirm it. */
export function guesses(list: Session[]) {
  return list.filter(s => !s.hidden && s.items.some(it => it.guessed))
}

/** What waits for you, each session once: guesses to confirm, titles to pick, sends that failed. */
export function needsYou(list: Session[]) {
  return [...new Map([...guesses(list), ...toIdentify(list), ...sendProblems(list)].map(s => [s.id, s])).values()]
}

/** Your ratings, from MiSalaTV, imports, Trakt and Simkl. */
export async function loadRatings() {
  try { app.ratings = (await api.ratings()).ratings } catch { /* stars stay empty */ }
}

/** Rates a film or show (1–10, half stars); 0 removes your rating. */
export async function rate(kind: 'movie' | 'show', tmdb: number, rating: number, title: string, year?: number) {
  const key = `${kind}:${tmdb}`
  const before = app.ratings[key]
  if (rating > 0) app.ratings[key] = { rating }
  else delete app.ratings[key]
  try {
    if (rating > 0) await api.rate(kind, tmdb, rating, title, year)
    else await api.unrate(kind, tmdb)
  } catch (e) {
    if (before) app.ratings[key] = before
    else delete app.ratings[key]
    toast(`Not saved: ${(e as Error).message}`)
  }
}

// Trakt and Simkl only while linked (the server already leaves them out of a
// title they do not have); IMDb and TMDB always
export const linked = (links: Link[]) =>
  links.filter(l => (l.site !== 'trakt' && l.site !== 'simkl') || app.status?.sinks.includes(l.site))
