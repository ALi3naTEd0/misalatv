// Uploads the Chrome build to the Chrome Web Store and submits it for
// review (Chrome Web Store API V2, with a service account), from the
// release workflow. Usage: node cws-publish.mjs <zip>
// Env: CWS_SERVICE_ACCOUNT (the service account's JSON key), CWS_PUBLISHER_ID.
// The service account is added once in the developer dashboard → Account.
import { createSign } from 'node:crypto'
import { readFileSync } from 'node:fs'

const ITEM = 'npeodimajnbbafihhmaddnoeoofninfj'
const zip = process.argv[2]
const sa = JSON.parse(process.env.CWS_SERVICE_ACCOUNT)
const publisher = process.env.CWS_PUBLISHER_ID
const base = `https://chromewebstore.googleapis.com/v2/publishers/${publisher}/items/${ITEM}`

const b64 = (s) => Buffer.from(s).toString('base64url')
const now = Math.floor(Date.now() / 1000)
const unsigned = b64(JSON.stringify({ alg: 'RS256', typ: 'JWT' })) + '.' +
  b64(JSON.stringify({ iss: sa.client_email, scope: 'https://www.googleapis.com/auth/chromewebstore', aud: sa.token_uri, iat: now, exp: now + 3600 }))
const jwt = unsigned + '.' + createSign('RSA-SHA256').update(unsigned).sign(sa.private_key, 'base64url')
const tr = await fetch(sa.token_uri, {
  method: 'POST',
  headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
  body: new URLSearchParams({ grant_type: 'urn:ietf:params:oauth:grant-type:jwt-bearer', assertion: jwt }),
})
if (!tr.ok) throw new Error(`token: ${tr.status} ${await tr.text()}`)
const auth = { Authorization: `Bearer ${(await tr.json()).access_token}` }

async function call(method, url, body) {
  const r = await fetch(url, { method, headers: auth, body })
  const t = await r.text()
  if (!r.ok) throw new Error(`${method} ${url.split('/items/')[1]}: ${r.status} ${t}`)
  return t ? JSON.parse(t) : {}
}

let up = await call('POST', `https://chromewebstore.googleapis.com/upload/v2/publishers/${publisher}/items/${ITEM}:upload`, readFileSync(zip))
console.log('upload:', up.uploadState ?? JSON.stringify(up))
for (let i = 0; i < 30 && up.uploadState === 'IN_PROGRESS'; i++) {
  await new Promise((r) => setTimeout(r, 5000))
  up = await call('GET', `${base}:fetchStatus`)
  up.uploadState = up.lastAsyncUploadState ?? up.uploadState
  console.log('upload:', up.uploadState)
}
if (up.uploadState && up.uploadState !== 'SUCCEEDED' && up.uploadState !== 'SUCCESS') throw new Error('upload did not finish: ' + JSON.stringify(up))
const pub = await call('POST', `${base}:publish`)
console.log('submitted for review:', JSON.stringify(pub))
