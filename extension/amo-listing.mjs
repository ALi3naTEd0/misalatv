// Puts the texts of store/firefox-listing.md, the logo and the store
// screenshots in the Firefox Add-ons listing, in
// order, and takes the old screenshots out once the new ones are up (add-ons
// API v5). The listing does not take the logo from the extension's manifest.
// Usage: node amo-listing.mjs (the firefox-listing workflow runs it)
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
if ((!iss || !secret) && !process.argv.includes('--show')) throw new Error('AMO_JWT_ISSUER and AMO_JWT_SECRET are needed')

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

const previews = async () => (await call('GET', '')).previews ?? []

const png = (file) => new File([readFileSync(new URL(`store/${file}`, import.meta.url))], file, { type: 'image/png' })

const md = readFileSync(new URL('store/firefox-listing.md', import.meta.url), 'utf8')
const block = (name) => {
  const m = md.match(new RegExp(`\\*\\*${name}\\*\\*\\n\\n\`\`\`\\n([\\s\\S]*?)\\n\`\`\``))
  if (!m) throw new Error(`no ${name} in firefox-listing.md`)
  return m[1]
}
const link = (name) => md.match(new RegExp(`\\*\\*${name}:\\*\\* (\\S+)`))[1]
const texts = {
  // the listing keeps its own name: a new version's manifest does not change it
  name: { 'en-US': JSON.parse(readFileSync(new URL('manifest.json', import.meta.url), 'utf8')).name },
  summary: { 'en-US': block('Summary') },
  description: { 'en-US': block('Description') },
  homepage: { 'en-US': link('Homepage') },
  support_url: { 'en-US': link('Support site') },
}
if (process.argv.includes('--show')) { console.log(texts); process.exit() }
await call('PATCH', '', texts)
console.log('texts')

const logo = new FormData()
logo.set('icon', png('icon-128.png'))
await call('PATCH', '', logo)
console.log('logo')

const old = await previews()
const ids = []
for (const [i, [file]] of shots.entries()) {
  const form = new FormData()
  form.set('image', png(file))
  form.set('position', String(i))
  ids.push((await call('POST', 'previews/', form)).id)
  console.log(`${i + 1}. ${file}`)
}
for (const p of old) {
  await call('DELETE', `previews/${p.id}/`)
  console.log('removed the old one', p.id)
}
// Mozilla resizes each image after taking it, and that loses a caption put
// before it is done: put them until they all stay.
const want = new Map(ids.map((id, i) => [id, shots[i][1]]))
for (let n = 0; ; n++) {
  await new Promise((r) => setTimeout(r, 10_000))
  const left = (await previews()).filter((p) => want.has(p.id) && p.caption?.['en-US'] !== want.get(p.id))
  if (!left.length) break
  if (n === 12) throw new Error(`the captions of ${left.length} screenshots did not stay`)
  for (const p of left) await call('PATCH', `previews/${p.id}/`, { caption: { 'en-US': want.get(p.id) } })
}
console.log('captions: all there')
