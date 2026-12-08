import type { Item, Session } from './api'
import { titleOf } from './format'

/** The name shared posts carry. One place, so the branding can change. */
export const BRAND = 'MiSalaTV'

const pad = (n: number) => String(n).padStart(2, '0')

/** "I'm watching Evil Lives Here S01E01 on HBO Max 📺 via MiSalaTV" */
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

/** "My 2026 on TV: 312 h, 48 movies, 230 episodes. Most watched: The Curse 📺 via MiSalaTV" */
export function recapText(year: number, hours: number, movies: number, episodes: number, top?: string) {
  const h = hours < 10 ? hours.toFixed(1) : String(Math.round(hours))
  let t = `My ${year} on TV: ${h} h, ${movies} movie${movies === 1 ? '' : 's'}, ${episodes} episode${episodes === 1 ? '' : 's'}.`
  if (top) t += ` Most watched: ${top}.`
  return `${t} 📺 via ${BRAND}`
}

export interface Card { title: string; line: string; where: string; poster?: string }

// Fetched afresh (TMDB serves CORS): the copy the page already shows was
// cached without it, and drawing that one would make the canvas unexportable.
async function loadImage(src: string): Promise<HTMLImageElement | undefined> {
  let url: string
  try {
    url = URL.createObjectURL(await (await fetch(src, { mode: 'cors', cache: 'no-store' })).blob())
  } catch { return undefined }
  return new Promise((ok) => {
    const img = new Image()
    img.onload = () => { ok(img); URL.revokeObjectURL(url) }
    img.onerror = () => { ok(undefined); URL.revokeObjectURL(url) }
    img.src = url
  })
}

/** Breaks text into at most max lines that fit width (the last one cut with …). */
function wrap(ctx: CanvasRenderingContext2D, text: string, width: number, max: number): string[] {
  const lines: string[] = []
  let cur = ''
  for (const w of text.split(/\s+/)) {
    const next = cur ? `${cur} ${w}` : w
    if (ctx.measureText(next).width <= width || !cur) cur = next
    else { lines.push(cur); cur = w }
  }
  if (cur) lines.push(cur)
  if (lines.length > max) {
    lines.length = max
    let last = lines[max - 1]
    while (last && ctx.measureText(last + '…').width > width) last = last.slice(0, -1)
    lines[max - 1] = last.trimEnd() + '…'
  }
  return lines
}

/** A 1080×1920 picture of what plays, the size of an Instagram story (or a reel cover). */
export async function storyCard(c: Card): Promise<Blob | null> {
  const W = 1080, H = 1920
  const cv = document.createElement('canvas')
  cv.width = W; cv.height = H
  const ctx = cv.getContext('2d')!
  await document.fonts?.ready
  const display = getComputedStyle(document.documentElement).getPropertyValue('--display').trim() || 'sans-serif'
  const body = getComputedStyle(document.documentElement).getPropertyValue('--font').trim() || 'sans-serif'
  const img = c.poster ? await loadImage(c.poster) : undefined

  ctx.fillStyle = '#120d16'
  ctx.fillRect(0, 0, W, H)
  if (img) { // the poster, blurred, as the background
    ctx.save()
    ctx.filter = 'blur(60px) brightness(0.45) saturate(1.2)'
    const s = Math.max(W / img.width, H / img.height) * 1.15
    ctx.drawImage(img, (W - img.width * s) / 2, (H - img.height * s) / 2, img.width * s, img.height * s)
    ctx.restore()
  }
  const g = ctx.createLinearGradient(0, H * 0.45, 0, H)
  g.addColorStop(0, 'rgba(18,13,22,0)')
  g.addColorStop(1, 'rgba(18,13,22,0.92)')
  ctx.fillStyle = g
  ctx.fillRect(0, 0, W, H)

  let y = 200
  ctx.textAlign = 'center'
  ctx.fillStyle = '#ff5a61'
  ctx.beginPath(); ctx.arc(W / 2 - 170, y - 13, 13, 0, Math.PI * 2); ctx.fill()
  ctx.fillStyle = '#ffffff'
  ctx.font = `700 40px ${body}`
  ctx.fillText('NOW WATCHING', W / 2 + 20, y)

  y += 70
  if (img) { // the poster, framed
    const pw = 600, ph = Math.min(900, (img.height / img.width) * pw), px = (W - pw) / 2
    ctx.save()
    ctx.shadowColor = 'rgba(0,0,0,0.6)'; ctx.shadowBlur = 60; ctx.shadowOffsetY = 20
    ctx.beginPath(); ctx.roundRect(px, y, pw, ph, 28); ctx.fillStyle = '#000'; ctx.fill()
    ctx.restore()
    ctx.save()
    ctx.beginPath(); ctx.roundRect(px, y, pw, ph, 28); ctx.clip()
    ctx.drawImage(img, px, y, pw, ph)
    ctx.restore()
    y += ph + 110
  } else {
    y += 380
  }

  ctx.fillStyle = '#ffffff'
  ctx.font = `700 84px ${display}`
  for (const l of wrap(ctx, c.title, W - 160, 3)) { ctx.fillText(l, W / 2, y); y += 96 }
  if (c.line) {
    ctx.fillStyle = '#e3d6ea'
    ctx.font = `500 46px ${body}`
    for (const l of wrap(ctx, c.line, W - 160, 2)) { ctx.fillText(l, W / 2, y); y += 60 }
  }
  y += 20
  ctx.fillStyle = '#2dd4bf'
  ctx.font = `600 44px ${body}`
  ctx.fillText(c.where, W / 2, y)

  ctx.fillStyle = 'rgba(255,255,255,0.7)'
  ctx.font = `700 38px ${display}`
  ctx.fillText(`📺 ${BRAND}`, W / 2, H - 120)
  return new Promise((ok) => cv.toBlob(ok, 'image/png'))
}
