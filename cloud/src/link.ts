// Linking a home's MiSalaTV (the connector) to an account, like a TV: the
// connector asks for a code and shows it in its Settings, you type it here
// signed in, and the connector learns it was linked by polling with a
// secret only it knows. From then on it proves who it is by signing with
// its own Ed25519 key, which never leaves the computer.
import { RELAY_STATE } from './relay'
import { b64url, fromB64url, random, sha256 } from './b64'
import { currentUser } from './auth'
import { allow, tooMany } from './limits'
import { makePass } from './pass'
import type { Env } from './index'
import * as copies from './copies'
import { action as pushAction, bind as bindPush, parse as parsePush, send as sendPush, unbind as unbindPush } from './push'

const CODE_MINUTES = 10
const SIGNED_SKEW_MS = 5 * 60_000
// no 0/O, 1/I/L: read aloud or off a TV screen without mistakes
const ALPHABET = 'ABCDEFGHJKMNPQRSTUVWXYZ23456789'

type Handler = (req: Request, env: Env, url: URL) => Promise<Response>

/** Called by the connector (no cookies, no page). */
export const connectorRoutes: Record<string, Handler> = {
  'POST /link/start': start,
  'POST /link/poll': poll,
  'POST /connector/hello': hello,
  'POST /connector/unlink': unlinkSelf,
  'POST /connector/push': push,
  'POST /connector/copy': copyPut,
  'POST /connector/copies': (req, env, url) => copyAsk(req, env, url, () => 'copies', (_, c) => copies.list(env, c.user_id)),
  'POST /connector/copies/get': (req, env, url) => copyAsk(req, env, url, id => `copy-get:${id}`, (id, c) => copies.get(env, c.user_id, id)),
  'POST /connector/copies/delete': (req, env, url) => copyAsk(req, env, url, id => `copy-delete:${id}`, (id, c) => copies.remove(env, c.user_id, id, c.id)),
}

/** Called by the page, signed in. */
export const pageRoutes: Record<string, Handler> = {
  'POST /link/claim': claim,
  'GET /connectors': list,
  'DELETE /connectors': remove,
  'GET /copies': myCopies,
  'DELETE /copies': removeCopy,
}

const now = () => Date.now()
const bad = (msg: string, status = 400) => Response.json({ error: msg }, { status })
async function body<T>(req: Request): Promise<T | undefined> {
  try { return (await req.json()) as T } catch { return undefined }
}

function code(): string {
  let s = ''
  for (const b of random(6)) s += ALPHABET[b % ALPHABET.length]
  return s
}

async function start(req: Request, env: Env) {
  const b = await body<{ name?: string; public_key?: string; version?: string }>(req)
  const name = (b?.name ?? '').trim().slice(0, 60) || 'misala.tv'
  const pub = b?.public_key ?? ''
  try {
    if (fromB64url(pub).length !== 32) throw new Error()
  } catch {
    return bad('public_key must be an Ed25519 key')
  }
  await env.DB.prepare('DELETE FROM link_codes WHERE expires_at < ?').bind(now()).run()
  const secret = b64url(random(32))
  for (let i = 0; i < 5; i++) {
    const c = code()
    try {
      await env.DB.prepare('INSERT INTO link_codes(code, poll, name, public_key, version, expires_at) VALUES (?,?,?,?,?,?)')
        .bind(c, b64url(await sha256(secret)), name, pub, (b?.version ?? '').slice(0, 40), now() + CODE_MINUTES * 60_000).run()
      return Response.json({ code: c, poll: secret, expires_in: CODE_MINUTES * 60 })
    } catch { /* that code is taken: another */ }
  }
  return bad('try again', 503)
}

async function poll(req: Request, env: Env) {
  const b = await body<{ poll?: string }>(req)
  if (!b?.poll) return bad('bad request')
  const row = await env.DB.prepare(`SELECT l.connector, l.expires_at, u.email FROM link_codes l
    LEFT JOIN connectors c ON c.id = l.connector LEFT JOIN users u ON u.id = c.user_id WHERE l.poll = ?`)
    .bind(b64url(await sha256(b.poll))).first<{ connector: string | null; expires_at: number; email: string | null }>()
  if (!row) return Response.json({ state: 'expired' })
  if (row.connector) {
    await env.DB.prepare('DELETE FROM link_codes WHERE poll = ?').bind(b64url(await sha256(b.poll))).run()
    return Response.json({ state: 'linked', connector: row.connector, account: row.email, pass_key: env.PASS_PUBLIC ?? '' })
  }
  return Response.json({ state: row.expires_at < now() ? 'expired' : 'waiting' })
}

