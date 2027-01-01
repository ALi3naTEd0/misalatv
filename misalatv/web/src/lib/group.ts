// Sessions put together by title: five episodes of a show in a day are one
// line that opens, not five.
import type { Session } from './api'
import { current, deliveryWord, titleOf } from './format'

export interface Title {
  key: string
  title: string
  kind?: 'movie' | 'show'
  tmdb?: number
  year?: number
  poster?: string
  /** oldest first */
  sessions: Session[]
  secs: number
}

const kindOf = (s: Session) => { const it = current(s); return it && (it.kind === 'movie' ? 'movie' : 'show') as 'movie' | 'show' }

/** The titles of these sessions, the last one watched first. */
export function byTitle(list: Session[]): Title[] {
  const out = new Map<string, Title>()
  for (const s of [...list].sort((a, b) => Date.parse(b.started_at) - Date.parse(a.started_at))) {
    const it = current(s), kind = kindOf(s)
    // not identified: each on its own, unless the app said the same show
    const key = it?.ids.tmdb ? `${kind}:${it.ids.tmdb}` : `s${s.id}`
    let t = out.get(key)
    if (!t) out.set(key, t = { key, title: titleOf(s), kind, tmdb: it?.ids.tmdb, year: it?.year, poster: it?.poster, sessions: [], secs: 0 })
    t.sessions.unshift(s)
    t.secs += s.played_secs
    t.poster ??= it?.poster
  }
  return [...out.values()]
}

/** Whether what you watched of a title is on a service: each film or episode
 * once (its sittings are one viewing), and what is missing in a few words. */
export function sentOf(t: Title, sink: string): { word: string; ok: boolean; bad: boolean } | undefined {
  const by = new Map<string, { ok: boolean; status: string; why?: string }>()
  for (const s of t.sessions) {
    if (s.hidden || s.open) continue
    for (const it of s.items) {
      const d = it.deliveries[sink]
      if (!d) continue
      const key = `${it.season ?? ''}.${it.episode ?? ''}`
      if (!by.get(key)?.ok) by.set(key, { ok: d.status === 'added' || d.status === 'skipped', status: d.status, why: d.error })
    }
  }
  const out = [...by.values()].filter(d => !d.ok)
  if (!by.size) return
  if (!out.length) return { word: '✓', ok: true, bad: false }
  const rank = ['error', 'not_found', 'pending']
  const d = out.sort((a, b) => rank.indexOf(a.status) - rank.indexOf(b.status))[0]
  const same = out.filter(x => x.status === d.status).length
  return { word: `${by.size > 1 ? `${same} ` : ''}${deliveryWord(d.status, d.why)}`, ok: false, bad: d.status !== 'pending' || !!d.why?.startsWith('Played ') }
}

/** "Season 1, episodes 1 to 5", "Film · 2026" */
export function whatOf(t: Title) {
  if (!t.kind) {
    const h = t.sessions[0].hint
    return h?.title && h.subtitle ? h.subtitle : 'Not identified'
  }
  if (t.kind === 'movie') return `Film${t.year ? ` · ${t.year}` : ''}`
  const eps = t.sessions.flatMap(s => s.items).filter(i => i.kind === 'episode' && i.episode)
  const seasons = [...new Set(eps.map(i => i.season ?? 0))]
  const nums = [...new Set(eps.map(i => i.episode!))].sort((a, b) => a - b)
  if (!nums.length) return 'Series'
  if (seasons.length > 1) return `${new Set(eps.map(i => `${i.season}.${i.episode}`)).size} episodes`
  const where = seasons[0] === 0 ? 'Specials' : `Season ${seasons[0]}`
  if (nums.length === 1) return `${where}, episode ${nums[0]}`
  const run = nums[nums.length - 1] - nums[0] === nums.length - 1
  return `${where}, episodes ${nums.length === 2 ? nums.join(' and ') : run ? `${nums[0]} to ${nums[nums.length - 1]}` : nums.join(', ')}`
}
