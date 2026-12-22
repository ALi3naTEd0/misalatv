// The wide pictures and logos of titles (TMDB, through MiSalaTV), asked for
// once each while the page is open and a few at a time.
import { api, type Art } from './api'

const known = new Map<string, Promise<Art | undefined>>()
const waiting: (() => void)[] = []
let running = 0

async function turn<T>(fn: () => Promise<T>): Promise<T> {
  if (running >= 6) await new Promise<void>(r => waiting.push(r))
  running++
  try { return await fn() } finally { running--; waiting.shift()?.() }
}

export function artOf(kind: 'movie' | 'show', tmdb: number): Promise<Art | undefined> {
  const key = `${kind}:${tmdb}`
  let p = known.get(key)
  if (!p) {
    // one that failed is asked for again the next time it is on screen
    p = turn(() => api.art(kind, tmdb)).catch(() => { known.delete(key); return undefined })
    known.set(key, p)
  }
  return p
}

/** TMDB's picture at another size: w300, w780, w1280 or original. */
export const sized = (url: string, size: string) => url.replace(/\/t\/p\/[a-z0-9]+\//, `/t/p/${size}/`)
