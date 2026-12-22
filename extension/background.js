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

// browserInfo is this browser's family, the device's name ("Chromium" for
// Chrome, Edge, Brave, Opera…, or "Firefox" for Firefox, Zen, LibreWolf…),
// and the browser itself with its version, shown under it ("Brave 143",
// "Zen 1.25.1b"). Zen says it is Firefox but adds its own version; Chromium's browsers say theirs among
// their brands.
let infoCache
function browserInfo() {
  return infoCache ??= (async () => {
    const info = globalThis.browser && browser.runtime.getBrowserInfo
    if (info) {
      const i = await info().catch(() => null)
      if (i && i.zen && i.zen.version) return { name: 'Firefox', label: 'Zen ' + i.zen.version }
      if (i) return { name: 'Firefox', label: i.name + ' ' + String(i.version).split('.')[0] }
      return { name: 'Firefox', label: 'Firefox' }
    }
    const brands = (navigator.userAgentData && navigator.userAgentData.brands) || []
    const b = brands.find(b => !/Not.?A.?Brand|Chromium/i.test(b.brand)) || brands.find(b => /Chromium/i.test(b.brand))
    return { name: 'Chromium', label: (b ? b.brand + ' ' + b.version : 'Chromium') }
  })()
}

async function push(force) {
  const ev = current()
  if (!ev || sending) return
  const { position, ...rest } = ev
  const key = JSON.stringify(rest)
  const every = ev.state === 'playing' ? 5000 : 20000
  if (!force && key === lastKey && Date.now() - lastAt < every - 500) return
  const { server = DEFAULT_SERVER, token, relay, away } = await chrome.storage.local.get(['server', 'token', 'relay', 'away'])
  if (!token) return
  sending = true
  let status, via = server
  // Home's address first, misala.tv when it does not answer (this laptop is
  // away); while away, misala.tv first, and home again every few minutes
  const homeAgain = !away || Date.now() - away > 5 * 60000
  const order = relay && relay !== server ? (homeAgain ? [server, relay] : [relay, server]) : [server]
  try {
    const body = JSON.stringify({ ...ev, browser: (await browserInfo()).label, version: chrome.runtime.getManifest().version })
    for (const base of order) {
      try {
        const r = await fetch(base + '/api/v1/browser/events', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json', Authorization: 'Bearer ' + token },
          body,
        })
        // misala.tv: 503 while the computer at home is off, 504 when it does
        // not answer in time, 404 once it is unlinked from misala.tv
        if (base === relay && [404, 503, 504].includes(r.status)) { status = 'offline'; continue }
        status = r.ok ? 'ok' : r.status === 401 ? 'unlinked' : 'error ' + r.status
        via = base
        break
      } catch {
        status = 'offline'
      }
    }
  } finally {
    sending = false
  }
  lastKey = key; lastAt = Date.now()
  const awayNow = status !== 'offline' && via !== server ? (away && !homeAgain ? away : Date.now()) : null
  await chrome.storage.local.set({ status, sentAt: lastAt, sent: ev, away: awayNow })
}

chrome.runtime.onMessage.addListener((msg, sender, reply) => {
  if (msg.type === 'report' && sender.tab) {
    tabs.set(sender.tab.id, { ev: msg.ev, at: Date.now() })
    const prev = lastKey && JSON.parse(lastKey).state
    push(prev !== msg.ev.state)
  } else if (msg.type === 'gone' && sender.tab) {
    tabs.delete(sender.tab.id)
  } else if (msg.type === 'name') {
    browserInfo().then(b => reply(b.name), () => reply(null))
    return true
  } else if (msg.type === 'link') {
    linkHere(msg, sender).then(reply, () => reply(false))
    return true
  } else if (msg.type === 'pair') {
    pairIfAllowed()
  }
})

// pair links this browser to MiSalaTV on another computer of the house:
// MiSalaTV there gives a code, you allow it on its screen, and this browser
// gets its token. It runs here, not in the menu, so you can close the menu
// and walk to the other computer.
let pairingNow = 0

// pairIfAllowed starts what the menu asked for once this browser may reach
// the address (the menu may be closed by then: the browser's question about
// the address closes it)
async function pairIfAllowed() {
  const { pairing } = await chrome.storage.local.get('pairing')
  if (!pairing || pairing.state !== 'asking' || Date.now() - pairing.at > 5 * 60000) return
  if (!(await chrome.permissions.contains({ origins: [pairing.origin] }).catch(() => false))) return
  await chrome.storage.local.set({ pairing: { ...pairing, state: 'starting' } }) // once, even if asked twice
  pair(pairing.server, (await browserInfo()).name)
}
chrome.permissions.onAdded.addListener(pairIfAllowed)

// linkHere keeps the token MiSalaTV's dashboard on this computer handed
// over. Only from MiSalaTV's own address (the usual port, or the one it is
// linked to): another program on another port of this computer cannot
// point the extension at itself. The link to misala.tv (relay) is the old
// MiSalaTV's, so it goes too.
async function linkHere(msg, sender) {
  const origin = sender && sender.url ? new URL(sender.url).origin : ''
  if (!origin || origin !== msg.server) return false
  const { server } = await chrome.storage.local.get('server')
  const ours = [DEFAULT_SERVER, 'http://localhost:7791', server].filter(Boolean)
  if (!ours.includes(origin)) return false
  await chrome.storage.local.set({ server: origin, token: String(msg.token), status: 'linked', relay: null, away: null, device: null, pairing: null })
  return true
}

