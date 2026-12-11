// The account page, at /account:
// create an account, sign in, add or remove passkeys, link and open your homes.
export const page = `<!doctype html>
<html lang="en"><head>
<meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>MiSalaTV account</title>
<style>
  :root { color-scheme: dark; --accent: #2dd4bf; }
  body { margin: 0; min-height: 100vh; display: grid; place-items: center; background: #0e0f12; color: #e8e8ea; font: 16px/1.5 system-ui, sans-serif; }
  main { width: min(420px, 100% - 40px); display: flex; flex-direction: column; gap: 14px; }
  h1 { margin: 0; font-size: 28px; }
  p { margin: 0; color: #a9abb3; }
  input { min-height: 46px; padding: 0 14px; border-radius: 11px; border: 1px solid #2e323b; background: #16181d; color: inherit; font-size: 16px; }
  button { min-height: 46px; border-radius: 11px; border: 0; font-weight: 700; font-size: 15px; cursor: pointer; }
  .primary { background: var(--accent); color: #0e0f12; }
  .ghost { background: none; border: 1px solid #2e323b; color: #c9cbd2; }
  .or { text-align: center; color: #6c6f78; font-size: 13px; }
  .err { color: #ff8a80; }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  li { display: flex; gap: 10px; align-items: center; padding: 10px 12px; border-radius: 10px; background: #16181d; font-size: 14px; }
  li span { flex: 1; } li small { color: #6c6f78; }
  li button, li a.primary { min-height: 32px; padding: 0 10px; font-size: 13px; }
  li a.primary { display: inline-flex; align-items: center; border-radius: 9px; font-weight: 700; text-decoration: none; }
  [hidden] { display: none !important; }
</style></head>
<body><main>
  <h1><a href="/" style="color:inherit;text-decoration:none">MiSalaTV</a></h1>
  <section id="out">
    <p>Your account on MiSalaTV: so this page knows which home's MiSalaTV is yours. What you watch stays at home.</p>
    <p style="margin-top:14px"></p>
    <div style="display:flex;flex-direction:column;gap:10px">
      <button class="primary" id="signin">Sign in with a passkey</button>
      <div class="or">or create an account</div>
      <input id="email" type="email" autocomplete="username webauthn" placeholder="Your email">
      <button class="ghost" id="create">Create account</button>
      <p id="nopk" hidden style="font-size:13px">This browser cannot keep a passkey on this device (Firefox and Zen on Linux cannot). Once in, you can sign in again with a link by email; or open this page on your phone and add a passkey there.</p>
      <p style="font-size:13px;color:#6c6f78">Create account sends a link to your email: open it and you are in. Then add a passkey to come back with your fingerprint or face.</p>
      <div class="or">no passkey on this device?</div>
      <button class="ghost" id="mail">Email me a sign-in link</button>
    </div>
  </section>
  <section id="link" hidden style="display:flex;flex-direction:column;gap:12px">
    <p>Sign in to MiSalaTV with the link from your email.</p>
    <button class="primary" id="uselink">Sign in</button>
  </section>
  <section id="in" hidden style="display:flex;flex-direction:column;gap:12px">
    <p>Signed in as <b id="who"></b> <small id="unverified" style="color:#6c6f78"></small></p>
    <p id="nokey" hidden style="color:var(--accent)">Add a passkey on this device to sign in here next time with your fingerprint or face.</p>
    <p style="font-size:13px">Your passkeys (each device you can sign in from):</p>
    <ul id="keys"></ul>
    <p id="nokeys" hidden style="font-size:13px">No passkeys yet: you came in with an email link. On your phone, open this page, sign in with a link and add one there, to come in next time with your fingerprint or face.</p>
    <h2 style="font-size:18px;margin:10px 0 0">Your homes</h2>
    <ul id="homes"></ul>
    <p id="nohomes" style="font-size:13px">No MiSalaTV linked yet. On the computer running it: Settings → misala.tv → Connect to misala.tv, and type here the code it shows.</p>
    <div style="display:flex;gap:8px">
      <input id="code" placeholder="Code from MiSalaTV" autocomplete="off" autocapitalize="characters" maxlength="8" style="flex:1;text-transform:uppercase;letter-spacing:0.15em">
      <button class="primary" id="claim" style="padding:0 18px">Link</button>
    </div>
    <p style="font-size:13px;color:#6c6f78">Open shows your MiSalaTV from anywhere, mobile data too, while the computer running it is on.</p>
    <button class="ghost" id="add">Add a passkey on this device</button>
    <button class="ghost" id="logout">Sign out</button>
    <button class="ghost" id="logoutall">Sign out everywhere</button>
  </section>
  <p id="msg"></p>
  <p class="err" id="err"></p>
</main>
<script>
const $ = id => document.getElementById(id)
const b64 = b => btoa(String.fromCharCode(...new Uint8Array(b))).replace(/\\+/g, '-').replace(/\\//g, '_').replace(/=+$/, '')
const unb64 = s => Uint8Array.from(atob(s.replace(/-/g, '+').replace(/_/g, '/') + '==='.slice((s.length + 3) % 4)), c => c.charCodeAt(0))
async function post(path, body, method = 'POST') {
  const r = await fetch(path, { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body ?? {}) })
  const j = await r.json().catch(() => ({}))
  if (!r.ok) throw new Error(j.error || r.statusText)
  return j
}
function device() {
  const ua = navigator.userAgent
  const os = /iPhone|iPad/.test(ua) ? 'iPhone' : /Android/.test(ua) ? 'Android' : /Mac/.test(ua) ? 'Mac' : /Windows/.test(ua) ? 'Windows' : /Linux/.test(ua) ? 'Linux' : 'Device'
  const br = /Edg\\//.test(ua) ? 'Edge' : /Firefox\\//.test(ua) ? 'Firefox' : /Chrome\\//.test(ua) ? 'Chrome' : /Safari\\//.test(ua) ? 'Safari' : ''
  return br ? os + ' · ' + br : os
}
async function create() {
  const o = await post('/auth/register/options', {})
  const pk = o.publicKey
  const cred = await navigator.credentials.create({ publicKey: { ...pk,
    challenge: unb64(pk.challenge), user: { ...pk.user, id: unb64(pk.user.id) },
    excludeCredentials: pk.excludeCredentials.map(c => ({ ...c, id: unb64(c.id) })) } })
  await post('/auth/register', { flow: o.flow, name: device(), credential: { id: cred.id,
    response: { clientDataJSON: b64(cred.response.clientDataJSON), attestationObject: b64(cred.response.attestationObject) } } })
}
async function signin() {
  const o = await post('/auth/login/options')
  const cred = await navigator.credentials.get({ publicKey: { ...o.publicKey, challenge: unb64(o.publicKey.challenge) } })
  await post('/auth/login', { flow: o.flow, credential: { id: cred.id, response: {
    clientDataJSON: b64(cred.response.clientDataJSON), authenticatorData: b64(cred.response.authenticatorData),
    signature: b64(cred.response.signature) } } })
}
async function show() {
  const r = await fetch('/auth/me')
  if (!r.ok) { $('out').hidden = false; $('in').hidden = true; return }
  const me = await r.json()
  $('out').hidden = true; $('link').hidden = true; $('in').hidden = false
  $('who').textContent = me.email
  $('unverified').textContent = me.email_verified ? '' : '(email not confirmed yet)'
  await checked
  $('nokey').hidden = !fromLink || !canPasskey
  $('add').hidden = !canPasskey
  const homes = await (await fetch('/connectors')).json()
  $('nohomes').hidden = homes.connectors.length > 0
  $('homes').replaceChildren(...homes.connectors.map(c => {
    const li = document.createElement('li')
    const s = document.createElement('span'); s.textContent = c.name
    const sm = document.createElement('small'); sm.textContent = c.seen_at ? 'seen ' + new Date(c.seen_at).toLocaleString() : 'linked ' + new Date(c.created_at).toLocaleDateString()
    const open = document.createElement('a'); open.className = 'primary'; open.textContent = 'Open'; open.href = '/c/' + c.id + '/'
    const b = document.createElement('button'); b.className = 'ghost'; b.textContent = 'Unlink'
    b.onclick = () => confirm('Unlink ' + c.name + ' from your account?') && run(async () => { await post('/connectors', { id: c.id }, 'DELETE') })
    li.append(s, sm, open, b)
    return li
  }))
  $('nokeys').hidden = me.passkeys.length > 0 || canPasskey
  $('keys').replaceChildren(...me.passkeys.map(k => {
    const li = document.createElement('li')
    const s = document.createElement('span'); s.textContent = k.name || 'Passkey'
    const sm = document.createElement('small'); sm.textContent = 'added ' + new Date(k.created_at).toLocaleDateString()
    li.append(s, sm)
    if (me.passkeys.length > 1) {
      const b = document.createElement('button'); b.className = 'ghost'; b.textContent = 'Remove'
      b.onclick = () => run(async () => { await post('/auth/passkeys', { id: k.id }, 'DELETE') })
      li.append(b)
    }
    return li
  }))
}
async function run(fn) {
  $('err').textContent = ''; $('msg').textContent = ''
  try { await fn(); await show() } catch (e) {
    $('err').textContent = e.name === 'NotAllowedError' ? 'The passkey window was closed or this device could not use a passkey (' + e.message + '). You can ask for a link by email.'
      : e.name === 'InvalidStateError' ? 'This device already has a passkey for MiSalaTV: use Sign in.'
      : e.message
  }
}
// can this browser keep a passkey on this device (fingerprint, face, PIN)?
let canPasskey = false
const checked = (window.PublicKeyCredential?.isUserVerifyingPlatformAuthenticatorAvailable?.() ?? Promise.resolve(false))
  .then(ok => { canPasskey = ok; $('nopk').hidden = ok }, () => { $('nopk').hidden = false })
async function mailLink() {
  const r = await post('/auth/email', { email: $('email').value })
  $('msg').textContent = r.message
}
// a sign-in link opens this page with #link=…; it is used only on a tap,
// so mail scanners that open links do not spend it
let fromLink = false
const token = new URLSearchParams(location.hash.slice(1)).get('link')
if (token) {
  history.replaceState(null, '', location.pathname)
  $('out').hidden = true; $('link').hidden = false
  $('uselink').onclick = () => run(async () => { await post('/auth/email/open', { token }); fromLink = true })
}
$('mail').onclick = () => run(mailLink)
$('claim').onclick = () => run(async () => {
  const r = await post('/link/claim', { code: $('code').value })
  $('code').value = ''
  $('msg').textContent = r.name + ' is linked to your account. Its Settings shows it in a few seconds.'
})
$('signin').onclick = () => run(signin)
// the account is made when the link sent to the email is opened (so nobody
// takes an address that is not theirs); a passkey is added right after
$('create').onclick = () => run(mailLink)
$('add').onclick = () => run(async () => { await create(); fromLink = false })
$('logout').onclick = () => run(() => post('/auth/logout'))
$('logoutall').onclick = () => run(() => post('/auth/logout', { everywhere: true }))
if (!token) show()
</script>
</body></html>`
