import type { Item, Session } from './api'
import { titleOf } from './format'

/** The name shared posts carry: without ".tv", that apps turn into a link to
 *  an address that is not ours yet. */
export const BRAND = 'Misala'

/** Where a post sends who wonders what this is (the landing; misala.tv once it exists). */
export const SITE = 'https://misalatv-api.edfortuny-66a.workers.dev'

const pad = (n: number) => String(n).padStart(2, '0')

/** "Evil Lives Here S01E01" */
function nameOf(s: Session, it?: Item) {
  const what = it ? it.title : titleOf(s)
  return it?.kind === 'episode' && it.season && it.episode ? `${what} S${pad(it.season)}E${pad(it.episode)}` : what
}

/** What plays on a TV or a box, not on a phone or in a browser. */
export const onTV = (s: Session) => !/browser|phone/i.test(s.device.kind)

/**
 * What to say about what plays: a few ways, the person picks one. Each says
 * the title and lets out that nobody typed it.
 */
export function nowTexts(s: Session, it?: Item, at = new Date()): string[] {
  const what = nameOf(s, it), on = s.app.name === what ? '' : ` on ${s.app.name}`
  const h = at.getHours(), when = h >= 19 || h < 5 ? 'Tonight' : 'Right now'
  const who = onTV(s) ? 'my TV' : BRAND
  const t = [
    `${when}: ${what}${on}. I pressed play, ${who} wrote it down. 🛋️`,
    `Watching ${what}${on}. No check-ins, no lists. ${BRAND} keeps my diary by itself. 🛋️`,
    `What am I watching? Ask ${who}. (${what}${on}) 🛋️`,
  ]
  const pct = s.progress === undefined ? 0 : Math.round(s.progress * 100)
  if (pct >= 5 && pct <= 95) t.push(`${pct}% into ${what}${on}. I'm not the one keeping count, ${who} is. 🛋️`)
  return t
}

/** What to say about a year. */
export function yearTexts(year: number, hours: number, movies: number, episodes: number, top?: string): string[] {
  const h = hours < 10 ? hours.toFixed(1) : Math.round(hours).toLocaleString('en-US')
  const n = `${h} hours, ${movies} movie${movies === 1 ? '' : 's'}, ${episodes} episode${episodes === 1 ? '' : 's'}`
  const t = [
    `My ${year} on TV: ${n}. I never wrote any of it down. ${BRAND} did. 🛋️`,
    `${h} hours of TV in ${year}. My TV kept the receipts. 🛋️`,
  ]
  if (top) t.push(`My most watched of ${year}: ${top}. I know because my TV keeps the diary. 🛋️`)
  return t
}

export interface Target { name: string; href: string }

/** Where a post can go: each opens that site's own compose page. */
export function targets(text: string, url: string): Target[] {
  const e = encodeURIComponent, both = url ? `${text} ${url}` : text
  const t: Target[] = [
    { name: 'X', href: `https://x.com/intent/post?text=${e(text)}${url ? `&url=${e(url)}` : ''}` },
    { name: 'Bluesky', href: `https://bsky.app/intent/compose?text=${e(both)}` },
    { name: 'Threads', href: `https://www.threads.net/intent/post?text=${e(both)}` },
    { name: 'WhatsApp', href: `https://wa.me/?text=${e(both)}` },
    { name: 'Telegram', href: `https://t.me/share/url?url=${e(url || text)}${url ? `&text=${e(text)}` : ''}` },
  ]
  if (url) t.push({ name: 'Facebook', href: `https://www.facebook.com/sharer/sharer.php?u=${e(url)}` })
  return t
}
