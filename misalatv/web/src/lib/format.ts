import type { Item, Session } from './api'

// MiSalaTV speaks English, so its days and months do too, whatever the
// device's language ("viernes night"); 12 or 24 hours stays the device's.
const hour12 = new Intl.DateTimeFormat(undefined, { hour: 'numeric' }).resolvedOptions().hour12
const english = (o: Intl.DateTimeFormatOptions) => new Intl.DateTimeFormat('en-US', o.hour ? { ...o, hour12 } : o)
/** A date or time in English: dateText(d, { month: 'short', day: 'numeric' }) */
export const dateText = (d: Date, o: Intl.DateTimeFormatOptions) => english(o).format(d)

const hm = english({ hour: 'numeric', minute: '2-digit' })
const day = english({ weekday: 'long' })

export const time = (iso: string | number) => hm.format(new Date(iso))

/** "Thursday afternoon · 2:31 PM" */
export function moment(ms: number) {
  const d = new Date(ms), h = d.getHours()
  const part = h < 5 ? 'night' : h < 12 ? 'morning' : h < 19 ? 'afternoon' : 'night'
  return `${day.format(d)} ${part} · ${hm.format(d)}`
}

/** A version in a few words: a release's own, or what a hand build has on top. */
export function versionText(v?: string) {
  if (!v) return 'not known yet'
  const m = /^(.*)-dev\.(\d+)\.g[0-9a-f]+$/.exec(v)
  if (m) return `${m[1]} + ${m[2]} change${m[2] === '1' ? '' : 's'}`
  return /^(0\.0\.0|dev)/.test(v) ? 'test build' : v
}

/** 4320 -> "1:12:00", 860 -> "14:20" */
export function clockTime(secs: number) {
  const s = Math.max(0, Math.round(secs)), h = Math.floor(s / 3600), m = Math.floor((s % 3600) / 60)
  const ss = String(s % 60).padStart(2, '0')
  return h ? `${h}:${String(m).padStart(2, '0')}:${ss}` : `${m}:${ss}`
}

export function minutes(secs: number) {
  const m = Math.round(secs / 60)
  return m < 60 ? `${m} min` : `${Math.floor(m / 60)} h ${String(m % 60).padStart(2, '0')}`
}

/** "45 min", "2 h", "2 h 18 min" */
export function howLong(secs: number) {
  const m = Math.round(secs / 60), h = Math.floor(m / 60)
  return m < 60 ? `${m} min` : `${h} h${m % 60 ? ` ${m % 60} min` : ''}`
}

/** The item playing: the last one (autoplay splits, multi-episode sessions). */
export const current = (s: Session): Item | undefined => s.items[s.items.length - 1]

export function episodeLine(it: Item) {
  if (it.kind !== 'episode') return it.year ? String(it.year) : ''
  const se = it.episode ? (it.season ? `S${it.season} · E${it.episode}` : `Special ${it.episode}`) : ''
  return [se, it.episode_title].filter(Boolean).join(' · ')
}

/** Title for a session, identified or not. */
export function titleOf(s: Session) {
  const it = current(s)
  if (it) return it.title
  return s.hint?.title || s.app.name
}

const SINK = { trakt: 'Trakt', simkl: 'Simkl' } as Record<string, string>
export const sinkName = (k: string) => SINK[k] ?? k

export function money(amount: number, currency: string) {
  try {
    return new Intl.NumberFormat(undefined, { style: 'currency', currency, maximumFractionDigits: amount < 100 ? 2 : 0 }).format(amount)
  } catch {
    return `${currency} ${amount.toFixed(2)}`
  }
}

export const hrs = (h: number) => `${h < 10 ? h.toFixed(1) : Math.round(h)} h`

const dayFmt = english({ weekday: 'short', month: 'short', day: 'numeric' })
/** "Today · Thu, Nov 27", "Yesterday · …", "Tue, Nov 25" */
export function dayLabel(ms: number, nowMs: number) {
  const d = new Date(ms), n = new Date(nowMs)
  const days = Math.round((new Date(n.getFullYear(), n.getMonth(), n.getDate()).getTime()
    - new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime()) / 86400000)
  const label = dayFmt.format(d)
  return days === 0 ? `Today · ${label}` : days === 1 ? `Yesterday · ${label}` : label
}

export const shortDate = (iso: string) => dateText(new Date(iso), { month: 'short', day: 'numeric' })

/** A delivery status in a few words. */
export function deliveryWord(status: string, why = '') {
  if (status === 'pending' && why.startsWith('Watched ')) return 'not finished'
  if (status === 'pending' && why.startsWith('Played ')) return 'did you finish it?'
  switch (status) {
    case 'added': case 'skipped': return '✓'
    case 'not_found': return 'not listed'
    case 'error': return 'failed'
    case 'remove': return 'removing'
    case 'removed': return 'removed'
    default: return 'waiting'
  }
}

/** Why a service you pay for may not be worth it, in a line. */
export function reviewLine(r: import('./api').Review) {
  const pay = `you pay ${money(r.price.monthly, r.price.currency)} a month`
  if (r.verdict === 'unused') {
    if (!r.last_used) return `Not watched since misala.tv started · ${pay}`
    const d = Math.floor((Date.now() - Date.parse(r.last_used)) / 86400000)
    return `Not watched in 30 days · last time ${d} days ago · ${pay}`
  }
  if (r.verdict === 'little') return `Only ${hrs(r.hours)} in 30 days · ${pay}`
  const per = r.per_hour !== undefined ? `${money(r.per_hour, r.price.currency)} an hour, ` : ''
  return `${per}${r.times?.toFixed(1)}× what an hour of ${r.than?.name} costs you`
}
