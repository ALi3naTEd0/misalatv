// Accounts on misala.tv: who you are, so the page knows which homes'
// MiSalaTV are yours. An account is made by opening a link sent to its
// email, so nobody can take an address that is not theirs; after that you
// sign in with a passkey (fingerprint, face or the phone's PIN), or with
// another link on a new device.
import { allow } from './limits'
import { b64url, random, sha256 } from './b64'
import type { Env } from './index'
import { send, signInMail } from './mail'
import { ALGS, verifyAssertion, verifyRegistration } from './webauthn'

const COOKIE = 'misalatv_session'
const SESSION_DAYS = 30
const CHALLENGE_MS = 5 * 60_000
const LINK_MINUTES = 15
const LINK_EVERY_MS = 60_000 // one email per address a minute
// Resend's free plan stops at 100 a day (UTC) for the whole account, which
// other sites share: this one stops before
const MAILS_A_DAY = 70

type Handler = (req: Request, env: Env, url: URL) => Promise<Response>

export const routes: Record<string, Handler> = {
  'POST /auth/register/options': registerOptions,
  'POST /auth/register': register,
  'POST /auth/login/options': loginOptions,
  'POST /auth/login': login,
  'GET /auth/me': me,
  'POST /auth/logout': logout,
  'DELETE /auth/passkeys': removePasskey,
  'DELETE /auth/account': removeAccount,
  'POST /auth/email': emailLink,
  'POST /auth/email/open': openLink,
}

function bad(msg: string, status = 400) {
  return Response.json({ error: msg }, { status })
}

/** Writes come only from this site's own pages, as JSON (no form posts from elsewhere). */
export function sameSite(req: Request, url: URL): boolean {
  if (req.method === 'GET' || req.method === 'HEAD') return true
  return req.headers.get('Origin') === url.origin && (req.headers.get('Content-Type') ?? '').startsWith('application/json')
}

async function body<T>(req: Request): Promise<T | undefined> {
  try { return (await req.json()) as T } catch { return undefined }
}

const now = () => Date.now()

function validEmail(e: string) {
  return e.length <= 254 && /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(e)
}

async function newChallenge(env: Env, kind: 'register' | 'login', user: string | null, email: string | null) {
  await env.DB.prepare('DELETE FROM challenges WHERE expires_at < ?').bind(now()).run()
  const id = b64url(random(16))
  const challenge = b64url(random(32))
  await env.DB.prepare('INSERT INTO challenges(id, challenge, kind, user_id, email, expires_at) VALUES (?,?,?,?,?,?)')
    .bind(id, challenge, kind, user, email, now() + CHALLENGE_MS).run()
  return { id, challenge }
}

/** Takes a challenge once: a second try with it fails. */
async function takeChallenge(env: Env, id: string, kind: string) {
  const row = await env.DB.prepare('DELETE FROM challenges WHERE id = ? AND kind = ? AND expires_at >= ? RETURNING challenge, user_id, email')
    .bind(id, kind, now()).first<{ challenge: string; user_id: string | null; email: string | null }>()
  return row ?? undefined
}

/** The signed-in account, from the session cookie. */
export async function currentUser(req: Request, env: Env): Promise<{ id: string; email: string; email_verified: number } | undefined> {
  const m = (req.headers.get('Cookie') ?? '').match(new RegExp(`(?:^|;\\s*)${COOKIE}=([A-Za-z0-9_-]+)`))
  if (!m) return undefined
  const hash = b64url(await sha256(m[1]))
  const row = await env.DB.prepare(`SELECT u.id, u.email, u.email_verified FROM sessions s JOIN users u ON u.id = s.user_id
    WHERE s.hash = ? AND s.expires_at > ?`).bind(hash, now()).first<{ id: string; email: string; email_verified: number }>()
  return row ?? undefined
}

async function signIn(env: Env, user: string, payload: unknown): Promise<Response> {
  const token = b64url(random(32))
  const expires = now() + SESSION_DAYS * 86_400_000
  await env.DB.prepare('INSERT INTO sessions(hash, user_id, created_at, expires_at) VALUES (?,?,?,?)')
    .bind(b64url(await sha256(token)), user, now(), expires).run()
  const res = Response.json(payload)
  res.headers.append('Set-Cookie', `${COOKIE}=${token}; Path=/; HttpOnly; Secure; SameSite=Lax; Max-Age=${SESSION_DAYS * 86_400}`)
  return res
}

