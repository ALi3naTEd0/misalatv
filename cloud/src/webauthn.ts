// Passkeys (WebAuthn level 2), checked with the Workers' own WebCrypto: no
// attestation (the passkey's maker does not matter, only that it is the
// same passkey every time), user presence required, user verification
// (fingerprint, face, PIN) asked for when the device has it.
import { b64url, equal, fromB64url, sha256 } from './b64'
import { decode, type CBOR } from './cbor'

/** Signature algorithms offered, best first: ES256, Ed25519, RS256. */
export const ALGS = [-7, -8, -257]

export interface Expected {
  challenge: string // base64url
  origin: string // https://host
  rpId: string // host
}

export interface AuthData {
  rpIdHash: Uint8Array
  flags: number
  counter: number
  credentialId?: Uint8Array
  publicKey?: Uint8Array // COSE, as it came
}

const UP = 0x01 // user present
const AT = 0x40 // attested credential data follows

export function parseAuthData(b: Uint8Array): AuthData {
  if (b.length < 37) throw new Error('authenticator data too short')
  const out: AuthData = {
    rpIdHash: b.slice(0, 32),
    flags: b[32],
    counter: ((b[33] << 24) >>> 0) + (b[34] << 16) + (b[35] << 8) + b[36],
  }
  if (out.flags & AT) {
    let at = 37 + 16 // aaguid
    const len = (b[at] << 8) | b[at + 1]
    at += 2
    out.credentialId = b.slice(at, at + len)
    at += len
    const [, end] = decode(b, at)
    out.publicKey = b.slice(at, end)
  }
  return out
}

async function checkClient(clientDataJSON: string, type: string, want: Expected): Promise<Uint8Array> {
  const raw = fromB64url(clientDataJSON)
  const cd = JSON.parse(new TextDecoder().decode(raw)) as { type?: string; challenge?: string; origin?: string; crossOrigin?: boolean }
  if (cd.type !== type) throw new Error('wrong ceremony')
  if (cd.challenge !== want.challenge) throw new Error('wrong challenge')
  if (cd.origin !== want.origin) throw new Error(`wrong origin ${cd.origin}`)
  if (cd.crossOrigin) throw new Error('cross-origin')
  return raw
}

async function checkAuthData(ad: AuthData, want: Expected) {
  if (!equal(ad.rpIdHash, await sha256(want.rpId))) throw new Error('passkey for another site')
  if (!(ad.flags & UP)) throw new Error('nobody was present')
}

export interface NewPasskey { id: string; publicKey: string; counter: number }

/** A passkey just created: what to store about it. */
export async function verifyRegistration(cred: { id: string; response: { clientDataJSON: string; attestationObject: string } }, want: Expected): Promise<NewPasskey> {
  await checkClient(cred.response.clientDataJSON, 'webauthn.create', want)
  const [att] = decode(fromB64url(cred.response.attestationObject))
  if (!(att instanceof Map)) throw new Error('bad attestation')
  const authData = att.get('authData')
  if (!(authData instanceof Uint8Array)) throw new Error('bad attestation')
  const ad = parseAuthData(authData)
  await checkAuthData(ad, want)
  if (!ad.credentialId || !ad.publicKey) throw new Error('no passkey in the answer')
  if (b64url(ad.credentialId) !== cred.id) throw new Error('passkey id mismatch')
  await importKey(ad.publicKey) // one we can check later
  return { id: cred.id, publicKey: b64url(ad.publicKey), counter: ad.counter }
}

/** A passkey used to sign in: checks its signature; returns the new counter. */
export async function verifyAssertion(
  cred: { response: { clientDataJSON: string; authenticatorData: string; signature: string } },
  publicKey: string, storedCounter: number, want: Expected,
): Promise<number> {
  const client = await checkClient(cred.response.clientDataJSON, 'webauthn.get', want)
  const adRaw = fromB64url(cred.response.authenticatorData)
  const ad = parseAuthData(adRaw)
  await checkAuthData(ad, want)
  const signed = new Uint8Array(adRaw.length + 32)
  signed.set(adRaw)
  signed.set(await sha256(client), adRaw.length)
  const { key, alg } = await importKey(fromB64url(publicKey))
  let sig = fromB64url(cred.response.signature)
  if (alg === -7) sig = derToRaw(sig)
  const params = alg === -7 ? { name: 'ECDSA', hash: 'SHA-256' } : alg === -8 ? { name: 'Ed25519' } : { name: 'RSASSA-PKCS1-v1_5' }
  if (!(await crypto.subtle.verify(params, key, sig, signed))) throw new Error('bad signature')
  // a counter that goes back means a copied passkey (most synced ones stay at 0)
  if (ad.counter !== 0 || storedCounter !== 0) {
    if (ad.counter <= storedCounter) throw new Error('passkey counter went back')
  }
  return ad.counter
}

function num(m: Map<CBOR, CBOR>, k: number): number {
  const v = m.get(k)
  if (typeof v !== 'number') throw new Error('bad key')
  return v
}
function bytes(m: Map<CBOR, CBOR>, k: number): Uint8Array {
  const v = m.get(k)
  if (!(v instanceof Uint8Array)) throw new Error('bad key')
  return v
}

/** A COSE public key as a WebCrypto key. */
export async function importKey(cose: Uint8Array): Promise<{ key: CryptoKey; alg: number }> {
  const [m] = decode(cose)
  if (!(m instanceof Map)) throw new Error('bad key')
  const kty = num(m, 1)
  const alg = num(m, 3)
  if (kty === 2 && alg === -7) {
    if (num(m, -1) !== 1) throw new Error('only P-256')
    const raw = new Uint8Array(65)
    raw[0] = 4
    raw.set(bytes(m, -2), 1)
    raw.set(bytes(m, -3), 33)
    return { key: await crypto.subtle.importKey('raw', raw, { name: 'ECDSA', namedCurve: 'P-256' }, false, ['verify']), alg }
  }
  if (kty === 1 && alg === -8) {
    return { key: await crypto.subtle.importKey('raw', bytes(m, -2), { name: 'Ed25519' }, false, ['verify']), alg }
  }
  if (kty === 3 && alg === -257) {
    const jwk = { kty: 'RSA', n: b64url(bytes(m, -1)), e: b64url(bytes(m, -2)), alg: 'RS256', ext: true }
    return { key: await crypto.subtle.importKey('jwk', jwk, { name: 'RSASSA-PKCS1-v1_5', hash: 'SHA-256' }, false, ['verify']), alg }
  }
  throw new Error(`unsupported passkey algorithm ${alg}`)
}

/** ECDSA signatures come DER-encoded; WebCrypto wants r and s side by side. */
export function derToRaw(der: Uint8Array): Uint8Array {
  if (der[0] !== 0x30) throw new Error('bad signature')
  let at = 2
  if (der[1] & 0x80) at = 2 + (der[1] & 0x7f)
  const part = () => {
    if (der[at] !== 0x02) throw new Error('bad signature')
    const len = der[at + 1]
    let v = der.slice(at + 2, at + 2 + len)
    at += 2 + len
    while (v.length > 32 && v[0] === 0) v = v.slice(1)
    const out = new Uint8Array(32)
    out.set(v, 32 - v.length)
    return out
  }
  const raw = new Uint8Array(64)
  raw.set(part(), 0)
  raw.set(part(), 32)
  return raw
}
