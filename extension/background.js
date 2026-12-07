// Collects what each streaming tab reports and sends MiSalaTV the one that
// matters: a playing tab first, then a paused one. Every 5 s while
// something plays, every 20 s otherwise; nothing when no streaming tab is
// open (MiSalaTV then counts the browser as off).
const DEFAULT_SERVER = 'http://127.0.0.1:7791'
const tabs = new Map() // tab id → { ev, at }
let lastKey = '', lastAt = 0, sending = false

function current() {
  const now = Date.now()
  let best = null
  const rank = s => ({ playing: 2, paused: 1 })[s] || 0
  for (const [id, t] of tabs) {
    if (now - t.at > 30000) { tabs.delete(id); continue } // the tab went quiet
    if (!best || rank(t.ev.state) > rank(best.ev.state) || (rank(t.ev.state) === rank(best.ev.state) && t.at > best.at)) best = t
  }
  return best && best.ev
}

async function push(force) {
  const ev = current()
  if (!ev || sending) return
  const { position, ...rest } = ev
  const key = JSON.stringify(rest)
  const every = ev.state === 'playing' ? 5000 : 20000
  if (!force && key === lastKey && Date.now() - lastAt < every - 500) return
  const { server = DEFAULT_SERVER, token } = await chrome.storage.local.get(['server', 'token'])
  if (!token) return
  sending = true
  let status
  try {
    const r = await fetch(server + '/api/v1/browser/events', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', Authorization: 'Bearer ' + token },
      body: JSON.stringify(ev),
    })
    status = r.ok ? 'ok' : r.status === 401 ? 'unlinked' : 'error ' + r.status
  } catch {
    status = 'offline'
  } finally {
    sending = false
  }
  lastKey = key; lastAt = Date.now()
  await chrome.storage.local.set({ status, sentAt: lastAt, sent: ev })
}

chrome.runtime.onMessage.addListener((msg, sender, reply) => {
  if (msg.type === 'report' && sender.tab) {
    tabs.set(sender.tab.id, { ev: msg.ev, at: Date.now() })
    const prev = lastKey && JSON.parse(lastKey).state
    push(prev !== msg.ev.state)
  } else if (msg.type === 'gone' && sender.tab) {
    tabs.delete(sender.tab.id)
  } else if (msg.type === 'name') {
    // Firefox and its forks say their own name (Zen, LibreWolf, Floorp);
    // Chromium's are told apart by link.js
    const info = globalThis.browser && browser.runtime.getBrowserInfo
    if (!info) return
    info().then(i => reply(i && i.name), () => reply(null))
    return true
  } else if (msg.type === 'link') {
    chrome.storage.local.set({ server: msg.server, token: msg.token, status: 'linked' }).then(() => reply(true))
    return true
  }
})

chrome.tabs.onRemoved.addListener(id => tabs.delete(id))

// A "!" on the button while a streaming site is not allowed (Firefox asks
// the user for each one; see the popup's "Allow" button).
async function badge() {
  const sites = chrome.runtime.getManifest().content_scripts[0].matches.map(m => m.replace(/^(https:\/\/[^/]+)\/.*$/, '$1/*')).filter((m, i, a) => a.indexOf(m) === i)
  const ok = await chrome.permissions.contains({ origins: sites }).catch(() => true)
  chrome.action.setBadgeText({ text: ok ? '' : '!' })
  if (!ok) chrome.action.setBadgeBackgroundColor({ color: '#ff8a80' })
}
chrome.permissions.onAdded.addListener(badge)
chrome.permissions.onRemoved.addListener(badge)
badge()
