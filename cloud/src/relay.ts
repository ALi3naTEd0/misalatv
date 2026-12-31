// The relay: one Durable Object per linked MiSalaTV. MiSalaTV keeps an
// outgoing WebSocket open to it (hibernating while quiet, so idle time is
// not billed), and the dashboard's requests from misala.tv ride on it:
// /c/<id>/... → the connector's own dashboard and API, as if opened at home.
// Nothing is stored here; requests and answers only pass through.
import { DurableObject } from 'cloudflare:workers'
import { b64url, fromB64url } from './b64'
import type { Env } from './index'

const ANSWER_MS = 25_000
// MiSalaTV opens its connection again a few seconds after it drops (a reset
// on the way, a restart): a request that comes meanwhile waits for it
const RECONNECT_MS = 10_000
const MAX_BODY = 8 << 20

// what goes to MiSalaTV and back: never cookies
const REQ_HEADERS = ['accept', 'content-type', 'if-none-match']
const RES_HEADERS = ['content-type', 'cache-control', 'content-disposition', 'etag', 'last-modified', 'x-misalatv-pair']

interface Answer { id: string; status: number; headers: Record<string, string>; body: string; more?: boolean }

// a big answer (an export, a long history) comes in several messages, each
// under the WebSocket's size limit: the first has status and headers, every
// one a piece of the body, and all but the last say more
const MAX_ANSWER = 64 << 20

