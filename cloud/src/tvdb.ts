import { client } from './limits'
// Episode lengths and names from TheTVDB for every MiSalaTV, with
// MiSalaTV's own key kept here as a secret: no key ships inside the app.
// Only those two are answered (the length in minutes or null, the name), and
// each answer is kept in D1 so a thousand homes watching one episode ask
// TheTVDB once. Nothing about the asker is kept.

export interface TVDBEnv {
  DB: D1Database
  TVDB_API_KEY?: string // secret
  TVDB_PIN?: string // secret, only for a subscriber key
  TVDB_LIMIT?: RateLimit
}

const API = 'https://api4.thetvdb.com/v4'
const MISSING_TTL = 12 * 3600 * 1000 // one not listed yet may be soon; a length found is kept

let token = ''
let tokenAt = 0

async function login(env: TVDBEnv): Promise<string> {
  if (token && Date.now() - tokenAt < 25 * 24 * 3600 * 1000) return token
  const body: Record<string, string> = { apikey: env.TVDB_API_KEY! }
  if (env.TVDB_PIN) body.pin = env.TVDB_PIN
  const res = await fetch(`${API}/login`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
  if (!res.ok) throw new Error(`login ${res.status}`)
  const out = await res.json<{ data?: { token?: string } }>()
  if (!out.data?.token) throw new Error('login: no token')
  token = out.data.token
  tokenAt = Date.now()
  return token
}

function int(v: string | null, max: number): number | undefined {
  if (!v || !/^\d{1,9}$/.test(v)) return undefined
  const n = Number(v)
  return n > 0 && n <= max ? n : undefined
}

/** GET /tvdb/runtime?series=485979&season=1&episode=1 → {"runtime": 42, "name": "…"} */
export async function tvdbRuntime(req: Request, env: TVDBEnv, url: URL): Promise<Response> {
  const series = int(url.searchParams.get('series'), 99_999_999)
  const season = int(url.searchParams.get('season'), 999)
  const episode = int(url.searchParams.get('episode'), 9_999)
  if (!series || !season || !episode) return Response.json({ error: 'series, season and episode are numbers' }, { status: 400 })
  if (!env.TVDB_API_KEY) return Response.json({ error: 'not set up' }, { status: 503 })

  const saved = await env.DB.prepare('SELECT runtime, name, checked_at FROM tvdb_runtimes WHERE series = ? AND season = ? AND episode = ?')
    .bind(series, season, episode).first<{ runtime: number | null; name: string | null; checked_at: number }>()
  if (saved && saved.name !== null && (saved.runtime || Date.now() - saved.checked_at < MISSING_TTL)) {
    return Response.json({ runtime: saved.runtime, name: saved.name })
  }

  // by client (an IPv6 /64 is one): a new address of the same block is not a new client
  if (env.TVDB_LIMIT && !(await env.TVDB_LIMIT.limit({ key: `tvdb:${client(req)}` })).success) {
    return Response.json({ error: 'too many' }, { status: 429, headers: { 'Retry-After': '60' } })
  }

  let runtime: number | null = null
  let name = ''
  try {
    const q = new URLSearchParams({ page: '0', season: String(season), episodeNumber: String(episode) })
    let res = await fetch(`${API}/series/${series}/episodes/default?${q}`, { headers: { Authorization: `Bearer ${await login(env)}` } })
    if (res.status === 401) {
      token = '' // expired early: log in once more
      res = await fetch(`${API}/series/${series}/episodes/default?${q}`, { headers: { Authorization: `Bearer ${await login(env)}` } })
    }
    if (res.ok) {
      const out = await res.json<{ data?: { episodes?: { seasonNumber: number; number: number; runtime?: number | null; name?: string | null }[] } }>()
      const e = out.data?.episodes?.find(e => e.seasonNumber === season && e.number === episode)
      if (e?.runtime && e.runtime > 0) runtime = e.runtime
      if (typeof e?.name === 'string') name = e.name.slice(0, 300)
    } else if (res.status !== 404) {
      return Response.json({ error: `TheTVDB ${res.status}` }, { status: 502 })
    }
  } catch (e) {
    return Response.json({ error: 'TheTVDB unreachable' }, { status: 502 })
  }
  await env.DB.prepare(`INSERT INTO tvdb_runtimes (series, season, episode, runtime, name, checked_at) VALUES (?, ?, ?, ?, ?, ?)
    ON CONFLICT (series, season, episode) DO UPDATE SET runtime = excluded.runtime, name = excluded.name, checked_at = excluded.checked_at`)
    .bind(series, season, episode, runtime, name, Date.now()).run()
  return Response.json({ runtime, name })
}
