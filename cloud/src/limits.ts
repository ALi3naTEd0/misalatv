// How often one address may ask for the things anyone can ask for without
// an account: emails (each one costs and lands in someone's inbox), new
// link codes, passkey challenges and guesses at a code. Workers' own rate
// limiting, counted per Cloudflare location: a ceiling, not an exact count.
import type { Env } from './index'

export type Limit = 'LIMIT_EMAIL' | 'LIMIT_EMAIL_ALL' | 'LIMIT_AUTH' | 'LIMIT_LINK' | 'LIMIT_CODE'

/** Who is asking: the client's address (an IPv6 /64, as one home gets a whole one). */
export function client(req: Request): string {
  const ip = req.headers.get('CF-Connecting-IP') ?? 'unknown'
  return ip.includes(':') ? ip.split(':').slice(0, 4).join(':') : ip
}

/** False when key has asked too often this minute. Without the binding
 * (wrangler dev without it) nothing is limited. */
export async function allow(env: Env, limit: Limit, key: string): Promise<boolean> {
  const l = env[limit]
  if (!l) return true
  const { success } = await l.limit({ key })
  return success
}

export function tooMany(): Response {
  return Response.json({ error: 'Too many tries: wait a minute and try again' }, { status: 429, headers: { 'Retry-After': '60' } })
}
