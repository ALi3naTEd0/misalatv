// The real extension in a real Chrome, on made-up pages at the streaming
// sites' addresses, reporting to a made-up misala.tv on this computer.
import test, { before, after } from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'node:http'
import { fileURLToPath } from 'node:url'
import { launch, until, sleep } from './chrome.mjs'

let chrome, home, other, events = []

// fakeHome answers like misala.tv: its status, and what a browser reports
const fakeHome = () => new Promise(ok => {
  const s = createServer(async (req, res) => {
    let body = ''
    for await (const c of req) body += c
    if (req.url === '/api/v1/browser/events' && req.method === 'POST') {
      events.push({ ...JSON.parse(body), auth: req.headers.authorization })
      return res.end('{}')
    }
    if (req.url === '/api/v1/status') return res.setHeader('Content-Type', 'application/json').end('{"version":"test"}')
    res.setHeader('Content-Type', 'text/html').end('<!doctype html><title>dashboard</title>')
  }).listen(0, '127.0.0.1', () => ok(s))
})
const at = s => 'http://127.0.0.1:' + s.address().port

before(async () => {
  ;[home, other] = await Promise.all([fakeHome(), fakeHome()])
  chrome = await launch(fileURLToPath(new URL('..', import.meta.url)))
  await chrome.background(`chrome.storage.local.set({ server: '${at(home)}', token: 'first' })`)
})
after(async () => {
  await chrome?.close()
  for (const s of [home, other]) { s?.closeAllConnections(); s?.close() }
})

// page is a site's page with a video of so many seconds (silence, made on
// the spot) that plays by itself
function page({ title = '', head = '', body = '', secs = 1300, media, muted = false, size = '100vw;height:100vh', codec }) {
  return `<!doctype html><html><head><title>${title}</title>${head}</head><body style="margin:0">
<video id="v" ${muted ? 'muted' : ''} style="display:block;width:${size}"></video>${body}
<script>
  const rate = 3000, n = rate * ${secs}, b = new Uint8Array(44 + n).fill(128), d = new DataView(b.buffer)
  const s = (o, t) => [...t].forEach((c, i) => { b[o + i] = c.charCodeAt(0) })
  s(0, 'RIFF'); d.setUint32(4, 36 + n, true); s(8, 'WAVEfmt '); d.setUint32(16, 16, true); d.setUint16(20, 1, true); d.setUint16(22, 1, true)
  d.setUint32(24, rate, true); d.setUint32(28, rate, true); d.setUint16(32, 1, true); d.setUint16(34, 8, true); s(36, 'data'); d.setUint32(40, n, true)
  ${media ? `navigator.mediaSession.metadata = new MediaMetadata(${JSON.stringify(media)})` : ''}
  ${codec ? `const ms = new MediaSource(); const a = new Audio(URL.createObjectURL(ms)); ms.onsourceopen = () => ms.addSourceBuffer(${JSON.stringify(codec)})` : ''}
  v.src = URL.createObjectURL(new Blob([b], { type: 'audio/wav' })); v.play()
</script></body></html>`
}

// seen opens the page and gives the first report that satisfies ok (a seek
// makes the extension look again without waiting its 5 s)
async function seen(url, html, ok = e => e.state === 'playing', then) {
  events = []
  const p = await chrome.open(url, html)
  try {
    const look = () => until('the report of ' + url + ', last: ' + JSON.stringify(events.at(-1)), async () => {
      const e = events.findLast(ok)
      if (e) return e
      await p.run('window.v && (v.currentTime += 1)') // not there while the page loads
      await sleep(350)
    })
    const e = await look()
    return then ? await then(p, look, e) : e
  } finally { await p.close() }
}
const pick = (e, ...keys) => Object.fromEntries(keys.map(k => [k, e[k]]))
const ld = x => `<script type="application/ld+json">${JSON.stringify(x)}</script>`

