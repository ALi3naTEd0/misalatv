// The relay: one Durable Object per linked MiSalaTV. MiSalaTV keeps an
// outgoing WebSocket open to it (hibernating while quiet, so idle time is
// not billed), and the dashboard's requests from misala.tv ride on it:
// /c/<id>/... → the connector's own dashboard and API, as if opened at home.
// Nothing is stored here; requests and answers only pass through.
import { DurableObject } from 'cloudflare:workers'
import { b64url, fromB64url } from './b64'
import type { Env } from './index'

const ANSWER_MS = 25_000
const MAX_BODY = 8 << 20

// what goes to MiSalaTV and back: never cookies
const REQ_HEADERS = ['accept', 'content-type', 'if-none-match']
const RES_HEADERS = ['content-type', 'cache-control', 'content-disposition', 'etag', 'last-modified', 'x-misalatv-pair']

interface Answer { id: string; status: number; headers: Record<string, string>; body: string }

export class Relay extends DurableObject<Env> {
  private pending = new Map<string, (a: Answer) => void>()

  constructor(ctx: DurableObjectState, env: Env) {
    super(ctx, env)
    // keep-alives are answered without waking the object
    ctx.setWebSocketAutoResponse(new WebSocketRequestResponsePair('ping', 'pong'))
  }

  async fetch(req: Request): Promise<Response> {
    if (req.headers.get('X-Relay-Role') === 'connector') return this.accept()
    return this.forward(req)
  }

  /** MiSalaTV connecting (already checked by its signature). A new
   * connection replaces an old one (a restart, a new network). */
  private accept(): Response {
    const olds = this.ctx.getWebSockets('connector')
    for (const old of olds) old.close(1000, 'replaced')
    const pair = new WebSocketPair()
    this.ctx.acceptWebSocket(pair[1], ['connector'])
    console.log('relay: connector in', { replaced: olds.length })
    return new Response(null, { status: 101, webSocket: pair[0] })
  }

  /** A dashboard request (the account was checked): sent to MiSalaTV, and
   * its answer back. */
  private async forward(req: Request): Promise<Response> {
    const sockets = this.ctx.getWebSockets('connector')
    const ws = sockets.find(w => w.readyState === WebSocket.OPEN) ?? sockets[0]
    if (!ws) { console.log('relay: no connector socket'); return offline() }
    const url = new URL(req.url)
    const path = (req.headers.get('X-Relay-Path') ?? '/') + url.search
    const body = req.method === 'GET' || req.method === 'HEAD' ? new Uint8Array() : new Uint8Array(await req.arrayBuffer())
    if (body.length > MAX_BODY) return new Response('too large', { status: 413 })
    const headers: Record<string, string> = {}
    for (const h of REQ_HEADERS) {
      const v = req.headers.get(h)
      if (v) headers[h] = v
    }
    if (req.headers.get('X-Relay-Browser') === '1') {
      // the extension away from home: MiSalaTV lets only its calls in, and
      // its token says which browser it is
      headers['x-misalatv-relay'] = 'browser'
      const auth = req.headers.get('X-Relay-Authorization')
      if (auth) headers['authorization'] = auth
      const ua = req.headers.get('user-agent')
      if (ua) headers['user-agent'] = ua
    }
    const id = crypto.randomUUID()
    const answer = new Promise<Answer | undefined>(resolve => {
      this.pending.set(id, resolve)
      setTimeout(() => { this.pending.delete(id); resolve(undefined) }, ANSWER_MS)
    })
    try {
      ws.send(JSON.stringify({ id, method: req.method, path, headers, body: b64url(body) }))
    } catch (e) {
      console.log('relay: send failed', String(e), ws.readyState)
      this.pending.delete(id)
      return offline()
    }
    const a = await answer
    if (!a) return new Response('Your MiSalaTV did not answer in time', { status: 504 })
    const out = new Headers()
    for (const h of RES_HEADERS) if (a.headers[h]) out.set(h, a.headers[h])
    return new Response(a.status === 204 || a.status === 304 ? null : fromB64url(a.body), { status: a.status, headers: out })
  }

  async webSocketMessage(_ws: WebSocket, msg: string | ArrayBuffer) {
    if (typeof msg !== 'string') return
    let a: Answer
    try { a = JSON.parse(msg) } catch { return }
    const done = this.pending.get(a.id)
    if (done) { this.pending.delete(a.id); done(a) }
  }

  async webSocketError(_ws: WebSocket, e: unknown) {
    console.log('relay: socket error', String(e))
  }

  async webSocketClose(ws: WebSocket, code: number, reason: string) {
    console.log('relay: connector out', { code, reason })
    try { ws.close(code, 'closing') } catch { /* already closed */ }
  }
}

function offline() {
  return new Response('Your MiSalaTV is offline: the computer running it is off, asleep or without internet.', {
    status: 503, headers: { 'Content-Type': 'text/plain; charset=utf-8' },
  })
}
