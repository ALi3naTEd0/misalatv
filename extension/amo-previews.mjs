// Puts the store screenshots in the Firefox Add-ons listing, in order, and
// takes the old ones out once the new ones are up (add-ons API v5).
// Usage: node amo-previews.mjs (the firefox-screenshots workflow runs it)
// Env: AMO_JWT_ISSUER, AMO_JWT_SECRET (Developer Hub → Manage API Keys).
import { createHmac, randomUUID } from 'node:crypto'
import { readFileSync } from 'node:fs'

const shots = [
  ['screenshot.png', 'What you watch in the browser, in your history'],
  ['screenshot-history.png', 'One history, every screen'],
  ['screenshot-quality.png', 'Now playing, as it plays'],
  ['screenshot-link.png', 'Linked in one click'],
  ['screenshot-private.png', 'Your history stays at home'],
]
const base = 'https://addons.mozilla.org/api/v5/addons/addon/misalatv/'
const { AMO_JWT_ISSUER: iss, AMO_JWT_SECRET: secret } = process.env
if (!iss || !secret) throw new Error('AMO_JWT_ISSUER and AMO_JWT_SECRET are needed')

const b64 = (o) => Buffer.from(JSON.stringify(o)).toString('base64url')
function jwt() {
  const iat = Math.floor(Date.now() / 1000)
  const unsigned = `${b64({ alg: 'HS256', typ: 'JWT' })}.${b64({ iss, jti: randomUUID(), iat, exp: iat + 60 })}`
  return `${unsigned}.${createHmac('sha256', secret).update(unsigned).digest('base64url')}`
}

async function call(method, path, body) {
  const headers = { Authorization: `JWT ${jwt()}` }
  if (body && !(body instanceof FormData)) {
    headers['Content-Type'] = 'application/json'
    body = JSON.stringify(body)
  }
  const r = await fetch(base + path, { method, headers, body })
  const t = await r.text()
  if (!r.ok) throw new Error(`${method} ${path || 'addon'}: ${r.status} ${t.slice(0, 500)}`)
  return t ? JSON.parse(t) : {}
}

const old = (await call('GET', '')).previews ?? []
for (const [i, [file, caption]] of shots.entries()) {
  const form = new FormData()
  form.set('image', new File([readFileSync(new URL(`store/${file}`, import.meta.url))], file, { type: 'image/png' }))
  form.set('position', String(i))
  const p = await call('POST', 'previews/', form)
  await call('PATCH', `previews/${p.id}/`, { caption: { 'en-US': caption } })
  console.log(`${i + 1}. ${file}`)
}
for (const p of old) {
  await call('DELETE', `previews/${p.id}/`)
  console.log('removed the old one', p.id)
}