test('YouTube: the media session names the video', async () => {
  const e = await seen('https://www.youtube.com/watch?v=abc123', page({ media: { title: 'A Documentary', artist: 'Some Channel' }, codec: 'audio/webm; codecs="opus"' }), e => e.title && e.audio_type)
  assert.deepEqual(pick(e, 'site', 'media_id', 'title', 'artist', 'ad', 'audio_type'),
    { site: 'youtube', media_id: 'abc123', title: 'A Documentary', artist: 'Some Channel', ad: false, audio_type: 'audio/webm; codecs="opus"' })
  assert.equal(e.auth, 'Bearer first')
  assert.equal(Math.round(e.duration), 1300)
  assert.ok(e.position > 0)
})

test('YouTube: an ad is said to be one', async () => {
  const e = await seen('https://www.youtube.com/watch?v=abc123', page({ body: '<div id="movie_player" class="ad-showing"></div>' }))
  assert.equal(e.ad, true)
})

test('YouTube: a preview on the home page is not watching', async () => {
  const e = await seen('https://www.youtube.com/', page({}), e => e.site === 'youtube')
  assert.equal(e.state, 'idle')
})

const netflixBox = '<div data-uia="video-title" id="box"><h4>The Show</h4><span>S2:E3</span><span>The Episode</span></div>'
test('Netflix: show, season and episode, kept once the controls hide', async () => {
  await seen('https://www.netflix.com/watch/70001', page({ body: netflixBox }), e => e.episode, async (p, look, e) => {
    const want = { media_id: '70001', title: 'The Episode', artist: 'The Show', season: 2, episode: 3 }
    assert.deepEqual(pick(e, ...Object.keys(want)), want)
    events = []
    await p.run('box.remove(); v.pause()')
    assert.deepEqual(pick(await until('the pause', () => events.findLast(e => e.state === 'paused')), ...Object.keys(want)), want)
    // the next episode has another address: the old name must not stay
    events = []
    await p.run('history.pushState(0, "", "/watch/70002"); v.play()')
    const next = await until('the next one', () => events.findLast(e => e.media_id === '70002'))
    assert.deepEqual(pick(next, 'title', 'episode'), { title: '', episode: 0 })
  })
})

test('Netflix: an episode without a season, and a film', async () => {
  const one = await seen('https://www.netflix.com/watch/1', page({ body: '<div data-uia="video-title"><h4>Mini</h4><span>E4</span><span>Four</span></div>' }), e => e.title)
  assert.deepEqual(pick(one, 'artist', 'title', 'season', 'episode'), { artist: 'Mini', title: 'Four', season: 1, episode: 4 })
  const film = await seen('https://www.netflix.com/watch/2', page({ body: '<div data-uia="video-title">A Film</div>' }), e => e.title)
  assert.deepEqual(pick(film, 'artist', 'title', 'episode'), { artist: '', title: 'A Film', episode: 0 })
})

const primeCard = `<div><div class="atvweb-inplayback-carousel-card-status">Now playing</div><div class="atvweb-inplayback-carousel-card-title">S1 E5</div></div>
  <div><div class="atvweb-inplayback-carousel-card-title">S1 E6</div></div>`
test('Prime Video: the show from the tab, the episode from the "Now playing" card', async () => {
  const e = await seen('https://www.primevideo.com/detail/X', page({ title: 'Prime Video: The Circle', head: '<meta property="og:title" content="Watch movies, TV shows and more">' }), undefined, async p => {
    // the player's controls come up, then hide
    await p.run(`document.body.insertAdjacentHTML('beforeend', ${JSON.stringify(`<div id="controls">${primeCard}</div>`)})`)
    await sleep(700)
    await p.run('controls.remove()')
    events = []
    await p.run('v.currentTime += 1')
    return until('the episode', () => events.findLast(e => e.episode))
  })
  assert.deepEqual(pick(e, 'site', 'title', 'season', 'episode'), { site: 'primevideo', title: 'The Circle', season: 1, episode: 5 })
})

