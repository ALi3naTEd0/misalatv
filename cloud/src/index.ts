// MiSalaTV's cloud API. Phase 1: the skeleton (health, the relay's class).
// Accounts, linking and relaying come in the next phases (docs/plan-etapa-2.md).
import { DurableObject } from 'cloudflare:workers'

export interface Env {
  DB: D1Database
  RELAY: DurableObjectNamespace<Relay>
}

export default {
  async fetch(req: Request, env: Env): Promise<Response> {
    const url = new URL(req.url)
    if (url.pathname === '/health') {
      const db = await env.DB.prepare('SELECT count(*) AS n FROM sqlite_master WHERE type = ?').bind('table').first<{ n: number }>()
      return Response.json({ ok: true, service: 'misalatv-api', tables: db?.n ?? 0 })
    }
    return new Response('not found', { status: 404 })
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
