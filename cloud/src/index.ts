// MiSalaTV's cloud API: accounts (passkeys and sign-in links) and linking connectors; the relay
// comes next (docs/plan-etapa-2.md). The history itself never comes
// here: it stays in each home's connector.
import { DurableObject } from 'cloudflare:workers'
import { routes, sameSite } from './auth'
import { connectorRoutes, pageRoutes } from './link'
import { page } from './page'

export interface Env {
  DB: D1Database
  RELAY: DurableObjectNamespace<Relay>
  RESEND_API_KEY?: string // secret
  MAIL_FROM?: string // "MiSalaTV <no-reply@misala.tv>"; Resend's test sender if empty
}

const headers = {
  'X-Content-Type-Options': 'nosniff',
  'Referrer-Policy': 'same-origin',
  'X-Frame-Options': 'DENY',
}

export default {
  async fetch(req: Request, env: Env): Promise<Response> {
    const url = new URL(req.url)
    if (url.pathname === '/health') {
      const db = await env.DB.prepare('SELECT count(*) AS n FROM sqlite_master WHERE type = ?').bind('table').first<{ n: number }>()
      return Response.json({ ok: true, service: 'misalatv-api', tables: db?.n ?? 0 })
    }
    if (url.pathname === '/' && req.method === 'GET') {
      return new Response(page, { headers: { ...headers, 'Content-Type': 'text/html; charset=utf-8', 'Cache-Control': 'no-store' } })
    }
    const key = `${req.method} ${url.pathname}`
    // the connector's own calls: no cookies, it proves itself by its key or secret
    const fromConnector = connectorRoutes[key]
    const route = fromConnector ?? routes[key] ?? pageRoutes[key]
    if (!route) return new Response('not found', { status: 404 })
    if (!fromConnector && !sameSite(req, url)) return Response.json({ error: 'not from this site' }, { status: 403 })
    const res = await route(req, env, url)
    for (const [k, v] of Object.entries(headers)) res.headers.set(k, v)
    res.headers.set('Cache-Control', 'no-store')
    return res
  },
} satisfies ExportedHandler<Env>

/** Relay: one per connector. The connector keeps an outgoing WebSocket open
 * to it (hibernating while quiet), and the dashboard's requests go through
 * it. Phase 4; for now it refuses everything. */
export class Relay extends DurableObject<Env> {
  async fetch(_req: Request): Promise<Response> {
    return new Response('relay not open yet', { status: 501 })
  }
}