test('Prime Video: a muted trailer behind the page is not watching', async () => {
  const e = await seen('https://www.primevideo.com/detail/X', page({ title: 'Prime Video: The Circle', muted: true }), e => e.site === 'primevideo')
  assert.equal(e.state, 'idle')
})

test('schema.org: an episode, with its show', async () => {
  const e = await seen('https://www.disneyplus.com/play/1', page({ head: ld({ '@graph': [{ '@type': 'TVEpisode', name: 'Pilot', episodeNumber: '1', partOfSeries: { name: 'Series' }, partOfSeason: { seasonNumber: 3 } }] }) }), e => e.title)
  assert.deepEqual(pick(e, 'title', 'artist', 'season', 'episode'), { title: 'Pilot', artist: 'Series', season: 3, episode: 1 })
})

test('schema.org: a film, with its year and people', async () => {
  const e = await seen('https://tubitv.com/movies/1/film', page({ head: '<script type="application/ld+json">{broken</script>' + ld({ '@type': 'Movie', name: 'Rocketman', datePublished: '2019-05-31', director: { name: 'D' }, actor: [{ name: 'A' }, 'B', { name: 'C' }, { name: 'E' }] }) }), e => e.title)
  assert.deepEqual(pick(e, 'title', 'people', 'media_id'), { title: 'Rocketman (2019)', people: ['D', 'A', 'B', 'C'], media_id: '/movies/1/film' })
})

test('the page\'s title, without the site\'s words', async () => {
  const cr = await seen('https://www.crunchyroll.com/watch/1/x', page({ title: 'Black Clover | E1 - Asta y Yuno' }), e => e.title)
  assert.deepEqual(pick(cr, 'artist', 'season', 'episode', 'title'), { artist: 'Black Clover', season: 1, episode: 1, title: 'Asta y Yuno' })
  const vix = await seen('https://vix.com/es/video/1', page({ title: 'Ver La Casa gratis en línea | ViX' }), e => e.title)
  assert.equal(vix.title, 'La Casa')
})

test('a small video in a corner is not watching', async () => {
  const e = await seen('https://mubi.com/films/x', page({ title: 'X', size: '300px;height:170px' }), e => e.site === 'mubi')
  assert.equal(e.state, 'idle')
})

test('the dashboard links the browser, and a page on another port cannot', async () => {
  const ask = async (server, token) => {
    const p = await chrome.open(at(server) + '/')
    try {
      await until('the extension to say hello', () => p.run('document.documentElement?.dataset.misalatvExtension'))
      return await p.run(`new Promise(ok => {
        addEventListener('message', e => { if (/linked|failed/.test(e.data.type)) ok(e.data.type) })
        postMessage({ type: 'misalatv:token', token: '${token}' }, location.origin) })`)
    } finally { await p.close() }
  }
  const token = () => chrome.background("chrome.storage.local.get('token').then(s => s.token)")
  assert.equal(await ask(other, 'stolen'), 'misalatv:failed')
  assert.equal(await token(), 'first')
  assert.equal(await ask(home, 'second'), 'misalatv:linked')
  assert.equal(await token(), 'second')
})

test('the menu says how the link is', async () => {
  const menu = async (state, id) => {
    await chrome.background(`chrome.storage.local.set(${JSON.stringify(state)})`)
    const p = await chrome.open(`chrome-extension://${chrome.id}/popup.html`)
    try {
      return await until('the menu', async () => { const t = await p.run(`document.getElementById('${id}')?.textContent`); return t !== '…' && t })
    } finally { await p.close() }
  }
  const linked = { server: at(home), token: 'x', status: 'ok', away: null }
  assert.match(await menu(linked, 'state'), /^Linked to misala\.tv\.$/)
  assert.match(await menu({ ...linked, status: 'offline' }, 'state'), /not answering/)
  assert.match(await menu({ ...linked, status: 'unlinked' }, 'state'), /^Not linked/)
  assert.match(await menu({ ...linked, sent: { state: 'playing', title: 'A Film', artist: '' }, sentAt: Date.now() }, 'now'), /^A FilmPlaying$/)
})
