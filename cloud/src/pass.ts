// Passes for the relay. When you open your MiSalaTV through misala.tv, the
// part that checks your account signs a short pass for that one request
// (which MiSalaTV, which account, method, path, a minute to live), and your
// MiSalaTV answers relayed requests only with a valid pass. The relay in
// between only carries them: it cannot make them up without this key.
import { b64url, fromB64url } from './b64'
import type { Env } from './index'

const PASS_MS = 60_000

let key: Promise<CryptoKey> | undefined

export async function makePass(env: Env, connector: string, user: string, method: string, path: string): Promise<string | undefined> {
  if (!env.PASS_KEY) return undefined
  key ??= crypto.subtle.importKey('pkcs8', fromB64url(env.PASS_KEY), { name: 'Ed25519' }, false, ['sign'])
  const payload = b64url(new TextEncoder().encode(JSON.stringify({ c: connector, u: user, m: method, p: path, exp: Date.now() + PASS_MS })))
  const sig = await crypto.subtle.sign({ name: 'Ed25519' }, await key, new TextEncoder().encode(payload))
  return `${payload}.${b64url(sig)}`
}
