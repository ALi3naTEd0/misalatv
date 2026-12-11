// Notices to the phone app away from home: MiSalaTV (the connector) asks
// for them, signed with its key, and this sends them through Firebase
// Cloud Messaging with MiSalaTV's own Firebase project, so no one sets up
// anything. The service account stays here (secret FIREBASE_SA); the
// phones' FCM tokens come with each request and are not kept.
import { b64url, fromB64url, sha256 } from './b64'
import type { Env } from './index'

export interface PushEnv {
  FIREBASE_SA?: string // secret: the service account JSON of the Firebase project
  LIMIT_PUSH?: RateLimit
}

/** One notice: what the phone shows (it builds the notification itself). */
export interface Notice {
  kind: 'ask' | 'episode'
  id: string // the same key the phone's own check uses, so it is not shown twice
  title: string
  text: string
}

const MAX_TOKENS = 10
const MAX_NOTICES = 10

/** Validates a request's payload: up to 10 tokens and 10 notices, short texts. */
export function parse(payload: string): { tokens: string[]; notices: Notice[] } | undefined {
  let p: { tokens?: unknown; notices?: unknown }
  try {
    p = JSON.parse(payload)
  } catch {
    return undefined
  }
  if (!Array.isArray(p.tokens) || !Array.isArray(p.notices)) return undefined
  if (p.tokens.length === 0 || p.tokens.length > MAX_TOKENS || p.notices.length === 0 || p.notices.length > MAX_NOTICES) return undefined
  const tokens = p.tokens.filter((t): t is string => typeof t === 'string' && /^[\w:.-]{20,400}$/.test(t))
  const notices: Notice[] = []
  for (const n of p.notices as Record<string, unknown>[]) {
    if (!n || (n.kind !== 'ask' && n.kind !== 'episode')) return undefined
    const s = (v: unknown, max: number) => (typeof v === 'string' ? v.slice(0, max) : '')
    const id = s(n.id, 100), title = s(n.title, 120)
    if (!id || !title) return undefined
    notices.push({ kind: n.kind, id, title, text: s(n.text, 300) })
  }
  return tokens.length === p.tokens.length ? { tokens, notices } : undefined
}

/** What a connector signs for a push: the action names the payload's hash. */
export async function action(payload: string): Promise<string> {
  return 'push:' + b64url(await sha256(payload))
}

interface Account { client_email: string; private_key: string; project_id: string; token_uri?: string }

let cached: { token: string; until: number; email: string } | undefined

/** An OAuth token for FCM from the service account (a signed JWT), kept until it nearly expires. */
async function accessToken(sa: Account): Promise<string> {
  const now = Math.floor(Date.now() / 1000)
  if (cached && cached.email === sa.client_email && cached.until > now + 60) return cached.token
  const aud = sa.token_uri || 'https://oauth2.googleapis.com/token'
  const enc = (o: object) => b64url(new TextEncoder().encode(JSON.stringify(o)))
  const unsigned = enc({ alg: 'RS256', typ: 'JWT' }) + '.' +
    enc({ iss: sa.client_email, scope: 'https://www.googleapis.com/auth/firebase.messaging', aud, iat: now, exp: now + 3600 })
  const pem = sa.private_key.replace(/-----[^-]+-----/g, '').replace(/\s+/g, '')
  const der = fromB64url(pem.replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, ''))
  const key = await crypto.subtle.importKey('pkcs8', der, { name: 'RSASSA-PKCS1-v1_5', hash: 'SHA-256' }, false, ['sign'])
  const sig = await crypto.subtle.sign('RSASSA-PKCS1-v1_5', key, new TextEncoder().encode(unsigned))
  const res = await fetch(aud, {
    method: 'POST',
    headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
    body: new URLSearchParams({ grant_type: 'urn:ietf:params:oauth:grant-type:jwt-bearer', assertion: unsigned + '.' + b64url(sig) }),
  })
  if (!res.ok) throw new Error(`token: ${res.status}`)
  const t = (await res.json()) as { access_token: string; expires_in: number }
  cached = { token: t.access_token, until: now + t.expires_in, email: sa.client_email }
  return t.access_token
}

/**
 * Sends each notice to each token, as data the app turns into a
 * notification. Returns the tokens FCM says are gone (the app was
 * uninstalled or its token changed), for MiSalaTV to forget.
 */
export async function send(env: Env, tokens: string[], notices: Notice[]): Promise<{ sent: number; gone: string[] }> {
  if (!env.FIREBASE_SA) throw new Error('push is not set up')
  const sa = JSON.parse(env.FIREBASE_SA) as Account
  const auth = await accessToken(sa)
  const url = `https://fcm.googleapis.com/v1/projects/${sa.project_id}/messages:send`
  const gone = new Set<string>()
  let sent = 0
  for (const token of tokens) {
    for (const n of notices) {
      if (gone.has(token)) break
      const res = await fetch(url, {
        method: 'POST',
        headers: { Authorization: `Bearer ${auth}`, 'Content-Type': 'application/json' },
        body: JSON.stringify({
          message: {
            token,
            data: { kind: n.kind, id: n.id, title: n.title, text: n.text },
            android: { priority: n.kind === 'ask' ? 'HIGH' : 'NORMAL', ttl: n.kind === 'ask' ? '600s' : '86400s', collapse_key: n.kind },
          },
        }),
      })
      if (res.ok) sent++
      else if (res.status === 404 || res.status === 400) {
        const e = await res.text()
        if (res.status === 404 || e.includes('UNREGISTERED') || e.includes('INVALID_ARGUMENT')) gone.add(token)
      }
    }
  }
  return { sent, gone: [...gone] }
}
