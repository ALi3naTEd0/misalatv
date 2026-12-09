const DEFAULT_SERVER = 'http://127.0.0.1:7791'
const $ = id => document.getElementById(id)

// say puts a colored word and plain text in el (no HTML: the server address is text)
function say(el, cls, word, rest) {
  const span = document.createElement('span')
  span.className = cls
  span.textContent = word
  el.replaceChildren(span, rest)
}

async function show() {
  const { server = DEFAULT_SERVER, token, status, sent, sentAt } = await chrome.storage.local.get(['server', 'token', 'status', 'sent', 'sentAt'])
  $('server').value = server
  const state = $('state')
  if (!token || status === 'unlinked') {
    say(state, 'bad', 'Not linked.', ' Link this browser to your MiSalaTV to add what you watch here.')
    $('link').textContent = 'Link to MiSalaTV'
  } else if (status === 'offline') {
    say(state, 'bad', 'MiSalaTV is not answering', ' at ' + server + '. Is it running?')
    $('link').textContent = 'Open MiSalaTV'
  } else {
    say(state, 'ok', 'Linked', ' to MiSalaTV.')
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
