// The small part of CBOR (RFC 8949) WebAuthn needs: attestation objects and
// COSE keys. Returns the value and where it ended, so a COSE key inside the
// authenticator data can be cut out as it came.
export type CBOR = number | bigint | boolean | null | undefined | string | Uint8Array | CBOR[] | Map<CBOR, CBOR>

export function decode(b: Uint8Array, at = 0, deep = 0): [CBOR, number] {
  if (deep > 8) throw new Error('cbor: nested deeper than WebAuthn does')
  if (at >= b.length) throw new Error('cbor: short')
  const first = b[at++]
  const major = first >> 5
  const info = first & 0x1f
  let n: number
  if (info < 24) n = info
  else if (info === 24) n = b[at++]
  else if (info === 25) { n = (b[at] << 8) | b[at + 1]; at += 2 }
  else if (info === 26) { n = ((b[at] << 24) >>> 0) + (b[at + 1] << 16) + (b[at + 2] << 8) + b[at + 3]; at += 4 }
  else if (info === 27) {
    const hi = ((b[at] << 24) >>> 0) + (b[at + 1] << 16) + (b[at + 2] << 8) + b[at + 3]
    const lo = ((b[at + 4] << 24) >>> 0) + (b[at + 5] << 16) + (b[at + 6] << 8) + b[at + 7]
    n = hi * 2 ** 32 + lo
    at += 8
  } else throw new Error('cbor: indefinite lengths are not used by WebAuthn')
  switch (major) {
    case 0: return [n, at]
    case 1: return [-1 - n, at]
    case 2: if (at + n > b.length) throw new Error('cbor: short'); return [b.slice(at, at + n), at + n]
    case 3: if (at + n > b.length) throw new Error('cbor: short'); return [new TextDecoder().decode(b.slice(at, at + n)), at + n]
    case 4: {
      const out: CBOR[] = []
      for (let i = 0; i < n; i++) { const [v, next] = decode(b, at, deep + 1); out.push(v); at = next }
      return [out, at]
    }
    case 5: {
      const out = new Map<CBOR, CBOR>()
      for (let i = 0; i < n; i++) {
        const [k, a] = decode(b, at, deep + 1)
        const [v, c] = decode(b, a, deep + 1)
        out.set(k, v)
        at = c
      }
      return [out, at]
    }
    case 6: return decode(b, at, deep + 1) // a tag: its value
    case 7:
      if (info === 20) return [false, at]
      if (info === 21) return [true, at]
      if (info === 22) return [null, at]
      if (info === 23) return [undefined, at]
      throw new Error('cbor: floats are not used by WebAuthn')
  }
  throw new Error('cbor: bad item')
}
