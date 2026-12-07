const DEFAULT_SERVER = 'http://127.0.0.1:7791'
const $ = id => document.getElementById(id)

async function show() {
  const { server = DEFAULT_SERVER, token, status, sent, sentAt } = await chrome.storage.local.get(['server', 'token', 'status', 'sent', 'sentAt'])
  $('server').value = server
  const state = $('state')
  if (!token || status === 'unlinked') {
    state.innerHTML = '<span class="bad">Not linked.</span> Link this browser to your MiSalaTV to add what you watch here.'
    $('link').textContent = 'Link to MiSalaTV'
  } else if (status === 'offline') {
    state.innerHTML = '<span class="bad">MiSalaTV is not answering</span> at ' + server + '. Is it running?'
    $('link').textContent = 'Open MiSalaTV'
  } else {
    state.innerHTML = '<span class="ok">Linked</span> to MiSalaTV.'
    $('link').textContent = 'Open MiSalaTV'
  }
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
}

$('link').onclick = async () => {
  const { server = DEFAULT_SERVER, token, status } = await chrome.storage.local.get(['server', 'token', 'status'])
  const linked = token && status !== 'unlinked'
  chrome.tabs.create({ url: server + (linked ? '/' : '/#/browser') })
  window.close()
}

$('server').onchange = async e => {
  let v = e.target.value.trim().replace(/\/+$/, '')
  if (!/^https?:\/\//.test(v)) v = 'http://' + v
  await chrome.storage.local.set({ server: v })
  // Firefox lets the user decide each site an extension reads, and does not
// grant a site added in an update: the sites still missing get one button.
const SITES = chrome.runtime.getManifest().content_scripts[0].matches.map(m => m.replace(/^(https:\/\/[^/]+)\/.*$/, '$1/*')).filter((m, i, a) => a.indexOf(m) === i)

async function missing() {
  const out = []
  for (const o of SITES) if (!(await chrome.permissions.contains({ origins: [o] }))) out.push(o)
  return out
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

show()
showPerm()
}

show()
