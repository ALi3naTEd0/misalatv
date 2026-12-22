// Sessions put together by title: five episodes of a show in a day are one
// line that opens, not five.
import type { Session } from './api'
import { current, titleOf } from './format'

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

/** "Season 1, episodes 1 to 5", "Film · 2026" */
export function whatOf(t: Title) {
  if (!t.kind) {
    const h = t.sessions[0].hint
    return h?.title && h.subtitle ? h.subtitle : 'Not identified'
  }
  if (t.kind === 'movie') return `Film${t.year ? ` · ${t.year}` : ''}`
  const eps = t.sessions.flatMap(s => s.items).filter(i => i.kind === 'episode' && i.episode)
  const seasons = [...new Set(eps.map(i => i.season))]
  const nums = [...new Set(eps.map(i => i.episode!))].sort((a, b) => a - b)
  if (!nums.length) return 'Series'
  if (seasons.length > 1) return `${new Set(eps.map(i => `${i.season}.${i.episode}`)).size} episodes`
  const where = seasons[0] === 0 ? 'Specials' : `Season ${seasons[0]}`
  if (nums.length === 1) return `${where}, episode ${nums[0]}`
  const run = nums[nums.length - 1] - nums[0] === nums.length - 1
  return `${where}, episodes ${nums.length === 2 ? nums.join(' and ') : run ? `${nums[0]} to ${nums[nums.length - 1]}` : nums.join(', ')}`
}