function rp(url: URL) {
  return { rpId: url.hostname, origin: url.origin }
}

/** Creating an account (with an email), or adding a passkey to yours. */
async function registerOptions(req: Request, env: Env, url: URL) {
  const signed = await currentUser(req, env)
  let email: string, userId: string
  let exclude: string[] = []
  if (signed) {
    email = signed.email
    userId = signed.id
    const { results } = await env.DB.prepare('SELECT id FROM passkeys WHERE user_id = ?').bind(userId).all<{ id: string }>()
    exclude = results.map(r => r.id)
  } else {
    // a new account starts from the link sent to its email (emailLink):
    // a passkey made here first would let anyone take an address
    return bad('Sign in first: new accounts start with the link sent to your email', 401)
  }
  // a new account's id is chosen now, so its passkey carries it from the start
  const ch = await newChallenge(env, 'register', userId, null)
  return Response.json({
    flow: ch.id,
    publicKey: {
      challenge: ch.challenge,
      rp: { id: url.hostname, name: 'misala.tv' },
      user: { id: b64url(new TextEncoder().encode(userId)), name: email, displayName: email },
      pubKeyCredParams: ALGS.map(alg => ({ type: 'public-key', alg })),
      authenticatorSelection: { residentKey: 'required', requireResidentKey: true, userVerification: 'preferred' },
      attestation: 'none',
      timeout: CHALLENGE_MS,
      excludeCredentials: exclude.map(id => ({ type: 'public-key', id })),
    },
  })
}

interface RegisterBody { flow: string; name?: string; credential: { id: string; response: { clientDataJSON: string; attestationObject: string } } }

async function register(req: Request, env: Env, url: URL) {
  const b = await body<RegisterBody>(req)
  if (!b?.flow || !b.credential?.response) return bad('bad request')
  const ch = await takeChallenge(env, b.flow, 'register')
  if (!ch) return bad('This took too long: try again')
  // a passkey goes only to the account still signed in here: a challenge
  // asked for before that account changed hands is no good
  const signed = await currentUser(req, env)
  if (!signed || signed.id !== ch.user_id) return bad('Sign in again first', 401)
  let pk
  try {
    pk = await verifyRegistration(b.credential, { challenge: ch.challenge, ...rp(url) })
  } catch (e) {
    return bad(`The passkey could not be checked: ${(e as Error).message}`)
  }
  const name = (b.name ?? '').trim().slice(0, 60)
  const user = ch.user_id
  if (!user) return bad('bad request')
  try {
    await env.DB.prepare('INSERT INTO passkeys(id, user_id, public_key, counter, name, created_at) VALUES (?,?,?,?,?,?)')
      .bind(pk.id, user, pk.publicKey, pk.counter, name, now()).run()
  } catch {
    return bad('That passkey is already used', 409)
  }
  return Response.json({ ok: true })
}

async function loginOptions(_req: Request, env: Env, url: URL) {
  const ch = await newChallenge(env, 'login', null, null)
  return Response.json({
    flow: ch.id,
    publicKey: { challenge: ch.challenge, rpId: url.hostname, userVerification: 'preferred', timeout: CHALLENGE_MS, allowCredentials: [] },
  })
}

interface LoginBody { flow: string; credential: { id: string; response: { clientDataJSON: string; authenticatorData: string; signature: string } } }

async function login(req: Request, env: Env, url: URL) {
  const b = await body<LoginBody>(req)
  if (!b?.flow || !b.credential?.response) return bad('bad request')
  const ch = await takeChallenge(env, b.flow, 'login')
  if (!ch) return bad('This took too long: try again')
  const pk = await env.DB.prepare('SELECT user_id, public_key, counter FROM passkeys WHERE id = ?')
    .bind(b.credential.id).first<{ user_id: string; public_key: string; counter: number }>()
  if (!pk) return bad('This passkey is not one of ours (it may have been removed)', 401)
  let counter
  try {
    counter = await verifyAssertion(b.credential, pk.public_key, pk.counter, { challenge: ch.challenge, ...rp(url) })
  } catch (e) {
    return bad(`The passkey could not be checked: ${(e as Error).message}`, 401)
  }
  await env.DB.prepare('UPDATE passkeys SET counter = ?, used_at = ? WHERE id = ?').bind(counter, now(), b.credential.id).run()
  return signIn(env, pk.user_id, { ok: true })
}

