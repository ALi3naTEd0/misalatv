// The daily copy of a history, for those who turn it on: sealed on their
// computer (Go: internal/cloud/seal.go) with a recovery code this site never
// gets, so nothing here can open one. Any computer of the same account can
// bring one back; only its owner's code opens it.
import { b64url, sha256 } from './b64'
import type { Env } from './index'

const MAX_BODY = 8_400_000 // base64: some 6 MB sealed
const PIECE = 1_000_000
const MAX_COMPUTERS = 5 // others with copies in one account, besides the one asking
// D1's free database stops at 500 MB, and the accounts live in it too: the
// copies stop well before
const MAX_ALL = 300_000_000 // base64 characters
// and one account's stop long before those of everyone: two free accounts
// full of big copies would leave no room for the rest
const MAX_MINE = 40_000_000
const WEEK = 7 * 86_400_000

const bad = (msg: string, status = 400) => Response.json({ error: msg }, { status })

interface Row { id: string; connector_id: string; size: number; created_at: number }

/** Which of a computer's copies stay (newest first): the last two, and one
 * about a week old, for what is noticed late. The oldest of this week stays
 * too: it is next week's. */
export function keep(rows: { id: string; created_at: number }[], now: number): Set<string> {
  const young = rows.filter(r => now - r.created_at < WEEK), old = rows.filter(r => now - r.created_at >= WEEK)
  return new Set([...rows.slice(0, 2), ...young.slice(-1), ...old.slice(0, 1)].map(r => r.id))
}

/** What a computer signs when it sends one: the action names the body's hash. */
export async function action(body: string): Promise<string> {
  return 'copy:' + b64url(await sha256(body))
}

/** The body, or undefined if it is not one or is too big. */
export async function read(req: Request): Promise<string | undefined> {
  if (Number(req.headers.get('Content-Length') ?? Infinity) > MAX_BODY) return undefined
  const s = await req.text()
  return s.length >= 80 && s.length <= MAX_BODY && s.length % 4 === 0 && /^[A-Za-z0-9+/]+={0,2}$/.test(s) ? s : undefined
}

export async function put(env: Env, user: string, connector: string, name: string, data: string): Promise<Response> {
  const now = Date.now()
  const [mine, all] = await env.DB.batch<Row & { n: number }>([
    env.DB.prepare('SELECT id, connector_id, size, created_at FROM copies WHERE user_id = ? ORDER BY created_at DESC, id').bind(user),
    env.DB.prepare('SELECT COALESCE(SUM(size), 0) AS n FROM copies'),
  ])
  const others = new Set(mine.results.map(r => r.connector_id).filter(c => c !== connector))
  if (others.size >= MAX_COMPUTERS) return bad(`Your account already keeps copies of ${MAX_COMPUTERS} computers: delete those of one you no longer use`, 409)
  if ((all.results[0]?.n ?? 0) * 4 / 3 + data.length > MAX_ALL) return bad('misala.tv has no room for more copies right now', 507)
  const id = crypto.randomUUID()
  const here = [{ id, created_at: now }, ...mine.results.filter(r => r.connector_id === connector)]
  const stay = keep(here, now)
  const gone = new Set(here.filter(r => !stay.has(r.id)).map(r => r.id))
  const left = mine.results.reduce((n, r) => gone.has(r.id) ? n : n + r.size, 0)
  if (left * 4 / 3 + data.length > MAX_MINE) return bad('The copies in your account take all its room: delete those of a computer you no longer use', 409)
  const size = data.length / 4 * 3 - (data.endsWith('==') ? 2 : data.endsWith('=') ? 1 : 0)
  const parts: D1PreparedStatement[] = []
  for (let n = 0; n * PIECE < data.length; n++) {
    parts.push(env.DB.prepare('INSERT INTO copy_parts(copy_id, n, data) VALUES (?,?,?)').bind(id, n, data.slice(n * PIECE, (n + 1) * PIECE)))
  }
  // all or nothing: the older ones go only once the new one is whole
  await env.DB.batch([
    env.DB.prepare('INSERT INTO copies(id, user_id, connector_id, name, size, created_at) VALUES (?,?,?,?,?,?)').bind(id, user, connector, name, size, now),
    ...parts,
    ...[...gone].map(old => env.DB.prepare('DELETE FROM copies WHERE id = ?').bind(old)),
  ])
  return Response.json({ ok: true, id })
}

export async function list(env: Env, user: string): Promise<Response> {
  const { results } = await env.DB.prepare('SELECT id, connector_id AS connector, name, size, created_at FROM copies WHERE user_id = ? ORDER BY created_at DESC, id')
    .bind(user).all()
  return Response.json({ copies: results })
}

export async function get(env: Env, user: string, id: string): Promise<Response> {
  const { results } = await env.DB.prepare('SELECT p.data FROM copy_parts p JOIN copies c ON c.id = p.copy_id WHERE c.id = ? AND c.user_id = ? ORDER BY p.n')
    .bind(id, user).all<{ data: string }>()
  if (!results.length) return bad('That copy is no longer there', 404)
  return Response.json({ data: results.map(r => r.data).join('') })
}

/** One of the account's, or (connector) all of that computer's. */
export async function remove(env: Env, user: string, id: string, connector?: string): Promise<Response> {
  if (id === 'all' && connector) await env.DB.prepare('DELETE FROM copies WHERE user_id = ? AND connector_id = ?').bind(user, connector).run()
  else await env.DB.prepare('DELETE FROM copies WHERE id = ? AND user_id = ?').bind(id, user).run()
  return Response.json({ ok: true })
}
