import { api, type ListItem, type Session } from './api'
import { app, replaceSession, toast } from './store.svelte'
import { titleOf } from './format'

export function identify(s: Session) { app.identifying = s }

/** Sessions the Auto button is working on, so it shows a spinner. */
export const autoBusy = $state<Record<number, boolean>>({})

/**
 * Run automatic identification for this session now: Netflix's activity,
 * Prime Video's history (as soon as Amazon's pacing allows) or TMDB with
 * what the app published. Says why when it cannot.
 */
export async function autoIdentify(s: Session) {
  if (!s.id || autoBusy[s.id]) return
  autoBusy[s.id] = true
  try {
    const r = await api.autoIdentify(s.id)
    if (r.session) replaceSession(r.session)
    if (r.identified) toast(`Identified: ${titleOf(r.session ?? s)}`)
    else toast(r.message || 'Not identified: pick it by hand')
  } catch (e) {
    toast(`Could not ask: ${(e as Error).message}`)
  } finally {
    delete autoBusy[s.id]
  }
}

export async function setHidden(s: Session, hidden: boolean) {
  try {
    replaceSession(await api.setHidden(s.id, hidden))
    toast(hidden ? `Hidden: ${titleOf(s)}` : `Shown again: ${titleOf(s)}`)
  } catch (e) {
    toast(`Could not change it: ${(e as Error).message}`)
  }
}

/** You watched it to the end, though MiSalaTV saw less: it goes out as finished. */
export async function markFinished(s: Session) {
  try {
    replaceSession(await api.markFinished(s.id))
    toast(`Finished: ${titleOf(s)} · sending it`)
  } catch (e) {
    toast(`Could not mark it: ${(e as Error).message}`)
  }
}

/**
 * Someone else watched it: hidden, taken back out of Trakt and Simkl if it
 * got there, Live stops without marking it watched, and later episodes of
 * the same show hide themselves (until you show one again).
 */
export async function notMine(s: Session) {
  const sent = s.items.some(it => Object.values(it.deliveries ?? {}).some(d => d.status === 'added' || d.status === 'skipped'))
  const show = s.items.find(it => it.kind === 'episode')
  try {
    replaceSession(await api.setHidden(s.id, true, true))
    toast([`Not yours: ${titleOf(s)}`,
      sent ? 'taken back out of Trakt and Simkl' : '',
      show ? `later episodes of ${show.title} hide too` : ''].filter(Boolean).join(' · '))
  } catch (e) {
    toast(`Could not change it: ${(e as Error).message}`)
  }
}

/** Confirm a guessed episode as it is: it goes to Trakt and Simkl like any other. */
export async function confirmGuess(s: Session) {
  const it = s.items.find(i => i.guessed)
  if (!it?.ids.tmdb) return identify(s)
  try {
    replaceSession(await api.identify(s.id, it.kind === 'movie'
      ? { kind: 'movie', tmdb: it.ids.tmdb }
      : { kind: 'tv', tmdb: it.ids.tmdb, season: it.season, episodes: s.items.filter(i => i.kind === 'episode').map(i => i.episode!) }))
    toast(`Confirmed: ${it.title}${it.season ? ` S${it.season} E${it.episode}` : ''}`)
  } catch (e) {
    toast(`Not confirmed: ${(e as Error).message}`)
  }
}

/** Takes a title off your own list (it stays while it is on another of
 *  yours); set gets the list without it, and the one before if it failed. */
export async function offList(list: ListItem[], it: ListItem, set: (l: ListItem[]) => void) {
  set(list.flatMap(x => x.kind === it.kind && x.tmdb === it.tmdb
    ? (x.from.length > 1 ? [{ ...x, from: x.from.filter(f => f !== 'misalatv') }] : []) : [x]))
  try { await api.removeFromList(it.kind, it.tmdb) } catch (e) {
    set(list)
    toast(`Not removed: ${(e as Error).message}`)
  }
}
