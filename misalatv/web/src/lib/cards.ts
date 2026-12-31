// The pictures MiSalaTV shares, drawn here in the browser: your living room
// in the dark, the TV on, and the light of what plays on the wall. Nothing is
// uploaded; the artwork comes from TMDB.
import { CLOTH, LIT, SCREEN, SOFA, TILE } from './mark.svelte'
import { MARKS } from './logos'
import { serviceColor } from './colors'
import type { Badge } from './quality'

export type Shape = 'story' | 'post' | 'wide'
export const SIZES: Record<Shape, [number, number]> = { story: [1080, 1920], post: [1080, 1350], wide: [1600, 900] }

/** What plays, for its picture. */
export interface NowCard {
  title: string
  line: string            // "S1 · E7 · The Letter", "2026 · Documentary"
  service: string; slug?: string
  marks: Badge[]          // 4K, UHD, HDR, HEVC, Dolby Digital+ 5.1
  frac?: number           // how far it is, 0–1
  left?: string           // "38 min left"
  paused?: boolean
  tv: boolean             // on a TV, not on a phone or in a browser
  poster?: string; backdrop?: string; logo?: string
  plain?: string          // a poster with no words on it
}

/** A year, for its picture. */
export interface YearCard {
  year: number; hours: string; since?: string
  stats: { n: string; what: string }[]
  top: { title: string; note: string; poster?: string; backdrop?: string }[]
  services: { key: string; name: string; hours: number }[]
}

type Ctx = CanvasRenderingContext2D
type Img = HTMLImageElement | HTMLCanvasElement
interface Box { x: number; y: number; w: number; h: number }

const INK = '#f2f1ee', SOFT = '#c9cdd4', GREY = '#9aa0aa', ACCENT = '#2dd4bf', ROOM = '#08090c'
let display = 'sans-serif', body = 'sans-serif'

async function fonts() {
  const css = getComputedStyle(document.documentElement)
  display = css.getPropertyValue('--display').trim() || display
  body = css.getPropertyValue('--font').trim() || body
  // a canvas does not wait for a font the page has not used yet
  await Promise.all([document.fonts?.load(`700 80px ${display}`), document.fonts?.load(`600 40px ${body}`)]).catch(() => {})
}

// Fetched afresh (TMDB serves CORS): the copy the page already shows was
// cached without it, and drawing that one would make the canvas unexportable.
const kept = new Map<string, Promise<HTMLImageElement | undefined>>()
function load(src?: string): Promise<HTMLImageElement | undefined> {
  if (!src) return Promise.resolve(undefined)
  let p = kept.get(src)
  if (!p) {
    p = (async () => {
      try {
        const r = await fetch(src, { mode: 'cors', cache: 'no-store' })
        if (!r.ok) return undefined
        return await picture(await r.blob())
      } catch { return undefined }
    })()
    kept.set(src, p)
    p.then((i) => { if (!i) kept.delete(src) }) // try again next time
  }
  return p
}

function picture(b: Blob): Promise<HTMLImageElement | undefined> {
  const url = URL.createObjectURL(b)
  return new Promise((ok) => {
    const img = new Image()
    img.onload = () => { ok(img.width && img.height ? img : undefined); URL.revokeObjectURL(url) }
    img.onerror = () => { ok(undefined); URL.revokeObjectURL(url) }
    img.src = url
  })
}

