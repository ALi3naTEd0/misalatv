// The account page, at /account:
// create an account, sign in, add or remove passkeys, link and open your homes.
export const page = `<!doctype html>
<html lang="en"><head>
<meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<title>misala.tv account</title>
<style>
  /* the dashboard's look (misalatv/web/src/app.css); the font is the landing's */
  @font-face { font-family: 'Inter'; src: url(/fonts/inter.woff2) format('woff2'); font-weight: 100 900; font-display: swap; }
  :root { color-scheme: dark; --accent: #f5f4f1; --line: rgba(255, 255, 255, 0.09); --muted: #8f8e8a; }
  * { box-sizing: border-box; }
  body { margin: 0; min-height: 100vh; display: grid; place-items: center; padding: 40px 0; background: #0a0a0b; color: #f5f4f1; font: 15px/1.5 'Inter', system-ui, sans-serif; -webkit-font-smoothing: antialiased; }
  main { width: min(420px, 100% - 40px); display: flex; flex-direction: column; gap: 14px; }
  h1 { margin: 0; font-size: 34px; font-weight: 600; letter-spacing: -0.035em; }
  h2 { font-weight: 600; letter-spacing: -0.015em; }
  p { margin: 0; color: #b7b6b2; }
  b { color: #f5f4f1; font-weight: 600; }
  input { min-height: 46px; padding: 0 18px; border-radius: 99px; border: 1px solid transparent; background: rgba(255, 255, 255, 0.08); color: inherit; font: inherit; font-size: 16px; min-width: 0; }
  input::placeholder { color: var(--muted); }
  input:focus-visible { outline: 0; border-color: #b7b6b2; }
  button { min-height: 46px; border-radius: 99px; border: 0; font: inherit; font-weight: 600; font-size: 14px; cursor: pointer; }
  .primary { background: var(--accent); color: #111112; }
  .primary:hover { background: #fff; }
  .ghost { background: rgba(255, 255, 255, 0.11); color: #f5f4f1; }
  .ghost:hover { background: rgba(255, 255, 255, 0.19); }
  .quiet { background: none; color: var(--muted); font-weight: 400; }
  .quiet:hover { color: #ff9aa0; }
  .danger { background: #ff9aa0; color: #111112; }
  .danger:disabled { background: rgba(255, 255, 255, 0.08); color: var(--muted); cursor: default; }
  :focus-visible { outline: 2px solid #f5f4f1; outline-offset: 3px; }
  .or { text-align: center; color: var(--muted); font-size: 13px; }
  .err { color: #ff9aa0; }
  ul { list-style: none; margin: 0; padding: 0; }
  li { display: flex; gap: 10px; align-items: center; padding: 12px 0; border-top: 1px solid var(--line); font-size: 14px; }
  li span { flex: 1; } li small { color: var(--muted); }
  li button, li a.primary { min-height: 36px; padding: 0 14px; font-size: 13px; }
  li a.primary { display: inline-flex; align-items: center; border-radius: 99px; font-weight: 600; text-decoration: none; }
  [hidden] { display: none !important; }
</style></head>
<body><main>
  <h1><a href="/" style="color:inherit;text-decoration:none">misala<span style="color:#2dd4bf">.tv</span></a></h1>
  <section id="out">
    <p>Your account: so this page knows which computer at home is yours. What you watch stays at home, unless you choose to keep an encrypted copy here.</p>
    <p style="margin-top:14px"></p>
    <div style="display:flex;flex-direction:column;gap:10px">
      <button class="primary" id="signin">Sign in with a passkey</button>
      <div class="or">or create an account</div>
      <input id="email" type="email" autocomplete="username webauthn" placeholder="Your email">
      <button class="ghost" id="create">Create account</button>
      <p id="nopk" hidden style="font-size:13px">This browser cannot keep a passkey on this device (Firefox and Zen on Linux cannot). Once in, you can sign in again with a link by email; or open this page on your phone and add a passkey there.</p>
      <p style="font-size:13px;color:#8f8e8a">Create account sends a link to your email: open it and you are in. Then add a passkey to come back with your fingerprint or face.</p>
      <div class="or">no passkey on this device?</div>
      <button class="ghost" id="mail">Email me a sign-in link</button>
    </div>
  </section>
  <section id="link" hidden style="display:flex;flex-direction:column;gap:12px">
    <p>Sign in to misala.tv with the link from your email.</p>
    <button class="primary" id="uselink">Sign in</button>
  </section>
  <section id="in" hidden style="display:flex;flex-direction:column;gap:12px">
    <p>Signed in as <b id="who"></b> <small id="unverified" style="color:#8f8e8a"></small></p>
    <p id="nokey" hidden style="color:var(--accent)">Add a passkey on this device to sign in here next time with your fingerprint or face.</p>
    <p style="font-size:13px">Your passkeys (each device you can sign in from):</p>
    <ul id="keys"></ul>
    <p id="nokeys" hidden style="font-size:13px">No passkeys yet: you came in with an email link. On your phone, open this page, sign in with a link and add one there, to come in next time with your fingerprint or face.</p>
    <h2 style="font-size:18px;margin:10px 0 0">Your homes</h2>
    <ul id="homes"></ul>
    <p id="nohomes" style="font-size:13px">No computer linked yet. On the one running misala.tv: Settings → Your account → Connect your account, and type here the code it shows.</p>
    <div style="display:flex;gap:8px">
      <input id="code" placeholder="Code from misala.tv" autocomplete="off" autocapitalize="characters" maxlength="8" style="flex:1;text-transform:uppercase;letter-spacing:0.15em">
      <button class="primary" id="claim" style="padding:0 18px">Link</button>
    </div>
    <div id="copybox" hidden style="display:flex;flex-direction:column;gap:12px">
      <h2 style="font-size:18px;margin:10px 0 0">Your encrypted copies</h2>
      <ul id="copies"></ul>
      <p style="font-size:13px;color:#8f8e8a">Only your recovery code opens them. To bring one back: on the computer running misala.tv, Settings → Backup.</p>
    </div>
    <p style="font-size:13px;color:#8f8e8a">Open shows your dashboard from anywhere, mobile data too, while the computer at home is on.</p>
    <button class="ghost" id="add">Add a passkey on this device</button>
    <button class="ghost" id="logout">Sign out</button>
    <button class="ghost" id="logoutall">Sign out everywhere</button>
    <button class="quiet" id="del" aria-expanded="false" aria-controls="delbox">Delete account</button>
    <div id="delbox" hidden style="display:flex;flex-direction:column;gap:10px">
      <p style="font-size:13px">This deletes your email, passkeys, linked homes and encrypted copies, and cannot be undone. Your history stays on your own computer. Write <b id="delwho"></b> to confirm.</p>
      <input id="delmail" type="email" autocomplete="off" aria-label="Your account's email, to confirm">
      <button class="danger" id="delgo" disabled>Delete my account</button>
    </div>
  </section>
  <p id="msg"></p>
  <p class="err" id="err"></p>
  <p style="font-size:13px"><a href="https://github.com/ALi3naTEd0/misalatv/blob/main/PRIVACY.md" style="color:#8f8e8a">Privacy</a></p>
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
  $('who').textContent = $('delwho').textContent = me.email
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
  const copies = (await (await fetch('/copies')).json()).copies || []
  $('copybox').hidden = copies.length === 0
  $('copies').replaceChildren(...copies.map(c => {
    const li = document.createElement('li')
    const s = document.createElement('span'); s.textContent = c.name
    const sm = document.createElement('small'); sm.textContent = new Date(c.created_at).toLocaleString() + ' · ' + Math.max(1, Math.round(c.size / 1024)) + ' KB'
    const b = document.createElement('button'); b.className = 'ghost'; b.textContent = 'Delete'
    b.onclick = () => confirm('Delete this copy of ' + c.name + '? It cannot be undone.') && run(async () => { await post('/copies', { id: c.id }, 'DELETE') })
    li.append(s, sm, b)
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
      : e.name === 'InvalidStateError' ? 'This device already has a passkey for misala.tv: use Sign in.'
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
// deleting asks for the account's email first: nothing is deleted by a stray tap
const delShow = on => { $('delbox').hidden = !on; $('del').setAttribute('aria-expanded', String(on)); $('delmail').value = ''; $('delgo').disabled = true; if (on) $('delmail').focus() }
$('del').onclick = () => delShow($('delbox').hidden)
$('delmail').oninput = () => { $('delgo').disabled = $('delmail').value.trim().toLowerCase() !== $('who').textContent }
$('delgo').onclick = () => run(async () => {
  await post('/auth/account', { email: $('delmail').value }, 'DELETE')
  delShow(false)
  $('msg').textContent = 'Your account was deleted. Your history is still on your own computer.'
})
if (!token) show()
</script>
</body></html>`