export class Relay extends DurableObject<Env> {
  private pending = new Map<string, (a: Answer, body: Uint8Array) => void>()
  private parts = new Map<string, { first: Answer; pieces: Uint8Array[]; size: number }>()
  private waiting = new Set<() => void>()
  private sentOn = new Map<string, WebSocket>()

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
    for (const old of olds) { old.close(1000, 'replaced'); this.dropped(old) }
    const pair = new WebSocketPair()
    this.ctx.acceptWebSocket(pair[1], ['connector'])
    console.log('relay: connector in', { replaced: olds.length })
    for (const w of this.waiting) w()
    this.waiting.clear()
    return new Response(null, { status: 101, webSocket: pair[0] })
  }

  /** A dashboard request (the account was checked): sent to MiSalaTV, and
   * its answer back. */
  private async forward(req: Request): Promise<Response> {
    const ws = this.connector() ?? await this.reconnected()
    if (!ws) { console.log('relay: no connector socket'); return offline('offline') }
    const url = new URL(req.url)
    const path = (req.headers.get('X-Relay-Path') ?? '/') + url.search
    const body = req.method === 'GET' || req.method === 'HEAD' ? new Uint8Array() : new Uint8Array(await req.arrayBuffer())
    if (body.length > MAX_BODY) return new Response('too large', { status: 413 })
    const headers: Record<string, string> = {}
    for (const h of REQ_HEADERS) {
      const v = req.headers.get(h)
      if (v) headers[h] = v
    }
    const pass = req.headers.get('X-Relay-Pass')
    if (pass) headers['x-misalatv-pass'] = pass
    if (req.headers.get('X-Relay-Browser') === '1') {
      // the extension away from home: MiSalaTV lets only its calls in, and
      // its token says which browser it is
      headers['x-misalatv-relay'] = 'browser'
      const auth = req.headers.get('X-Relay-Authorization')
      if (auth) headers['authorization'] = auth
      const ua = req.headers.get('user-agent')
      if (ua) headers['user-agent'] = ua
    } else if (req.headers.get('X-Relay-Phone') === '1') {
      // the phone's widget: two reads, with a key good only for them
      headers['x-misalatv-relay'] = 'phone'
      headers['authorization'] = req.headers.get('X-Relay-Authorization') ?? ''
    }
    const id = crypto.randomUUID()
    const answer = new Promise<{ a: Answer; body: Uint8Array } | 'gone' | undefined>(resolve => {
      this.pending.set(id, (a, body) => resolve(a.status < 0 ? 'gone' : { a, body }))
      setTimeout(() => { this.pending.delete(id); this.parts.delete(id); this.sentOn.delete(id); resolve(undefined) }, ANSWER_MS)
    })
    this.sentOn.set(id, ws)
    try {
      ws.send(JSON.stringify({ id, method: req.method, path, headers, body: b64url(body) }))
    } catch (e) {
      console.log('relay: send failed', String(e), ws.readyState)
      this.pending.delete(id)
      this.sentOn.delete(id)
      return offline('gone')
    }
    const got = await answer
    if (got === 'gone') return offline('gone')
    if (!got) return new Response('Your computer at home did not answer in time', { status: 504, headers: { [RELAY_STATE]: 'late' } })
    const { a, body: answerBody } = got
    if (a.status === 0) return new Response('That answer was too large to pass', { status: 502 })
    const out = new Headers()
    for (const h of RES_HEADERS) if (a.headers?.[h]) out.set(h, a.headers[h])
    return new Response(a.status === 204 || a.status === 304 ? null : answerBody, { status: a.status, headers: out })
  }

  async webSocketMessage(_ws: WebSocket, msg: string | ArrayBuffer) {
    if (typeof msg !== 'string') return
    let a: Answer
    try { a = JSON.parse(msg) } catch { return }
    const done = this.pending.get(a.id)
    if (!done) return
    let piece: Uint8Array
    try { piece = fromB64url(a.body ?? '') } catch { piece = new Uint8Array() }
    let p = this.parts.get(a.id)
    if (!p) { p = { first: a, pieces: [], size: 0 }; this.parts.set(a.id, p) }
    p.pieces.push(piece)
    p.size += piece.length
    if (p.size > MAX_ANSWER) { this.parts.delete(a.id); this.pending.delete(a.id); this.sentOn.delete(a.id); done({ ...p.first, status: 0 }, new Uint8Array()); return }
    if (a.more) return
    this.parts.delete(a.id)
    this.pending.delete(a.id)
    this.sentOn.delete(a.id)
    const body = new Uint8Array(p.size)
    let at = 0
    for (const x of p.pieces) { body.set(x, at); at += x.length }
    done(p.first, body)
  }

  async webSocketError(_ws: WebSocket, e: unknown) {
    console.log('relay: socket error', String(e))
  }

  async webSocketClose(ws: WebSocket, code: number, reason: string) {
    console.log('relay: connector out', { code, reason })
    try { ws.close(code, 'closing') } catch { /* already closed */ }
    this.dropped(ws)
  }

  /** What was sent on a connection that is gone gets no answer: say so
   * now, not after ANSWER_MS. */
  private dropped(ws: WebSocket) {
    for (const [id, on] of this.sentOn) {
      if (on !== ws) continue
      const done = this.pending.get(id)
      this.sentOn.delete(id)
      this.pending.delete(id)
      this.parts.delete(id)
      done?.({ id, status: -1, headers: {}, body: '' }, new Uint8Array())
    }
  }

  /** MiSalaTV's open connection, if it has one. */
  private connector(): WebSocket | undefined {
    return this.ctx.getWebSockets('connector').find(w => w.readyState === WebSocket.OPEN)
  }

  /** Waits a little for MiSalaTV to connect again. */
  private reconnected(): Promise<WebSocket | undefined> {
    return new Promise(resolve => {
      const done = () => { clearTimeout(t); this.waiting.delete(done); resolve(this.connector()) }
      const t = setTimeout(done, RECONNECT_MS)
      this.waiting.add(done)
    })
  }
}

/** Why an answer is the relay's own and not MiSalaTV's (whose headers pass
 * by RES_HEADERS, so it cannot set this): offline, gone (its connection
 * dropped with the request on it) or late. For relayDashboard only. */
export const RELAY_STATE = 'X-Relay-State'

function offline(state: 'offline' | 'gone') {
  return new Response('Your dashboard is offline: the computer running misala.tv is off, asleep or without internet.', {
    status: 503, headers: { 'Content-Type': 'text/plain; charset=utf-8', [RELAY_STATE]: state },
  })
}
