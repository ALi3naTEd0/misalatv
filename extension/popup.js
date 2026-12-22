const DEFAULT_SERVER = 'http://127.0.0.1:7791'
// misala.tv: where a linked browser reaches its MiSalaTV away from home
const CLOUD = 'https://misalatv-api.edfortuny-66a.workers.dev'
const $ = id => document.getElementById(id)

// say puts a colored word and plain text in el (no HTML: the server address is text)
function say(el, cls, word, rest) {
  const span = document.createElement('span')
  span.className = cls
  span.textContent = word
  el.replaceChildren(span, rest)
}

const isHere = server => { try { return ['127.0.0.1', 'localhost', '[::1]'].includes(new URL(server).hostname) } catch { return true } }

async function show() {
  const { server = DEFAULT_SERVER, token, status, sent, sentAt, pairing, away } = await chrome.storage.local.get(['server', 'token', 'status', 'sent', 'sentAt', 'pairing', 'away'])
  if (document.activeElement !== $('server')) $('server').value = isHere(server) ? '' : server.replace(/^http:\/\//, '')
  const state = $('state')
  const where = isHere(server) ? '' : ' on ' + new URL(server).host
  if (!token || status === 'unlinked') {
    say(state, 'bad', 'Not linked.', ' Link this browser to your MiSalaTV to add what you watch here.')
    $('link').textContent = 'Link to MiSalaTV'
  } else if (status === 'offline') {
    say(state, 'bad', 'MiSalaTV is not answering', ' at ' + server + '. Is it running' + (isHere(server) ? '?' : ', with Remote access on?'))
    $('link').textContent = 'Open MiSalaTV'
  } else {
    say(state, 'ok', 'Linked', ' to MiSalaTV' + where + (away ? ', away from home (through misala.tv).' : '.'))
    $('link').textContent = 'Open MiSalaTV'
  }
  // linked to another computer: its dashboard is not open from here
  $('link').hidden = !!token && status !== 'unlinked' && !isHere(server)
  const now = $('now')
  if (token && sent && sent.state !== 'idle' && Date.now() - sentAt < 60000) {
    now.hidden = false
    now.textContent = ''
    const b = document.createElement('b')
    b.textContent = sent.title || sent.site
    now.append(b, (sent.state === 'playing' ? 'Playing' : 'Paused') + (sent.artist ? ' · ' + sent.artist : ''))
  } else if (token && status !== 'offline' && status !== 'unlinked') {
    now.hidden = false
    now.textContent = 'Nothing playing on a streaming site.'
  } else now.hidden = true

  const p = pairing && pairing.state === 'waiting' && Date.now() - pairing.at < 10 * 60000 ? pairing : null
  $('pairing').hidden = !p
  if (p) {
    $('code').textContent = p.code
    $('pairNote').textContent = 'A notice on MiSalaTV at ' + new URL(p.server).host + ' asks for it. You can close this menu meanwhile.'
  }
  if (pairing && (pairing.state === 'asking' || pairing.state === 'starting') && Date.now() - pairing.at < 60000) {
    $('pairing').hidden = false
    $('code').textContent = '…'
    $('pairNote').textContent = pairing.state === 'asking' ? 'Allow this browser to reach ' + new URL(pairing.server).host + ' when it asks.' : 'Asking MiSalaTV at ' + new URL(pairing.server).host + '…'
  }
  const err = pairing && ({ refused: 'MiSalaTV refused this browser.', expired: 'The code expired; ask again.', failed: pairing.error })[pairing.state]
  $('pairErr').hidden = !err
  $('pairErr').textContent = err || ''
}

$('link').onclick = async () => {
  const { server = DEFAULT_SERVER, token, status } = await chrome.storage.local.get(['server', 'token', 'status'])
  const linked = token && status !== 'unlinked'
  if (!linked && !isHere(server)) { $('other').open = true; return }
  chrome.tabs.create({ url: server + (linked ? '/' : '/#/browser') })
  window.close()
}

// Another computer: this browser may reach that address (asked now, while
// you click), then it asks MiSalaTV there for a code to allow
$('pair').onclick = async () => {
  let v = $('server').value.trim().replace(/\/+$/, '')
  if (!v) { $('server').focus(); return }
  if (!/^https?:\/\//.test(v)) v = 'http://' + v
  let url
  try { url = new URL(v) } catch { $('pairErr').hidden = false; $('pairErr').textContent = 'That is not an address.'; return }
  if (!url.port && url.protocol === 'http:' && !/:\d+$/.test(v)) url.port = '7791' // MiSalaTV's port unless you typed one
  // the address away from home (misala.tv/b/<your MiSalaTV>) keeps its path
  const away = /^\/b\/[0-9a-f-]{36}$/.test(url.pathname)
  const server = url.origin + (away ? url.pathname : '')
  if (isHere(server)) { chrome.tabs.create({ url: server + '/#/browser' }); window.close(); return }
  const origin = url.protocol + '//' + url.hostname + '/*'
  // misala.tv too, in the same question: away from home this browser
  // reports there, with nothing more to do
  const origins = [...new Set([origin, CLOUD + '/*'])]
  // The browser's question about the address can close this menu (Firefox
  // always does), so the extension's background is told too: it asks for
  // the code as soon as the address is allowed, with this menu open or not.
  // Firefox only asks inside the click itself, before anything is awaited
  const asked = chrome.permissions.request({ origins })
  await chrome.storage.local.set({ pairing: { state: 'asking', server, origin, at: Date.now() } })
  chrome.runtime.sendMessage({ type: 'pair' }).catch(() => {})
  const ok = await asked.catch(() => false)
  if (!ok) await chrome.storage.local.set({ pairing: { state: 'failed', server, at: Date.now(), error: 'The browser did not allow reaching that address.' } })
}

// Firefox lets the user decide each site an extension reads, and does not
// grant a site added in an update: the sites still missing get one button.
// Chrome allows them all when you install, but only to read the page:
// contains() says no there, and getAll() lists them as the manifest does.
const SITES = chrome.runtime.getManifest().content_scripts[0].matches

async function missing() {
  const { origins = [] } = await chrome.permissions.getAll()
  const out = new Set()
  for (const m of SITES) {
    const o = new URL(m).origin + '/*'
    if (!origins.includes(m) && !(await chrome.permissions.contains({ origins: [o] }))) out.add(o)
  }
  return [...out]
}

async function showPerm() {
  const m = await missing()
  $('perm').hidden = m.length === 0
  $('permSites').textContent = m.map(o => new URL(o.replace('*', 'x')).hostname.replace(/^www\./, '')).join(', ')
}

$('allow').onclick = async () => {
  await chrome.permissions.request({ origins: await missing() }).catch(() => false)
  showPerm()
}

// Reads Prime's watch history for what the TV plays: off until you turn it on
async function showPrime() {
  const { token, status, primeHistory } = await chrome.storage.local.get(['token', 'status', 'primeHistory'])
  $('primeRow').hidden = !token || status === 'unlinked'
  $('prime').checked = !!primeHistory
}
$('prime').onchange = () => chrome.storage.local.set({ primeHistory: $('prime').checked })

chrome.storage.onChanged.addListener(show)
chrome.storage.onChanged.addListener(showPrime)
showPrime()
show()
showPerm()