async function me(req: Request, env: Env) {
  const u = await currentUser(req, env)
  if (!u) return bad('not signed in', 401)
  const { results } = await env.DB.prepare('SELECT id, name, created_at, used_at FROM passkeys WHERE user_id = ? ORDER BY created_at')
    .bind(u.id).all<{ id: string; name: string; created_at: number; used_at: number | null }>()
  return Response.json({ email: u.email, email_verified: !!u.email_verified, passkeys: results })
}

/** Signs out here, or everywhere ({everywhere: true}): every session of the account ends. */
async function logout(req: Request, env: Env) {
  const b = await body<{ everywhere?: boolean }>(req)
  const u = b?.everywhere ? await currentUser(req, env) : undefined
  if (u) await env.DB.prepare('DELETE FROM sessions WHERE user_id = ?').bind(u.id).run()
  const m = (req.headers.get('Cookie') ?? '').match(new RegExp(`(?:^|;\\s*)${COOKIE}=([A-Za-z0-9_-]+)`))
  if (m) await env.DB.prepare('DELETE FROM sessions WHERE hash = ?').bind(b64url(await sha256(m[1]))).run()
  const res = Response.json({ ok: true })
  res.headers.append('Set-Cookie', `${COOKIE}=; Path=/; HttpOnly; Secure; SameSite=Lax; Max-Age=0`)
  return res
}

/** Removes one of your passkeys; never the last one (you could not get in again). */
async function removePasskey(req: Request, env: Env) {
  const u = await currentUser(req, env)
  if (!u) return bad('not signed in', 401)
  const b = await body<{ id?: string }>(req)
  const n = await env.DB.prepare('SELECT count(*) AS n FROM passkeys WHERE user_id = ?').bind(u.id).first<{ n: number }>()
  if ((n?.n ?? 0) <= 1) return bad('This is your only passkey: add another one first')
  const gone = await env.DB.prepare('DELETE FROM passkeys WHERE id = ? AND user_id = ?').bind(b?.id ?? '', u.id).run()
  if (gone.meta.changes) {
    // a removed passkey (a lost phone) takes the account's other sessions
    // with it, whichever passkey or link opened them; this one stays
    const m = (req.headers.get('Cookie') ?? '').match(new RegExp(`(?:^|;\\s*)${COOKIE}=([A-Za-z0-9_-]+)`))
    await env.DB.prepare('DELETE FROM sessions WHERE user_id = ? AND hash <> ?').bind(u.id, m ? b64url(await sha256(m[1])) : '').run()
  }
  return Response.json({ ok: true })
}

/** Deletes your account and all that hangs from it here: passkeys, sessions,
 * linked homes, their phones' tokens, codes and links under way. You write
 * its email, so a stray tap deletes nothing. Each home's MiSalaTV finds out
 * by itself that it is no longer linked, and keeps its history. */
async function removeAccount(req: Request, env: Env) {
  const u = await currentUser(req, env)
  if (!u) return bad('not signed in', 401)
  const b = await body<{ email?: string }>(req)
  if (typeof b?.email !== 'string' || b.email.trim().toLowerCase() !== u.email) return bad('Write the email of this account to delete it')
  const mine = 'SELECT id FROM connectors WHERE user_id = ?'
  await env.DB.batch([
    env.DB.prepare(`DELETE FROM push_tokens WHERE connector_id IN (${mine})`).bind(u.id),
    env.DB.prepare(`DELETE FROM link_codes WHERE connector IN (${mine})`).bind(u.id),
    ...['connectors', 'passkeys', 'sessions', 'challenges'].map(t => env.DB.prepare(`DELETE FROM ${t} WHERE user_id = ?`).bind(u.id)),
    env.DB.prepare('DELETE FROM email_links WHERE email = ?').bind(u.email),
    env.DB.prepare('DELETE FROM users WHERE id = ?').bind(u.id),
  ])
  const res = Response.json({ ok: true })
  res.headers.append('Set-Cookie', `${COOKIE}=; Path=/; HttpOnly; Secure; SameSite=Lax; Max-Age=0`)
  return res
}

