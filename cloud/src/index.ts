// MiSalaTV's cloud: the landing page, accounts (passkeys and sign-in links),
// linking connectors and the relay to them (docs/architecture.md). The
// history stays in each home's connector; whoever turns it on keeps a daily
// copy here, sealed at home (src/copies.ts).
import { routes, sameSite } from './auth'
import { b64url, random } from './b64'
import { connectorRoutes, pageRoutes, relayBrowser, relayConnector, relayDashboard, relayPhone } from './link'
import { page } from './page'
import { Relay } from './relay'
import { allow, client, tooMany, type Limit } from './limits'
import { tvdbRuntime, type TVDBEnv } from './tvdb'
import type { PushEnv } from './push'

export { Relay }

export interface Env extends TVDBEnv, PushEnv {
  RELAY: DurableObjectNamespace<Relay>
  ASSETS: Fetcher // the landing page, site/
  RESEND_API_KEY?: string // secret
  MAIL_FROM?: string // "misala.tv <no-reply@misala.tv>"; Resend's test sender if empty
  PASS_KEY?: string // secret: Ed25519 key (PKCS#8, base64url) that signs relay passes (src/pass.ts)
  PASS_PUBLIC?: string // its public half (raw, base64url), handed to each MiSalaTV
  LIMIT_EMAIL?: RateLimit
  LIMIT_EMAIL_ALL?: RateLimit
  LIMIT_AUTH?: RateLimit
  LIMIT_LINK?: RateLimit
  LIMIT_CODE?: RateLimit
  LIMIT_COPY?: RateLimit
}

// what anyone can ask without an account, and how often (src/limits.ts)
const limits: Record<string, [Limit, string][]> = {
  // the whole service's email ceiling is spent only for a mail that goes out (auth.ts emailLink)
  'POST /auth/email': [['LIMIT_EMAIL', '']],
  'POST /auth/email/open': [['LIMIT_CODE', 'open']],
  'POST /auth/login/options': [['LIMIT_AUTH', '']],
  'POST /auth/register/options': [['LIMIT_AUTH', '']],
  'POST /auth/login': [['LIMIT_AUTH', '']],
  'POST /auth/register': [['LIMIT_AUTH', '']],
  'POST /link/start': [['LIMIT_LINK', '']],
  'POST /link/claim': [['LIMIT_CODE', 'claim']],
}

const headers = {
  'X-Content-Type-Options': 'nosniff',
  'Referrer-Policy': 'same-origin',
  'X-Frame-Options': 'DENY',
  'Strict-Transport-Security': 'max-age=31536000',
}

/** The account page runs its own script and nothing else, so a text that got
 * into it could not become code. */
function accountPage(): Response {
  const nonce = b64url(random(16))
  return new Response(page.replace('<script>', `<script nonce="${nonce}">`), {
    headers: {
      ...headers, 'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'no-store',
      'Content-Security-Policy': `default-src 'none'; script-src 'nonce-${nonce}'; style-src 'unsafe-inline'; font-src 'self'; img-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'`,
    },
  })
}

// Its address until 2026-12-31. The landing moved for good; everything else
// still answers there: apps, extensions and passkeys from before use it.
const OLD_HOST = 'misalatv-api.edfortuny-66a.workers.dev'
// Google Search Console's proof that both addresses are ours, answered here
// because the static files drop ".html" with a redirect. Keep it for good
const GOOGLE_PROOF = 'googlecdcc0ceb90809d5d.html'
const landing = new Set(['/', '/download', '/apps', '/how-it-works', '/android-tv-to-trakt', '/netflix-to-trakt', '/prime-video-to-trakt', '/faq'])

export default {
  async fetch(req: Request, env: Env): Promise<Response> {
    const url = new URL(req.url)
    if (url.pathname === `/${GOOGLE_PROOF}`) return new Response(`google-site-verification: ${GOOGLE_PROOF}`, { headers: { 'content-type': 'text/html; charset=utf-8' } })
    // one address only: a passkey or a session made on www would not work without it
    const moved = url.hostname === OLD_HOST && landing.has(url.pathname) && (req.method === 'GET' || req.method === 'HEAD')
    if (moved || url.hostname === 'www.misala.tv' || (url.hostname === 'misala.tv' && url.protocol === 'http:')) {
      url.protocol = 'https:'
      url.hostname = 'misala.tv'
      return Response.redirect(url.href, 301)
    }
    if (url.pathname === '/health') {
      const db = await env.DB.prepare('SELECT count(*) AS n FROM sqlite_master WHERE type = ?').bind('table').first<{ n: number }>()
      return Response.json({ ok: true, service: 'misalatv-api', tables: db?.n ?? 0 })
    }
    if (url.pathname === '/account' && req.method === 'GET') return accountPage()
    if (url.pathname === '/tvdb/runtime' && req.method === 'GET') {
      const res = await tvdbRuntime(req, env, url)
      for (const [k, v] of Object.entries(headers)) res.headers.set(k, v)
      return res
    }
    if (url.pathname === '/connector/relay') return relayConnector(req, env, url)
    if (url.pathname.startsWith('/b/') || url.pathname.startsWith('/p/')) {
      // the browser extension and the phone's widget away from home: their
      // own calls only, token-checked by MiSalaTV
      const res = await (url.pathname.startsWith('/b/') ? relayBrowser : relayPhone)(req, env, url)
      const out = new Response(res.body, res)
      for (const [k, v] of Object.entries(headers)) out.headers.set(k, v)
      out.headers.set('Cache-Control', 'no-store')
      return out
    }
    if (url.pathname.startsWith('/c/')) {
      // your MiSalaTV's own dashboard; writes only from this site (as everywhere)
      if (req.method !== 'GET' && req.method !== 'HEAD' && req.headers.get('Origin') !== url.origin) return Response.json({ error: 'not from this site' }, { status: 403 })
      const res = await relayDashboard(req, env, url)
      if (res.status === 101 || res.status === 302) return res
      const out = new Response(res.body, res)
      for (const [k, v] of Object.entries(headers)) out.headers.set(k, v)
      return out
    }
    const key = `${req.method} ${url.pathname}`
    // the connector's own calls: no cookies, it proves itself by its key or secret
    const fromConnector = connectorRoutes[key]
    const route = fromConnector ?? routes[key] ?? pageRoutes[key]
    if (!route) {
      if (req.method !== 'GET' && req.method !== 'HEAD') return new Response('not found', { status: 404 })
      const res = await env.ASSETS.fetch(req)
      const out = new Response(res.body, res)
      for (const [k, v] of Object.entries(headers)) out.headers.set(k, v)
      return out
    }
    if (!fromConnector && !sameSite(req, url)) return Response.json({ error: 'not from this site' }, { status: 403 })
    for (const [limit, scope] of limits[key] ?? []) {
      if (!(await allow(env, limit, scope === 'all' ? 'all' : `${key}:${scope}:${client(req)}`))) return tooMany()
    }
    const res = await route(req, env, url)
    for (const [k, v] of Object.entries(headers)) res.headers.set(k, v)
    res.headers.set('Cache-Control', 'no-store')
    return res
  },
} satisfies ExportedHandler<Env>