/** A request signed by a linked connector: "misalatv:<action>:<id>:<ts>". */
async function signed(req: Request, env: Env, action: string) {
  return check(env, action, await body<{ id?: string; ts?: number; sig?: string; version?: string; name?: string }>(req))
}

/** MiSalaTV opening its relay: signed the same way, in the query. */
export async function relayConnector(req: Request, env: Env, url: URL): Promise<Response> {
  if (req.headers.get('Upgrade') !== 'websocket') return bad('expected a WebSocket', 426)
  const q = url.searchParams
  const s = await check(env, 'relay', { id: q.get('id') ?? '', ts: Number(q.get('ts')), sig: q.get('sig') ?? '' })
  if (!s || 'gone' in s) return bad('not linked', 401)
  await env.DB.prepare('UPDATE connectors SET seen_at = ? WHERE id = ?').bind(now(), s.c.id).run()
  const fwd = new Request(req, { headers: new Headers(req.headers) })
  fwd.headers.set('X-Relay-Role', 'connector')
  return env.RELAY.get(env.RELAY.idFromName(s.c.id)).fetch(fwd)
}

const PUBLIC_FILES = new Set(['/manifest.json', '/favicon.svg', '/icon-192.png', '/icon-512.png', '/icon-maskable.png', '/apple-touch-icon.png'])

/** The dashboard of one of your MiSalaTV, through its relay: /c/<id>/... */
export async function relayDashboard(req: Request, env: Env, url: URL): Promise<Response> {
  const m = url.pathname.match(/^\/c\/([0-9a-f-]{36})(\/.*)?$/)
  if (!m) return new Response('not found', { status: 404 })
  if (!m[2]) return Response.redirect(`${url.origin}/c/${m[1]}/`, 302)
  // the app's manifest and icons: browsers fetch them without cookies to
  // install the app, and they say nothing about you
  let user = ''
  if (req.method === 'GET' && PUBLIC_FILES.has(m[2])) {
    const known = await env.DB.prepare('SELECT 1 FROM connectors WHERE id = ?').bind(m[1]).first()
    if (!known) return new Response('not found', { status: 404 })
  } else {
    const u = await currentUser(req, env)
    if (!u) return Response.redirect(`${url.origin}/account`, 302)
    const mine = await env.DB.prepare('SELECT 1 FROM connectors WHERE id = ? AND user_id = ?').bind(m[1], u.id).first()
    if (!mine) return new Response('That computer is not linked to your account', { status: 404 })
    user = u.id
  }
  const headers = new Headers(req.headers)
  headers.delete('Cookie')
  // the relay's own headers come from here, never from the request
  for (const h of ['X-Relay-Role', 'X-Relay-Browser', 'X-Relay-Phone', 'X-Relay-Authorization', 'X-Relay-Pass']) headers.delete(h)
  headers.set('X-Relay-Path', m[2])
  // the pass MiSalaTV checks (the public files go without: they say nothing about you)
  // the body is read here so the pass can carry its hash (the relay caps it at 8 MB too)
  const body = req.method === 'GET' || req.method === 'HEAD' ? new Uint8Array() : new Uint8Array(await req.arrayBuffer())
  if (body.length > 8 << 20) return new Response('too large', { status: 413 })
  const ask = async () => {
    const pass = user ? await makePass(env, m[1], user, req.method, m[2] + url.search, body) : undefined
    if (pass) headers.set('X-Relay-Pass', pass)
    return env.RELAY.get(env.RELAY.idFromName(m[1])).fetch(new Request(req.url, { method: req.method, headers, body: body.length ? body : undefined }))
  }
  const reads = req.method === 'GET' || req.method === 'HEAD'
  let res = await ask()
  // MiSalaTV's connection dropped with this on it: it is back in seconds, so
  // ask again (with a new pass: each works once). Only what reads: a write
  // may have been done before the drop.
  if (reads && res.headers.get(RELAY_STATE) === 'gone') res = await ask()
  if (res.headers.has(RELAY_STATE)) {
    if (user && reads && req.headers.get('Accept')?.includes('text/html')) return retryPage()
    res = new Response(res.body, res)
    res.headers.delete(RELAY_STATE)
  }
  // anyone can open these of any MiSalaTV, so the MiSalaTV must not choose
  // what they are: a page or a script here would run on this site, with
  // the visitor's session
  return user ? res : inert(res, PUBLIC_TYPES[m[2].slice(m[2].lastIndexOf('.'))] ?? 'application/octet-stream')
}