/** Counts one more email today; false when today's are spent. */
async function mailToday(env: Env): Promise<boolean> {
  const day = new Date(now()).toISOString().slice(0, 10)
  await env.DB.prepare('DELETE FROM mail_days WHERE day < ?').bind(day).run()
  const row = await env.DB.prepare('INSERT INTO mail_days(day, n) VALUES (?, 1) ON CONFLICT(day) DO UPDATE SET n = n + 1 WHERE n < ? RETURNING n')
    .bind(day, MAILS_A_DAY).first<{ n: number }>()
  return row !== null
}

/** Sends a one-time sign-in link: to get in on a new device or without a
 * passkey, or to create the account when this browser cannot keep passkeys
 * (Firefox on Linux). The answer is the same whether the email has an
 * account or not, so it does not tell who has one. */
async function emailLink(req: Request, env: Env, url: URL) {
  const b = await body<{ email?: string }>(req)
  const email = (b?.email ?? '').trim().toLowerCase()
  if (!validEmail(email)) return bad('Write your email')
  const sent = { ok: true, message: `A sign-in link is on its way to ${email}. Check your inbox (and spam).` }
  await env.DB.prepare('DELETE FROM email_links WHERE expires_at < ?').bind(now()).run()
  const recent = await env.DB.prepare('SELECT 1 FROM email_links WHERE email = ? AND expires_at > ?')
    .bind(email, now() + LINK_MINUTES * 60_000 - LINK_EVERY_MS).first()
  if (recent) return bad('A link was just sent: wait a minute before asking again', 429)
  // the whole service's ceiling, counted only now: a request this address
  // could not send (its own limit, a bad email, one just sent) spends none
  // of it, so one client cannot use it up for everyone
  if (!(await allow(env, 'LIMIT_EMAIL_ALL', 'all'))) return bad('Many sign-in emails are going out right now: try again in a minute', 429)
  if (!(await mailToday(env))) return bad('No more sign-in emails can go out today: try again tomorrow, or sign in with a passkey', 429)
  const token = b64url(random(32))
  await env.DB.prepare('INSERT INTO email_links(hash, email, expires_at) VALUES (?,?,?)')
    .bind(b64url(await sha256(token)), email, now() + LINK_MINUTES * 60_000).run()
  // the link opens the page, which asks before using it: mail scanners that
  // open links on their own do not spend it
  const known = await env.DB.prepare('SELECT 1 FROM users WHERE email = ?').bind(email).first()
  const m = signInMail(`${url.origin}/account#link=${token}`, LINK_MINUTES, !known)
  try {
    await send(env, email, m.subject, m.text, m.html)
  } catch (e) {
    return bad((e as Error).message, 502)
  }
  return Response.json(sent)
}

/** Uses a sign-in link once: signs in, and confirms the email is yours. */
async function openLink(req: Request, env: Env) {
  const b = await body<{ token?: string }>(req)
  if (!b?.token) return bad('bad request')
  const row = await env.DB.prepare('DELETE FROM email_links WHERE hash = ? AND expires_at >= ? RETURNING email')
    .bind(b64url(await sha256(b.token)), now()).first<{ email: string }>()
  if (!row) return bad('This link was already used or expired: ask for a new one', 410)
  // the link proves the email is yours: the account is made now if new.
  // An older account never confirmed (made with a passkey before links
  // were required) may not be the email owner's: its passkeys, sessions
  // and homes go before the owner gets in.
  const old = await env.DB.prepare('SELECT id FROM users WHERE email = ? AND email_verified = 0').bind(row.email).first<{ id: string }>()
  if (old) {
    await env.DB.batch(['passkeys', 'sessions', 'connectors', 'challenges'].map(t => env.DB.prepare(`DELETE FROM ${t} WHERE user_id = ?`).bind(old.id)))
  }
  const user = await env.DB.prepare(`INSERT INTO users(id, email, created_at, email_verified) VALUES (?,?,?,1)
    ON CONFLICT(email) DO UPDATE SET email_verified = 1 RETURNING id`).bind(crypto.randomUUID(), row.email, now()).first<{ id: string }>()
  if (!user) return bad('The account could not be opened', 500)
  return signIn(env, user.id, { ok: true })
}
