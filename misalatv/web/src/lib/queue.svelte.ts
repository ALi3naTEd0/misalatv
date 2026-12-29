// The queue: what you decided to watch next, in your order, and where.
import { api, type Place, type QueueItem, type Result } from './api'
import { toast } from './store.svelte'

export const queue = $state({
  items: [] as QueueItem[],
  loaded: false,
  show: false, // Your list opens on the queue
})

const names = new Intl.DisplayNames(['en'], { type: 'region' })
export const country = (c: string) => { try { return names.of(c) ?? c } catch { return c } }

/** "Netflix, VPN: Japan" */
export function placeText(p?: Place) {
  if (!p) return 'Not on your services'
  if (p.how === 'plex') return 'Your Plex'
  return `${p.service}${p.how === 'buy' ? ', rent or buy' : ''}${p.vpn && p.country ? `, VPN: ${country(p.country)}` : ''}`
}
/** What changed since you chose the place, or "". */
export function moved(q: QueueItem) {
  if (q.gone) return q.instead ? `Now on ${placeText(q.instead)}` : 'Not on your services now'
  return q.instead ? `Now on ${q.instead.service} in ${country(q.instead.country ?? '')}: no VPN needed` : ''
}

const kindOf = (r: { kind: string }) => (r.kind === 'tv' ? 'show' : r.kind) as 'movie' | 'show'
export const queued = (r: { kind: string; tmdb: number }) => queue.items.find(q => q.kind === kindOf(r) && q.tmdb === r.tmdb)

export async function loadQueue() {
  try { queue.items = await api.queue(); queue.loaded = true } catch { /* asked again on the next round */ }
}
export async function enqueue(r: Result | QueueItem, p?: Place) {
  try {
    queue.items = await api.enqueue(kindOf(r), r.tmdb, p)
    queue.loaded = true
    toast(`In your queue: ${r.title}, ${placeText(queued(r)?.place)}`)
  } catch (e) { toast(`Not added: ${(e as Error).message}`) }
}
export async function dequeue(r: { kind: string; tmdb: number }) {
  const kind = kindOf(r)
  queue.items = queue.items.filter(q => q.kind !== kind || q.tmdb !== r.tmdb)
  try { await api.dequeue(kind, r.tmdb) } catch (e) { toast(`Not removed: ${(e as Error).message}`); loadQueue() }
}
export async function move(i: number, by: number) {
  const to = i + by
  if (to < 0 || to >= queue.items.length) return
  const l = [...queue.items]
  l.splice(to, 0, ...l.splice(i, 1))
  queue.items = l
  try { await api.orderQueue(l.map(q => ({ kind: q.kind, tmdb: q.tmdb }))) } catch (e) { toast(`Not saved: ${(e as Error).message}`); loadQueue() }
}