/** TMDB has each picture in several sizes: the page's is small for this. */
const big = (u?: string) => u?.replace(/\/t\/p\/w(185|342|500)\//, '/t/p/w780/')

const canvas = (w: number, h: number): [HTMLCanvasElement, Ctx] => {
  const c = document.createElement('canvas')
  c.width = Math.max(1, Math.round(w)); c.height = Math.max(1, Math.round(h))
  const x = c.getContext('2d')!
  x.imageSmoothingQuality = 'high'
  return [c, x]
}

/** Draws img filling box, cut at the sides (or a little above the middle). */
function cover(ctx: Ctx, img: Img, b: Box, up = 0.5) {
  const s = Math.max(b.w / img.width, b.h / img.height), w = b.w / s, h = b.h / s
  ctx.drawImage(img, (img.width - w) / 2, (img.height - h) * up, w, h, b.x, b.y, b.w, b.h)
}

/** img very out of focus. By shrinking it: Safari's canvas has no blur. */
function soft(img: Img, w: number, h: number, vivid = 1): HTMLCanvasElement {
  let src: Img = img
  for (const n of [64, 20]) {
    const [c, x] = canvas(n, Math.max(6, Math.round((n * h) / w)))
    cover(x, src, { x: 0, y: 0, w: c.width, h: c.height })
    if (n === 20 && vivid !== 1) { // light is more colourful than the picture that gives it
      const d = x.getImageData(0, 0, c.width, c.height), p = d.data
      for (let i = 0; i < p.length; i += 4) {
        const l = 0.3 * p[i] + 0.59 * p[i + 1] + 0.11 * p[i + 2]
        for (let j = 0; j < 3; j++) p[i + j] = l + (p[i + j] - l) * vivid
      }
      x.putImageData(d, 0, 0)
    }
    src = c
  }
  for (const n of [60, 200, 600]) { // back up in steps, or it shows squares
    const [c, x] = canvas(n, (n * h) / w)
    x.drawImage(src, 0, 0, c.width, c.height)
    src = c
  }
  return src as HTMLCanvasElement
}

function rr(ctx: Ctx, b: Box, r: number) { ctx.beginPath(); ctx.roundRect(b.x, b.y, b.w, b.h, r) }

/** Breaks text into at most max lines that fit width (the last one cut with …). */
function wrap(ctx: Ctx, text: string, width: number, max: number): string[] {
  const lines: string[] = []
  let cur = ''
  for (const w of text.split(/\s+/)) {
    const next = cur ? `${cur} ${w}` : w
    if (ctx.measureText(next).width <= width || !cur) cur = next
    else { lines.push(cur); cur = w }
  }
  if (cur) lines.push(cur)
  const cut = lines.length > max
  if (cut) lines.length = max
  const last = lines.length - 1
  if (last >= 0 && (cut || ctx.measureText(lines[last]).width > width)) {
    let t = lines[last]
    while (t && ctx.measureText(t + '…').width > width) t = t.slice(0, -1)
    lines[last] = t.trimEnd() + '…'
  }
  return lines
}

/** The room: dark, with the light of the screen on the wall around the TV. */
function room(ctx: Ctx, W: number, H: number, tv: Box, art?: Img) {
  ctx.fillStyle = ROOM
  ctx.fillRect(0, 0, W, H)
  if (art) {
    const light = soft(art, 16, 9, 1.9)
    const gw = tv.w * 2.3, gh = tv.h * 3.1
    const [c, x] = canvas(gw / 2, gh / 2)
    x.drawImage(light, 0, 0, c.width, c.height)
    x.globalCompositeOperation = 'destination-in' // fades out in every direction
    x.setTransform(1, 0, 0, c.height / c.width, 0, 0)
    const g = x.createRadialGradient(c.width / 2, c.width / 2, 0, c.width / 2, c.width / 2, c.width / 2)
    for (let t = 0; t <= 16; t++) g.addColorStop(t / 16, `rgba(0,0,0,${(Math.cos((t / 16) * Math.PI) / 2 + 0.5) ** 1.35})`)
    x.fillStyle = g
    x.fillRect(0, 0, c.width, c.width)
    ctx.save()
    ctx.globalAlpha = 0.85
    const gx = tv.x + tv.w / 2 - gw / 2, gy = tv.y + tv.h / 2 - gh / 2
    ctx.drawImage(c, gx, gy, gw, gh)
    ctx.globalCompositeOperation = 'screen'; ctx.globalAlpha = 0.3
    ctx.drawImage(c, gx, gy, gw, gh)
    ctx.restore()
  }
  // fine grain, or the soft light shows bands once Instagram compresses it
  const [n, nx] = canvas(160, 160)
  const d = nx.createImageData(160, 160)
  let seed = 7
  for (let i = 0; i < d.data.length; i += 4) {
    seed = (seed * 16807) % 2147483647
    d.data[i] = d.data[i + 1] = d.data[i + 2] = seed % 256
    d.data[i + 3] = 9
  }
  nx.putImageData(d, 0, 0)
  ctx.fillStyle = ctx.createPattern(n, 'repeat')!
  ctx.fillRect(0, 0, W, H)
}

/** The TV, with paint drawing its screen, and its reflection below. */
function tvSet(ctx: Ctx, tv: Box, paint: (ctx: Ctx, b: Box) => void) {
  const k = tv.w / 940, edge = 7 * k
  const [c, x] = canvas(tv.w, tv.h)
  const screen = { x: edge, y: edge, w: tv.w - edge * 2, h: tv.h - edge * 2 }
  x.fillStyle = '#050507'; rr(x, { x: 0, y: 0, w: tv.w, h: tv.h }, 16 * k); x.fill()
  x.save(); rr(x, screen, 10 * k); x.clip(); paint(x, screen); x.restore()

  ctx.save() // the reflection on the furniture
  const rh = tv.h * 0.2, gap = 20 * k
  const [r, rx] = canvas(tv.w, rh)
  rx.translate(0, tv.h); rx.scale(1, -1); rx.drawImage(c, 0, 0); rx.setTransform(1, 0, 0, 1, 0, 0)
  rx.globalCompositeOperation = 'destination-in'
  const g = rx.createLinearGradient(0, 0, 0, rh)
  g.addColorStop(0, 'rgba(0,0,0,0.34)'); g.addColorStop(1, 'rgba(0,0,0,0)')
  rx.fillStyle = g; rx.fillRect(0, 0, tv.w, rh)
  ctx.drawImage(r, tv.x, tv.y + tv.h + gap)
  ctx.restore()

  ctx.save()
  ctx.shadowColor = 'rgba(0,0,0,0.75)'; ctx.shadowBlur = 70 * k; ctx.shadowOffsetY = 26 * k
  ctx.fillStyle = '#050507'; rr(ctx, tv, 16 * k); ctx.fill()
  ctx.restore()
  ctx.drawImage(c, tv.x, tv.y)
  ctx.strokeStyle = 'rgba(255,255,255,0.14)'; ctx.lineWidth = 1.5 * k; rr(ctx, tv, 16 * k); ctx.stroke()
  ctx.fillStyle = '#16181d' // the feet
  for (const fx of [0.2, 0.8]) { rr(ctx, { x: tv.x + tv.w * fx - 34 * k, y: tv.y + tv.h, w: 68 * k, h: gap * 0.62 }, 4 * k); ctx.fill() }
}

/** A service's mark on its tile. */
function mark(ctx: Ctx, slug: string | undefined, name: string, b: Box) {
  const m = slug ? MARKS[slug] : undefined
  ctx.save()
  ctx.fillStyle = m?.tile ?? '#2a2d35'
  rr(ctx, b, b.w * 0.28); ctx.fill()
  ctx.strokeStyle = 'rgba(255,255,255,0.12)'; ctx.lineWidth = 1.5; ctx.stroke()
  if (m) {
    const [vx, vy, vw, vh] = (m.vb ?? '0 0 24 24').split(' ').map(Number)
    const iw = b.w * m.k, s = iw / vw
    ctx.translate(b.x + (b.w - iw) / 2, b.y + (b.h - vh * s) / 2)
    ctx.scale(s, s); ctx.translate(-vx, -vy)
    ctx.fillStyle = m.fill; ctx.fill(new Path2D(m.d))
  } else {
    ctx.fillStyle = SOFT; ctx.textAlign = 'center'; ctx.textBaseline = 'middle'
    ctx.font = `800 ${b.w * 0.42}px ${body}`
    ctx.fillText(name.slice(0, 1).toUpperCase(), b.x + b.w / 2, b.y + b.h * 0.53)
  }
  ctx.restore()
}

/** MiSalaTV's mark on its tile (favicon.svg). */
function ownMark(ctx: Ctx, x: number, y: number, size: number) {
  ctx.save()
  ctx.translate(x, y); ctx.scale(size / 64, size / 64)
  ctx.fillStyle = TILE; rr(ctx, { x: 0, y: 0, w: 64, h: 64 }, 16); ctx.fill()
  ctx.translate(7, 7); ctx.scale(50 / 64, 50 / 64)
  ctx.fillStyle = LIT; rr(ctx, SCREEN, SCREEN.r); ctx.fill()
  ctx.fillStyle = CLOTH; ctx.fill(new Path2D(SOFA))
  ctx.restore()
}

// the name as the logo writes it: misala, then .tv in green
const NAME = 'misala', TLD = '.tv'

type Align = 'center' | 'left'

/** Who made it, and the line that says what it is for. x is the middle, or the left edge. */
function sign(ctx: Ctx, x: number, y: number, k: number, align: Align, line: string) {
  const size = 52 * k
  ctx.save()
  ctx.textBaseline = 'alphabetic'; ctx.textAlign = 'left'
  ctx.font = `700 ${40 * k}px ${display}`
  const w = size + 16 * k + ctx.measureText(NAME + TLD).width
  const left = align === 'center' ? x - w / 2 : x
  ownMark(ctx, left, y, size)
  ctx.fillStyle = INK
  const at = left + size + 16 * k
  ctx.fillText(NAME, at, y + size * 0.77)
  const wide = ctx.measureText(NAME + TLD).width - ctx.measureText(TLD).width
  ctx.fillStyle = LIT
  ctx.fillText(TLD, at + wide, y + size * 0.77)
  ctx.textAlign = align
  ctx.font = `500 ${31 * k}px ${body}`
  ctx.fillStyle = SOFT
  ctx.fillText(line, x, y + size + 48 * k)
  ctx.restore()
}

/** The service, then the picture and the sound as quiet marks (QualityChips). Returns the height. */
function markRow(ctx: Ctx, c: NowCard, x: number, y: number, width: number, k: number, align: Align): number {
  const h = 48 * k, gap = 10 * k
  const face = (i: number) => `600 ${(i === 0 ? 32 : 23) * k}px ${body}`
  ctx.save()
  ctx.textBaseline = 'middle'; ctx.textAlign = 'left'
  const all = [{ text: c.service, what: '' }, ...c.marks].map((b, i) => {
    ctx.font = face(i)
    const t = ctx.measureText(b.text).width
    return { ...b, i, w: i === 0 ? h + 14 * k + t + 14 * k : t + 26 * k }
  })
  const len = (r: typeof all) => r.reduce((n, a) => n + a.w, 0) + gap * Math.max(0, r.length - 1)
  // one line, or the service on its own and the marks below
  const rows = len(all) <= width ? [all] : [[all[0]], ...split(all.slice(1), width, len)]
  rows.forEach((r, n) => {
    let cx = align === 'center' ? x - len(r) / 2 : x
    const cy = y + n * (h + gap * 1.4)
    for (const a of r) {
      ctx.font = face(a.i)
      if (a.i === 0) {
        mark(ctx, c.slug, c.service, { x: cx, y: cy, w: h, h })
        ctx.fillStyle = INK
        ctx.fillText(a.text, cx + h + 14 * k, cy + h / 2 + 1.5 * k)
      } else {
        const b = { x: cx, y: cy + 3 * k, w: a.w, h: h - 6 * k }
        rr(ctx, b, 9 * k)
        ctx.fillStyle = 'rgba(255,255,255,0.08)'; ctx.fill()
        ctx.strokeStyle = 'rgba(255,255,255,0.28)'; ctx.lineWidth = 2 * k; ctx.stroke()
        ctx.fillStyle = INK
        ctx.fillText(a.text, cx + 13 * k, cy + h / 2 + 1 * k)
      }
      cx += a.w + gap
    }
  })
  ctx.restore()
  return rows.length * h + (rows.length - 1) * gap * 1.4
}

/** Splits into the lines that fit width. */
function split<T>(all: T[], width: number, len: (r: T[]) => number): T[][] {
  const out: T[][] = []
  for (const a of all) {
    const r = out[out.length - 1]
    if (r && len([...r, a]) <= width) r.push(a); else out.push([a])
  }
  return out
}

const png = (cv: HTMLCanvasElement) => new Promise<Blob | null>((ok) => cv.toBlob(ok, 'image/png'))

/** ● ON MY TV RIGHT NOW. x is the middle, or the left edge. */
function onAir(ctx: Ctx, c: NowCard, x: number, y: number, k: number, align: Align) {
  const where = c.tv ? 'ON MY TV' : 'ON MY SCREEN', t = c.paused ? `PAUSED ${where}` : `${where} RIGHT NOW`
  ctx.save()
  ctx.font = `700 ${25 * k}px ${body}`
  ctx.textBaseline = 'middle'; ctx.textAlign = 'left'
  if ('letterSpacing' in ctx) (ctx as unknown as { letterSpacing: string }).letterSpacing = `${4 * k}px`
  const w = ctx.measureText(t).width + 30 * k, left = align === 'center' ? x - w / 2 : x
  ctx.fillStyle = c.paused ? '#fbbf24' : '#ff5a61'
  ctx.beginPath(); ctx.arc(left + 8 * k, y, 8 * k, 0, 7); ctx.fill()
  ctx.fillStyle = INK; ctx.fillText(t, left + 30 * k, y + 1)
  ctx.restore()
}

/**
 * What you are watching, upright: its poster. One with no words fills the
 * picture and the title goes over it as drawn; one that already says its
 * title is shown whole, in its own light, with the facts below.
 */
async function tall(c: NowCard, shape: Shape, poster: Img, bare: boolean, logo?: HTMLImageElement): Promise<Blob | null> {
  const [W, H] = SIZES[shape], story = shape === 'story', X = W / 2, width = W - 150
  const [cv, ctx] = canvas(W, H)
  const signY = story ? 1590 : H - 142

  // everything under the picture, from y down; returns where it ends
  const words = (x: Ctx, y: number): number => {
    x.textAlign = 'center'; x.textBaseline = 'alphabetic'
    if (bare && logo) {
      const s = Math.min(760 / logo.width, (story ? 250 : 190) / logo.height), w = logo.width * s, h = logo.height * s
      x.save(); x.shadowColor = 'rgba(0,0,0,0.6)'; x.shadowBlur = 24
      x.drawImage(readable(logo, w, h), X - w / 2, y, w, h); x.restore()
      y += h + 36
    } else if (bare) {
      const size = story ? 88 : 72
      x.font = `700 ${size}px ${display}`; x.fillStyle = INK
      for (const l of wrap(x, c.title, width, story ? 3 : 2)) { x.fillText(l, X, y + size * 0.82); y += size * 1.06 }
      y += 28
    }
    if (c.line) {
      x.font = `500 37px ${body}`; x.fillStyle = INK
      for (const l of wrap(x, c.line, width, story && bare ? 2 : 1)) { x.fillText(l, X, y + 32); y += 48 }
      y += 22
    }
    y += markRow(x, c, X, y, width, 1, 'center')
    if (c.frac !== undefined) { // how far it is, as the player shows it
      const f = Math.min(1, Math.max(0, c.frac)), b = { x: X - 260, y: y + 36, w: 520, h: 7 }, done = Math.max(7, b.w * f)
      x.fillStyle = 'rgba(255,255,255,0.32)'; rr(x, b, 4); x.fill()
      x.fillStyle = ACCENT; rr(x, { ...b, w: done }, 4); x.fill()
      x.beginPath(); x.arc(b.x + done, b.y + 3.5, 10, 0, 7); x.fill()
      x.font = `500 28px ${body}`; x.fillStyle = SOFT; x.textAlign = 'center'; x.textBaseline = 'alphabetic'
      x.fillText([`${Math.round(f * 100)}% in`, c.left].filter(Boolean).join('  ·  '), X, b.y + 52)
      y = b.y + 58
    }
    return y
  }
  const need = words(canvas(8, 8)[1], 0), top = signY - (story ? 64 : 44) - need

  if (bare) {
    ctx.fillStyle = ROOM; ctx.fillRect(0, 0, W, H)
    const ph = Math.min(H, W * 1.5)
    cover(ctx, poster, { x: 0, y: 0, w: W, h: ph })
    // into the dark where the words are (all dark before the poster ends), and a little at the top for the label
    const from = Math.max(0, top - 420), mid = top + 160, end = Math.min(ph, signY - 20)
    const g = ctx.createLinearGradient(0, from, 0, end), at = (y: number) => Math.min(1, (y - from) / (end - from))
    for (let t = 0; t <= 8; t++) g.addColorStop(at(from + (mid - from) * (t / 8)), `rgba(8,9,12,${(0.5 - Math.cos((t / 8) * Math.PI) / 2) * 0.93})`)
    g.addColorStop(1, 'rgba(8,9,12,1)')
    ctx.fillStyle = g; ctx.fillRect(0, from, W, H - from)
    const up = ctx.createLinearGradient(0, 0, 0, story ? 460 : 220)
    up.addColorStop(0, 'rgba(8,9,12,0.72)'); up.addColorStop(1, 'rgba(8,9,12,0)')
    ctx.fillStyle = up; ctx.fillRect(0, 0, W, story ? 460 : 220)
  } else {
    const y = story ? 320 : 120, h = Math.min(top - y - 56, story ? 1080 : 760), w = (poster.width / poster.height) * h
    const b = { x: X - w / 2, y, w, h }
    room(ctx, W, H, { x: 40, y: y + h * 0.18, w: W - 80, h: h * 0.64 }, poster)
    ctx.save()
    ctx.shadowColor = 'rgba(0,0,0,0.75)'; ctx.shadowBlur = 70; ctx.shadowOffsetY = 26
    ctx.fillStyle = ROOM; rr(ctx, b, 22); ctx.fill()
    ctx.restore()
    ctx.save(); rr(ctx, b, 22); ctx.clip(); ctx.drawImage(poster, b.x, b.y, b.w, b.h); ctx.restore()
    ctx.strokeStyle = 'rgba(255,255,255,0.14)'; ctx.lineWidth = 1.5; rr(ctx, b, 22); ctx.stroke()
  }
  onAir(ctx, c, X, story ? 268 : 70, 1, 'center')
  words(ctx, top)
  sign(ctx, X, signY, 1, 'center', 'I press play. It keeps the diary.')
  return png(cv)
}

/** What you are watching, on your TV in the dark; upright, by its poster. */
export async function nowCard(c: NowCard, shape: Shape): Promise<Blob | null> {
  const [W, H] = SIZES[shape]
  await fonts()
  const [poster, plain, backdrop, logo] = await Promise.all([load(big(c.poster)), shape === 'wide' ? undefined : load(c.plain), load(c.backdrop), load(c.logo)])
  if (shape !== 'wide' && (plain ?? poster)) return tall(c, shape, plain ?? poster!, !!plain, logo)
  const art = backdrop ?? poster
  const [cv, ctx] = canvas(W, H)
  const wide = shape === 'wide', align: Align = wide ? 'left' : 'center'
  const k = wide ? 0.94 : 1
  const tv: Box = wide ? { x: 70, y: 190, w: 820, h: 461 }
    : shape === 'story' ? { x: 70, y: 340, w: 940, h: 529 } : { x: 110, y: 140, w: 860, h: 484 }
  room(ctx, W, H, tv, art)

  tvSet(ctx, tv, (x, b) => {
    if (backdrop) cover(x, backdrop, b, 0.35)
    else if (poster) { // only a poster: whole, on its own light
      x.drawImage(soft(poster, 16, 9), b.x, b.y, b.w, b.h)
      x.fillStyle = 'rgba(0,0,0,0.35)'; x.fillRect(b.x, b.y, b.w, b.h)
      const ph = b.h, pw = (poster.width / poster.height) * ph
      x.drawImage(poster, b.x + (b.w - pw) / 2, b.y, pw, ph)
    } else {
      const g = x.createLinearGradient(b.x, b.y, b.x + b.w, b.y + b.h)
      g.addColorStop(0, '#123c3a'); g.addColorStop(1, '#0d1016')
      x.fillStyle = g; x.fillRect(b.x, b.y, b.w, b.h)
      ownMark(x, b.x + b.w / 2 - 60, b.y + b.h / 2 - 60, 120)
    }
    if (c.frac !== undefined) { // how far it is, as the player shows it
      const f = Math.min(1, Math.max(0, c.frac)), m = b.w * 0.045, y = b.y + b.h - m - 6
      const g = x.createLinearGradient(0, b.y + b.h * 0.7, 0, b.y + b.h)
      g.addColorStop(0, 'rgba(0,0,0,0)'); g.addColorStop(1, 'rgba(0,0,0,0.7)')
      x.fillStyle = g; x.fillRect(b.x, b.y + b.h * 0.7, b.w, b.h * 0.3)
      x.fillStyle = 'rgba(255,255,255,0.32)'; rr(x, { x: b.x + m, y, w: b.w - m * 2, h: 7 }, 4); x.fill()
      const done = Math.max(7, (b.w - m * 2) * f)
      x.fillStyle = ACCENT; rr(x, { x: b.x + m, y, w: done, h: 7 }, 4); x.fill()
      x.beginPath(); x.arc(b.x + m + done, y + 3.5, 10, 0, 7); x.fill()
    }
  })

  // the words: measured first, so the block sits in the middle of its room
  const X = wide ? 960 : W / 2, width = wide ? W - 960 - 70 : W - 150
  const size = (wide ? 62 : shape === 'story' ? 88 : 72)
  let lw = 0, lh = 0, lines: string[] = []
  if (logo) {
    const s = Math.min((wide ? width : 720) / logo.width, (shape === 'story' ? 230 : wide ? 170 : 160) / logo.height)
    lw = logo.width * s; lh = logo.height * s
  } else {
    ctx.font = `700 ${size}px ${display}`
    lines = wrap(ctx, c.title, width, shape === 'story' ? 3 : 2)
    lh = lines.length * size * 1.06
  }
  const label = (y: number) => onAir(ctx, c, X, y, k, align)
  let y: number
  if (wide) {
    y = 200; label(y); y += 52
  } else {
    label(shape === 'story' ? 268 : 78)
    y = tv.y + tv.h + (shape === 'story' ? 150 : 104)
  }
  if (logo) {
    ctx.save(); ctx.shadowColor = 'rgba(0,0,0,0.6)'; ctx.shadowBlur = 24
    ctx.drawImage(readable(logo, lw, lh), align === 'center' ? X - lw / 2 : X, y, lw, lh); ctx.restore()
  } else {
    ctx.fillStyle = INK; ctx.textAlign = align; ctx.textBaseline = 'alphabetic'; ctx.font = `700 ${size}px ${display}`
    lines.forEach((l, i) => ctx.fillText(l, X, y + size * 0.82 + i * size * 1.06))
  }
  y += lh + 34 * k
  ctx.textAlign = align; ctx.textBaseline = 'alphabetic'
  if (c.line) {
    ctx.font = `500 ${37 * k}px ${body}`; ctx.fillStyle = INK
    for (const l of wrap(ctx, c.line, width, wide ? 2 : shape === 'story' ? 2 : 1)) { ctx.fillText(l, X, y + 32 * k); y += 48 * k }
    y += 22 * k
  }
  y += markRow(ctx, c, X, y, width, k, align)
  if (c.frac !== undefined) {
    ctx.textAlign = align; ctx.textBaseline = 'alphabetic'
    ctx.font = `500 ${30 * k}px ${body}`; ctx.fillStyle = GREY
    ctx.fillText([`${Math.round(Math.min(1, c.frac) * 100)}% in`, c.left].filter(Boolean).join('  ·  '), X, y + 58 * k)
  }
  const by = shape === 'story' ? 1590 : shape === 'post' ? H - 148 : H - 160
  sign(ctx, X, by, wide ? 0.86 : 1, align, 'I press play. It keeps the diary.')
  return png(cv)
}

/** A title's logo that is nearly black would be lost in the dark: turned white. */
function readable(logo: HTMLImageElement, w: number, h: number): HTMLCanvasElement {
  const [c, x] = canvas(w, h)
  x.drawImage(logo, 0, 0, c.width, c.height)
  const d = x.getImageData(0, 0, c.width, c.height).data
  let sum = 0, n = 0
  for (let i = 0; i < d.length; i += 16) {
    if (d[i + 3] < 128) continue
    sum += 0.21 * d[i] + 0.72 * d[i + 1] + 0.07 * d[i + 2]; n++
  }
  if (n && sum / n < 60) {
    x.globalCompositeOperation = 'source-in'
    x.fillStyle = INK; x.fillRect(0, 0, c.width, c.height)
  }
  return c
}

/** Your year: the hours on the TV, over the wall of what you watched. */
export async function yearCard(c: YearCard, shape: Shape): Promise<Blob | null> {
  const [W, H] = SIZES[shape]
  await fonts()
  const favourites = c.top.slice(0, 3)
  const [posters, scenes] = await Promise.all([Promise.all(favourites.map((t) => load(big(t.poster)))), Promise.all(favourites.map((t) => load(t.backdrop)))])
  const have = scenes.map((b, i) => b ?? posters[i]).filter((p): p is HTMLImageElement => !!p)
  const [cv, ctx] = canvas(W, H)
  const wide = shape === 'wide', align: Align = wide ? 'left' : 'center'
  const tv: Box = wide ? { x: 70, y: 190, w: 820, h: 461 }
    : shape === 'story' ? { x: 70, y: 310, w: 940, h: 529 } : { x: 140, y: 130, w: 800, h: 450 }

  // the screen: a scene of each favourite, cut on the slant, and the hours over them
  const [wall, wx] = canvas(960, 540)
  wx.fillStyle = '#0d1016'; wx.fillRect(0, 0, 960, 540)
  const n = have.length, pw = 960 / Math.max(1, n), lean = n > 1 ? 70 : 0
  have.forEach((img, i) => {
    const l = i ? i * pw + 3 : -lean, r = i < n - 1 ? (i + 1) * pw - 3 : 960 + lean
    wx.save()
    wx.beginPath(); wx.moveTo(l + lean, 0); wx.lineTo(r + lean, 0); wx.lineTo(r - lean, 540); wx.lineTo(l - lean, 540); wx.clip()
    cover(wx, img, { x: i * pw - lean, y: 0, w: pw + lean * 2, h: 540 }, 0.3)
    wx.restore()
  })
  room(ctx, W, H, tv, wall)
  tvSet(ctx, tv, (x, b) => {
    x.drawImage(wall, b.x, b.y, b.w, b.h)
    const g = x.createRadialGradient(b.x + b.w / 2, b.y + b.h / 2, b.h * 0.1, b.x + b.w / 2, b.y + b.h / 2, b.w * 0.62)
    g.addColorStop(0, 'rgba(6,7,10,0.78)'); g.addColorStop(1, 'rgba(6,7,10,0.22)')
    x.fillStyle = g; x.fillRect(b.x, b.y, b.w, b.h)
    x.textAlign = 'center'; x.textBaseline = 'alphabetic'
    x.fillStyle = INK; x.font = `700 ${b.h * 0.44}px ${display}`
    x.fillText(c.hours, b.x + b.w / 2, b.y + b.h * 0.6)
    x.fillStyle = ACCENT; x.font = `600 ${b.h * 0.075}px ${body}`
    x.fillText('hours in front of this', b.x + b.w / 2, b.y + b.h * 0.76)
  })

  const X = wide ? 960 : W / 2, width = wide ? W - 960 - 70 : W - 150
  const heading = (y: number, size: number) => {
    ctx.textAlign = align; ctx.textBaseline = 'alphabetic'
    ctx.fillStyle = INK; ctx.font = `700 ${size}px ${display}`
    ctx.fillText(`My ${c.year} on TV`, X, y)
    if (c.since) { ctx.fillStyle = GREY; ctx.font = `500 ${size * 0.42}px ${body}`; ctx.fillText(`since ${c.since}`, X, y + size * 0.62) }
  }
  let y: number
  if (wide) { heading(215, 58); y = c.since ? 300 : 270 }
  else if (shape === 'story') { heading(c.since ? 226 : 252, 68); y = tv.y + tv.h + 128 }
  else { heading(c.since ? 66 : 88, 56); y = tv.y + tv.h + 100 }

  // movies, episodes, days
  const k = wide ? 0.78 : shape === 'post' ? 0.9 : 1
  const col = width / c.stats.length
  c.stats.forEach((s, i) => {
    const cx = wide ? X + i * col : W / 2 - width / 2 + col * (i + 0.5)
    ctx.textAlign = align
    ctx.fillStyle = INK; ctx.font = `700 ${72 * k}px ${display}`; ctx.fillText(s.n, cx, y + 56 * k)
    ctx.fillStyle = GREY; ctx.font = `500 ${28 * k}px ${body}`; ctx.fillText(s.what, cx, y + 98 * k)
  })
  y += 98 * k + 46 * k

  // the favourites
  const show = favourites.slice(0, wide ? 2 : 3), rowH = shape === 'story' ? 108 : 92
  const rx = wide ? X : 130, rw = wide ? width : W - 260
  show.forEach((t, i) => {
    const b = { x: rx, y: y + i * rowH, w: rowH * 0.58, h: rowH * 0.87 }
    const p = posters[i]
    ctx.save(); rr(ctx, b, 8); ctx.clip()
    if (p) cover(ctx, p, b); else { ctx.fillStyle = '#23262e'; ctx.fillRect(b.x, b.y, b.w, b.h) }
    ctx.restore()
    ctx.textAlign = 'left'
    ctx.fillStyle = INK; ctx.font = `700 ${wide ? 30 : 35}px ${display}`
    ctx.fillText(wrap(ctx, t.title, rw - b.w - 26, 1)[0] ?? '', b.x + b.w + 26, b.y + b.h * 0.46)
    ctx.fillStyle = GREY; ctx.font = `500 ${wide ? 23 : 27}px ${body}`
    ctx.fillText(t.note, b.x + b.w + 26, b.y + b.h * 0.86)
  })
  y += show.length * rowH + 20

  // where: one bar, a colour for each service
  const sum = c.services.reduce((n, s) => n + s.hours, 0)
  if (sum > 0) {
    ctx.save(); rr(ctx, { x: rx, y, w: rw, h: 16 }, 8); ctx.clip()
    let sx = rx
    for (const s of c.services) { const w = (s.hours / sum) * rw; ctx.fillStyle = serviceColor(s.key); ctx.fillRect(sx, y, Math.max(0, w - 3), 16); sx += w }
    ctx.restore()
    if (shape === 'story') {
      let mx = rx
      ctx.textAlign = 'left'; ctx.textBaseline = 'middle'; ctx.font = `500 27px ${body}`
      for (const s of c.services.slice(0, 4)) {
        const w = 40 + 12 + ctx.measureText(s.name).width + 30
        if (mx + w - 30 > rx + rw) break
        mark(ctx, s.key, s.name, { x: mx, y: y + 38, w: 40, h: 40 })
        ctx.fillStyle = SOFT; ctx.fillText(s.name, mx + 52, y + 59)
        mx += w
      }
    }
  }
  const by = shape === 'story' ? 1600 : shape === 'post' ? H - 142 : H - 150
  sign(ctx, X, by, wide ? 0.82 : 1, align, 'I never wrote any of it down.')
  return png(cv)
}
