import type { Item, Session } from './api'
import { titleOf } from './format'

/** The name shared posts carry. One place, so the branding can change. */
export const BRAND = 'Couchlog'

const pad = (n: number) => String(n).padStart(2, '0')

/** "I'm watching Evil Lives Here S01E01 on HBO Max 📺 via Couchlog" */
export function shareText(s: Session, it?: Item) {
  let what = it ? it.title : titleOf(s)
  if (it?.kind === 'episode' && it.season && it.episode) what += ` S${pad(it.season)}E${pad(it.episode)}`
  return `I'm watching ${what} on ${s.app.name} 📺 via ${BRAND}`
}

/** The title's page to go with the post: IMDb (the best link preview), then Trakt, then TMDB. */
export function shareURL(it?: Item) {
  for (const site of ['imdb', 'trakt', 'tmdb']) {
    const l = it?.links.find((l) => l.site === site)
    if (l) return l.url
  }
  return ''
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

/** "My 2026 on TV: 312 h, 48 movies, 230 episodes. Most watched: The Curse 📺 via Couchlog" */
export function recapText(year: number, hours: number, movies: number, episodes: number, top?: string) {
  const h = hours < 10 ? hours.toFixed(1) : String(Math.round(hours))
  let t = `My ${year} on TV: ${h} h, ${movies} movie${movies === 1 ? '' : 's'}, ${episodes} episode${episodes === 1 ? '' : 's'}.`
  if (top) t += ` Most watched: ${top}.`
  return `${t} 📺 via ${BRAND}`
}