/** What opening your MiSalaTV shows while it does not answer: it tries again
 * by itself, so a restart or a drop on the way needs nothing from you. */
function retryPage(): Response {
  return new Response(`<!doctype html><html lang="en"><meta charset="utf-8"><meta name="viewport" content="width=device-width">
<title>misala.tv</title><style>body{display:grid;place-content:center;min-height:90vh;margin:0;padding:0 28px;background:#0a0a0b;color:#f5f4f1;font:16px/1.5 Inter,system-ui,sans-serif}
h1{margin:0;font-size:24px}p{max-width:42ch;margin:10px 0 0;color:#b7b6b2}</style>
<h1>Reaching your computer…</h1><p>It opens by itself as soon as it answers. If this stays, the computer running it is off, asleep or without internet.</p></html>`, {
    status: 503, headers: { 'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'no-store', Refresh: '4' },
  })
}

const PUBLIC_TYPES: Record<string, string> = {
  '.json': 'application/manifest+json',
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
}

/** A relayed answer that cannot run anything on this site: its type is set
 * here, never by the MiSalaTV that wrote it, and it is sandboxed. */
export function inert(res: Response, type: string): Response {
  const out = new Response(res.body, res)
  out.headers.set('Content-Type', type)
  out.headers.set('Content-Security-Policy', "default-src 'none'; style-src 'unsafe-inline'; sandbox")
  out.headers.delete('Content-Disposition')
  return out
}

/** The browser extension of a computer away from home reaching your
 * MiSalaTV: /b/<id>/api/v1/browser/... Only the extension's own three
 * calls pass, with no account: MiSalaTV itself lets them in (a code you
 * allow there, then the browser's own token), and it refuses anything
 * else that comes this way. */
const BROWSER_PATH = /^\/b\/([0-9a-f-]{36})(\/api\/v1\/browser\/(?:events|pair|pair\/[A-Za-z0-9_-]{1,40}))$/
export async function relayBrowser(req: Request, env: Env, url: URL): Promise<Response> {
  const m = url.pathname.match(BROWSER_PATH)
  if (!m) return new Response('not found', { status: 404 })
  const isGet = m[2].startsWith('/api/v1/browser/pair/')
  if (req.method !== (isGet ? 'GET' : 'POST')) return new Response('method not allowed', { status: 405 })
  const known = await env.DB.prepare('SELECT 1 FROM connectors WHERE id = ?').bind(m[1]).first()
  if (!known) return new Response('That computer is not linked to an account any more', { status: 404 })
  const headers = new Headers()
  for (const h of ['content-type', 'accept', 'user-agent']) {
    const v = req.headers.get(h)
    if (v) headers.set(h, v)
  }
  headers.set('X-Relay-Path', m[2])
  headers.set('X-Relay-Browser', '1')
  const auth = req.headers.get('Authorization')
  if (auth) headers.set('X-Relay-Authorization', auth)
  const body = isGet ? undefined : await req.arrayBuffer()
  if (body && body.byteLength > 32 << 10) return new Response('too large', { status: 413 })
  // any MiSalaTV answers here to anyone: only JSON, sandboxed (see inert)
  return inert(await env.RELAY.get(env.RELAY.idFromName(m[1])).fetch(new Request(req.url, { method: req.method, headers, body })), 'application/json')
}

/** The phone app's widget away from home: /p/<id>/api/v1/now and
 * /p/<id>/api/v1/upnext, to read and nothing else. MiSalaTV checks the key
 * it carries, which is good only for these two (Go: awayKey); the phone's
 * own token never comes this way. */
const PHONE_PATH = /^\/p\/([0-9a-f-]{36})(\/api\/v1\/(?:now|upnext))$/
export async function relayPhone(req: Request, env: Env, url: URL): Promise<Response> {
  const m = url.pathname.match(PHONE_PATH)
  if (!m) return new Response('not found', { status: 404 })
  if (req.method !== 'GET') return new Response('method not allowed', { status: 405 })
  const auth = req.headers.get('Authorization')
  if (!auth || !/^Bearer [0-9a-f]{64}$/.test(auth)) return new Response('this phone is not linked', { status: 401 })
  const known = await env.DB.prepare('SELECT 1 FROM connectors WHERE id = ?').bind(m[1]).first()
  if (!known) return new Response('That computer is not linked to an account any more', { status: 404 })
  const headers = new Headers({ 'X-Relay-Path': m[2], 'X-Relay-Phone': '1', 'X-Relay-Authorization': auth })
  // only JSON, sandboxed, as for the extension (see inert)
  return inert(await env.RELAY.get(env.RELAY.idFromName(m[1])).fetch(new Request(url.origin + url.pathname, { headers })), 'application/json')
}

interface Connector { id: string; name: string; user_id: string; public_key: string; email: string }

async function check(env: Env, action: string, b?: { id?: string; ts?: number; sig?: string; version?: string; name?: string }) {
  if (!b?.id || !b.ts || !b.sig || Math.abs(now() - b.ts) > SIGNED_SKEW_MS) return undefined
  const c = await env.DB.prepare(`SELECT c.id, c.name, c.user_id, c.public_key, u.email FROM connectors c JOIN users u ON u.id = c.user_id WHERE c.id = ?`)
    .bind(b.id).first<Connector>()
  if (!c) return { gone: true as const }
  try {
    const key = await crypto.subtle.importKey('raw', fromB64url(c.public_key), { name: 'Ed25519' }, false, ['verify'])
    const ok = await crypto.subtle.verify({ name: 'Ed25519' }, key, fromB64url(b.sig), new TextEncoder().encode(`misalatv:${action}:${b.id}:${b.ts}`))
    return ok ? { c, version: b.version, name: b.name } : undefined
  } catch {
    return undefined
  }
}

/** The connector checking in: still linked, and to whom. */
async function hello(req: Request, env: Env) {
  const s = await signed(req, env, 'hello')
  if (!s) return bad('bad signature', 401)
  if ('gone' in s) return Response.json({ linked: false })
  // the name you gave it in its Settings follows on each check-in
  const name = typeof s.name === 'string' ? s.name.trim().slice(0, 40) : ''
  await env.DB.prepare('UPDATE connectors SET seen_at = ?, version = COALESCE(?, version), name = COALESCE(?, name) WHERE id = ?')
    .bind(now(), s.version?.slice(0, 40) ?? null, name || null, s.c.id).run()
  // the key its relay passes are checked with (src/pass.ts)
  return Response.json({ linked: true, account: s.c.email, pass_key: env.PASS_PUBLIC ?? '' })
}

/**
 * The connector sending notices to its phones away from home (src/push.ts).
 * The signature covers the payload: {payload: JSON string of {tokens, notices}}.
 */
async function push(req: Request, env: Env) {
  const b = await body<{ id?: string; ts?: number; sig?: string; payload?: string }>(req)
  if (typeof b?.payload !== 'string' || b.payload.length > 16_384) return bad('bad request')
  const s = await check(env, await pushAction(b.payload), b)
  if (!s) return bad('bad signature', 401)
  if ('gone' in s) return Response.json({ linked: false })
  const p = parsePush(b.payload)
  if (!p) return bad('bad request')
  if (env.LIMIT_PUSH && !(await env.LIMIT_PUSH.limit({ key: s.c.id })).success) return bad('too many notices: wait a minute', 429)
  // only to the phones of this MiSalaTV (a token another one holds is skipped,
  // not reported gone: this one keeps it for when it is free)
  const tokens = await bindPush(env, s.c.id, p.tokens)
  if (!tokens.length) return Response.json({ sent: 0, gone: [] })
  try {
    const r = await sendPush(env, tokens, p.notices)
    await unbindPush(env, r.gone)
    return Response.json(r)
  } catch (e) {
    return bad((e as Error).message, 503)
  }
}

/** The connector unlinking itself from its Settings. */
async function unlinkSelf(req: Request, env: Env) {
  const s = await signed(req, env, 'unlink')
  if (!s) return bad('bad signature', 401)
  if (!('gone' in s)) await env.DB.prepare('DELETE FROM connectors WHERE id = ?').bind(s.c.id).run()
  return Response.json({ ok: true })
}

/** You, signed in, typing the code your MiSalaTV shows. */
async function claim(req: Request, env: Env) {
  const u = await currentUser(req, env)
  if (!u) return bad('Sign in first', 401)
  // guesses at a code count per account too, not only per address (an
  // IPv6 client has many): a few a minute, enough for typos
  if (!(await allow(env, 'LIMIT_LINK', `claim:user:${u.id}`))) return tooMany()
  if (!u.email_verified) return bad('Confirm your email first: sign in with the link sent to it', 403)
  const b = await body<{ code?: string }>(req)
  const c = (b?.code ?? '').toUpperCase().replace(/[^A-Z0-9]/g, '')
  const row = await env.DB.prepare('SELECT code, name, public_key, version, connector FROM link_codes WHERE code = ? AND expires_at >= ?')
    .bind(c, now()).first<{ code: string; name: string; public_key: string; version: string; connector: string | null }>()
  if (!row || row.connector) return bad('That code is not valid or expired: look at the code misala.tv shows now')
  const id = crypto.randomUUID()
  await env.DB.batch([
    env.DB.prepare('INSERT INTO connectors(id, user_id, name, public_key, version, created_at) VALUES (?,?,?,?,?,?)')
      .bind(id, u.id, row.name, row.public_key, row.version, now()),
    env.DB.prepare('UPDATE link_codes SET connector = ? WHERE code = ?').bind(id, row.code),
  ])
  return Response.json({ ok: true, name: row.name })
}

async function list(req: Request, env: Env) {
  const u = await currentUser(req, env)
  if (!u) return bad('not signed in', 401)
  const { results } = await env.DB.prepare('SELECT id, name, version, created_at, seen_at FROM connectors WHERE user_id = ? ORDER BY created_at')
    .bind(u.id).all()
  return Response.json({ connectors: results })
}

async function remove(req: Request, env: Env) {
  const u = await currentUser(req, env)
  if (!u) return bad('not signed in', 401)
  const b = await body<{ id?: string }>(req)
  await env.DB.prepare('DELETE FROM connectors WHERE id = ? AND user_id = ?').bind(b?.id ?? '', u.id).run()
  return Response.json({ ok: true })
}

/** A linked connector's request whose signature is in the query, as the
 * relay's: the action names what it asks for. */
async function copySigned(env: Env, url: URL, action: string): Promise<Connector | Response> {
  const q = url.searchParams
  const s = await check(env, action, { id: q.get('id') ?? '', ts: Number(q.get('ts')), sig: q.get('sig') ?? '' })
  if (!s) return bad('bad signature', 401)
  if ('gone' in s) return bad('this computer was removed from the account', 401)
  if (env.LIMIT_COPY && !(await env.LIMIT_COPY.limit({ key: s.c.id })).success) return tooMany()
  return s.c
}

/** The connector sending today's copy (src/copies.ts), sealed. */
async function copyPut(req: Request, env: Env, url: URL) {
  const data = await copies.read(req)
  if (!data) return bad('not a copy, or too big', 413)
  const c = await copySigned(env, url, await copies.action(data))
  return c instanceof Response ? c : copies.put(env, c.user_id, c.id, c.name, data)
}

async function copyAsk(req: Request, env: Env, url: URL, action: (id: string) => string, answer: (id: string, c: Connector) => Promise<Response>) {
  const b = await body<{ copy?: string }>(req)
  const id = typeof b?.copy === 'string' ? b.copy : ''
  const c = await copySigned(env, url, action(id))
  return c instanceof Response ? c : answer(id, c)
}

/** The account's copies on its page, to see and delete: opening one takes
 * the code, at home. */
async function myCopies(req: Request, env: Env) {
  const u = await currentUser(req, env)
  return u ? copies.list(env, u.id) : bad('not signed in', 401)
}

async function removeCopy(req: Request, env: Env) {
  const u = await currentUser(req, env)
  if (!u) return bad('not signed in', 401)
  return copies.remove(env, u.id, (await body<{ id?: string }>(req))?.id ?? '')
}