async function pair(server, name) {
  const run = ++pairingNow
  const set = pairing => chrome.storage.local.set({ pairing: { server, at: Date.now(), ...pairing } })
  try {
    // linked as before (linked again): the token it had proves which device it was
    const { device, token } = await chrome.storage.local.get(['device', 'token'])
    const r = await fetch(server + '/api/v1/browser/pair', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ name, again: device || '', token: device && token ? token : '' }),
    })
    if (!r.ok) throw new Error((await r.text()).trim() || 'MiSalaTV answered ' + r.status)
    const { id, code } = await r.json()
    await set({ state: 'waiting', code })
    const until = Date.now() + 10 * 60000
    while (run === pairingNow && Date.now() < until) {
      await new Promise(ok => setTimeout(ok, 2000))
      const s = await (await fetch(server + '/api/v1/browser/pair/' + encodeURIComponent(id))).json()
      if (s.state === 'waiting') continue
      if (s.state === 'allowed' && s.token) {
        await chrome.storage.local.set({ server, token: s.token, device: s.device, relay: s.relay || null, away: null, status: 'linked', pairing: null })
        lastKey = ''
        push(true)
      } else await set({ state: s.state })
      return
    }
    if (run === pairingNow) await set({ state: 'expired' })
  } catch (e) {
    await set({ state: 'failed', error: e instanceof TypeError ? 'MiSalaTV is not answering at ' + server + '. Is Remote access on there, and are both computers on the same network?' : String(e.message || e) })
  }
}

chrome.tabs.onRemoved.addListener(id => tabs.delete(id))

// A "!" on the button while a streaming site is not allowed (Firefox asks
// the user for each one; Chrome allowed them at install, and lists them in
// getAll() but not in contains(). See the popup's "Allow" button).
async function badge() {
  const { origins = [] } = await chrome.permissions.getAll().catch(() => ({}))
  const sites = chrome.runtime.getManifest().content_scripts[0].matches.filter(m => !origins.includes(m)).map(m => new URL(m).origin + '/*')
  const ok = !sites.length || await chrome.permissions.contains({ origins: sites }).catch(() => true)
  chrome.action.setBadgeText({ text: ok ? '' : '!' })
  if (!ok) chrome.action.setBadgeBackgroundColor({ color: '#ff8a80' })
}
chrome.permissions.onAdded.addListener(badge)
chrome.permissions.onRemoved.addListener(badge)
badge()

// Prime Video on a TV does not say what plays; your account's watch history
// does. With "Prime Video on the TV" on (the popup; off until you turn it
// on), this asks MiSalaTV every minute whether something there waits for its
// title. Only then it opens your watch history in a background tab, as you
// would, reads the list and closes the tab. If Amazon asks to sign in, it
// stops there: you do that, never the extension.
const PRIME_HISTORY = 'https://www.primevideo.com/settings/watch-history'

async function primeCall(body) {
  const { server = DEFAULT_SERVER, token } = await chrome.storage.local.get(['server', 'token'])
  if (!token) return null
  const r = await fetch(server + '/api/v1/browser/prime', {
    method: body ? 'POST' : 'GET',
    headers: { Authorization: 'Bearer ' + token, ...(body && { 'Content-Type': 'application/json' }) },
    ...(body && { body: JSON.stringify(body) }),
  }).catch(() => null)
  return r && r.ok ? r.json().catch(() => null) : null
}

async function primeSetup() {
  const { primeHistory } = await chrome.storage.local.get('primeHistory')
  if (!primeHistory) return void chrome.alarms.clear('prime')
  if (!(await chrome.alarms.get('prime'))) chrome.alarms.create('prime', { delayInMinutes: 0.5, periodInMinutes: 1 })
}

async function primeTick() {
  const { primeHistory, primeTab } = await chrome.storage.local.get(['primeHistory', 'primeTab'])
  if (!primeHistory) return
  if (primeTab) {
    if (Date.now() - primeTab.at > 45000) await primeDone({ error: 'closed' }) // it never answered
    return
  }
  const ask = await primeCall()
  if (!ask || !ask.read) return
  const tab = await chrome.tabs.create({ url: 'about:blank', active: false }).catch(() => null)
  if (!tab) return void primeCall({ error: 'closed' })
  await chrome.storage.local.set({ primeTab: { id: tab.id, at: Date.now() } }) // known before the page loads
  await chrome.tabs.update(tab.id, { url: PRIME_HISTORY }).catch(() => {})
}

async function primeDone(history) {
  const { primeTab } = await chrome.storage.local.get('primeTab')
  if (!primeTab) return
  await chrome.storage.local.set({ primeTab: null })
  // the tab you are looking at stays: you may be signing in there
  const tab = await chrome.tabs.get(primeTab.id).catch(() => null)
  if (tab && !tab.active) await chrome.tabs.remove(tab.id).catch(() => {})
  await primeCall(history)
}

chrome.alarms.onAlarm.addListener(a => { if (a.name === 'prime') primeTick() })
chrome.storage.onChanged.addListener(c => { if (c.primeHistory) primeSetup() })
// a tab id does not outlive the browser
chrome.runtime.onStartup.addListener(() => chrome.storage.local.set({ primeTab: null }))
chrome.runtime.onMessage.addListener((msg, sender, reply) => {
  if (!sender.tab || (msg.type !== 'prime-tab' && msg.type !== 'prime-history')) return
  chrome.storage.local.get('primeTab').then(({ primeTab }) => {
    const ours = !!primeTab && primeTab.id === sender.tab.id
    reply(ours)
    if (ours && msg.type === 'prime-history') primeDone(msg.history)
  })
  return true
})
primeSetup()
