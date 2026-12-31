// The background script and the manifest, without a browser: what is sent,
// where, and who may link.
import test from 'node:test'
import assert from 'node:assert/strict'
import vm from 'node:vm'
import { readFileSync } from 'node:fs'

const read = f => readFileSync(new URL('../' + f, import.meta.url), 'utf8')
const manifest = JSON.parse(read('manifest.json'))
const HOME = 'http://192.168.1.20:7791', RELAY = 'https://misala.tv/b/11111111-2222-3333-4444-555555555555'
const plain = x => JSON.parse(JSON.stringify(x))

// load runs background.js with a fake browser. answer(url, init) is the
// network: a status, [status, body], or 'down'.
function load(store = {}, answer = () => 200) {
  const on = {}, calls = [], badge = []
  const event = name => ({ addListener: f => (on[name] ??= []).push(f) })
  let now = Date.parse('2027-01-01T20:00:00Z')
  const ctx = {
    URL, console,
    Date: class extends Date { static now() { return now } },
    setTimeout: (f, ms) => { now += ms; setImmediate(f) },
    navigator: { userAgentData: { brands: [{ brand: 'Not)A;Brand', version: '8' }, { brand: 'Chromium', version: '143' }, { brand: 'Brave', version: '143' }] } },
    fetch: async (url, init = {}) => {
      calls.push({ url, ...init, body: init.body && JSON.parse(init.body) })
      const a = answer(url, init)
      if (a === 'down') throw new TypeError('Failed to fetch')
      const [status, body] = [].concat(a)
      return { ok: status < 300, status, json: async () => body, text: async () => String(body ?? '') }
    },
    chrome: {
      storage: { local: { get: async () => ({ ...store }), set: async o => { Object.assign(store, plain(o)) } } },
      runtime: { onMessage: event('message'), getManifest: () => manifest },
      permissions: { onAdded: event('added'), onRemoved: event('removed'), getAll: async () => ({ origins: ctx.granted }), contains: async () => ctx.allowed },
      tabs: { onRemoved: event('closed') },
      action: { setBadgeText: b => badge.push(b.text), setBadgeBackgroundColor() {} },
    },
    granted: manifest.content_scripts[0].matches, allowed: true,
  }
  vm.runInNewContext(read('background.js'), ctx)
  const settle = async () => { for (let i = 0; i < 40; i++) await new Promise(ok => setImmediate(ok)) }
  return {
    store, calls, badge, ctx, settle,
    pass: ms => { now += ms },
    report: async (tab, ev) => { on.message[0]({ type: 'report', ev }, { tab: { id: tab } }); await settle() },
    say: (msg, sender = {}) => new Promise(ok => { if (on.message[0](msg, sender, ok) !== true) ok() }),
    closed: id => on.closed.forEach(f => f(id)),
  }
}
const ev = (state, title, position = 10) => ({ state, title, site: 'netflix', position })
const linked = more => ({ server: HOME, token: 'secret', ...more })

test('nothing is sent before the browser is linked', async () => {
  const b = load()
  await b.report(1, ev('playing', 'A'))
  assert.equal(b.calls.length, 0)
})

test('what plays goes home with the token and the browser', async () => {
  const b = load(linked())
  await b.report(1, ev('playing', 'A'))
  assert.equal(b.calls.length, 1)
  assert.equal(b.calls[0].url, HOME + '/api/v1/browser/events')
  assert.equal(b.calls[0].headers.Authorization, 'Bearer secret')
  assert.deepEqual([b.calls[0].body.title, b.calls[0].body.browser, b.calls[0].body.version], ['A', 'Brave 143', manifest.version])
  assert.equal(b.store.status, 'ok')
})

test('the same report waits its turn: 5 s playing, 20 s paused; a change goes at once', async () => {
  const b = load(linked())
  await b.report(1, ev('playing', 'A', 10))
  b.pass(2000); await b.report(1, ev('playing', 'A', 12))
  assert.equal(b.calls.length, 1)
  b.pass(3000); await b.report(1, ev('playing', 'A', 15))
  assert.equal(b.calls.length, 2)
  await b.report(1, ev('paused', 'A', 15))
  assert.equal(b.calls.length, 3)
  b.pass(6000); await b.report(1, ev('paused', 'A', 15))
  assert.equal(b.calls.length, 3)
  b.pass(14000); await b.report(1, ev('paused', 'A', 15))
  assert.equal(b.calls.length, 4)
})

test('a playing tab wins over a paused one, until it closes or goes quiet', async () => {
  const b = load(linked())
  const last = () => b.calls.at(-1).body.title
  await b.report(1, ev('playing', 'Playing'))
  b.pass(20000); await b.report(2, ev('paused', 'Paused'))
  assert.equal(last(), 'Playing')
  b.closed(1)
  await b.report(2, ev('paused', 'Paused'))
  assert.equal(last(), 'Paused')
  await b.report(3, ev('playing', 'Quiet'))
  assert.equal(last(), 'Quiet')
  b.pass(31000); await b.report(2, ev('paused', 'Paused'))
  assert.equal(last(), 'Paused')
})

test('away from home it goes through misala.tv, and tries home again after 5 minutes', async () => {
  let home = 'down'
  const b = load(linked({ relay: RELAY }), url => (url.startsWith(HOME) ? home : 200))
  const tried = async () => { const n = b.calls.length; b.pass(6000); await b.report(1, ev('playing', 'A')); return b.calls.slice(n).map(c => c.url.replace('/api/v1/browser/events', '')) }
  assert.deepEqual(await tried(), [HOME, RELAY])
  assert.ok(b.store.away)
  assert.deepEqual(await tried(), [RELAY])
  home = 200
  b.pass(5 * 60000)
  assert.deepEqual(await tried(), [HOME])
  assert.equal(b.store.away, null)
})

for (const code of [404, 503, 504])
  test(`misala.tv answering ${code} means the computer at home is off`, async () => {
    const b = load(linked({ relay: RELAY }), url => (url.startsWith(HOME) ? 'down' : code))
    await b.report(1, ev('playing', 'A'))
    assert.equal(b.store.status, 'offline')
  })

test('401 says this browser is no longer linked', async () => {
  const b = load(linked(), () => 401)
  await b.report(1, ev('playing', 'A'))
  assert.equal(b.store.status, 'unlinked')
})

test('only misala.tv\'s own address may link this browser', async () => {
  const link = (from, server, store = {}) => {
    const b = load(store)
    return b.say({ type: 'link', server, token: 'new' }, { url: from }).then(ok => [ok, b.store.token])
  }
  assert.deepEqual(await link('http://127.0.0.1:7791/', 'http://127.0.0.1:7791'), [true, 'new'])
  assert.deepEqual(await link('http://localhost:7791/', 'http://localhost:7791'), [true, 'new'])
  assert.deepEqual(await link(HOME + '/', HOME, linked()), [true, 'new']) // the one it is linked to
  assert.deepEqual(await link('http://127.0.0.1:9999/', 'http://127.0.0.1:9999', linked()), [false, 'secret'])
  assert.deepEqual(await link('http://127.0.0.1:9999/', 'http://127.0.0.1:7791', linked()), [false, 'secret'])
})

test('linking to another computer: the code, the wait, the token', async () => {
  let asked = 0
  const b = load({}, (url, init) => (init.method === 'POST' ? [200, { id: 'x/1', code: '1234' }]
    : [200, ++asked < 3 ? { state: 'waiting' } : { state: 'allowed', token: 'new', device: 'd1', relay: RELAY }]))
  b.store.pairing = { state: 'asking', server: HOME, origin: 'http://192.168.1.20/*', at: b.ctx.Date.now() }
  await b.say({ type: 'pair' }); await b.settle()
  assert.equal(b.calls[1].url, HOME + '/api/v1/browser/pair/x%2F1')
  assert.deepEqual([b.store.server, b.store.token, b.store.device, b.store.relay, b.store.pairing], [HOME, 'new', 'd1', RELAY, null])
})

test('it does not ask for a code before the browser allows the address', async () => {
  const b = load()
  b.ctx.allowed = false
  b.store.pairing = { state: 'asking', server: HOME, origin: 'http://192.168.1.20/*', at: b.ctx.Date.now() }
  await b.say({ type: 'pair' }); await b.settle()
  assert.equal(b.calls.length, 0)
})

test('the button shows "!" only while a site is not allowed', async () => {
  const b = load(); await b.settle()
  assert.equal(b.badge.at(-1), '')
  b.ctx.granted = []; b.ctx.allowed = false
  await vm.runInContext('badge()', b.ctx)
  assert.equal(b.badge.at(-1), '!')
})

test('every site in the manifest is one watch.js knows, in both lists', () => {
  const [watch, page] = manifest.content_scripts
  assert.deepEqual(watch.matches, page.matches)
  for (const m of watch.matches) {
    const u = new URL(m.replace('*', ''))
    let site
    const nothing = { addEventListener() {}, querySelector: () => null, querySelectorAll: () => [], title: '', documentElement: { dataset: {} } }
    vm.runInNewContext(read('watch.js'), {
      location: u, document: nothing, URL, addEventListener() {}, setInterval() {}, setTimeout() {},
      MutationObserver: class { observe() {} },
      chrome: { runtime: { sendMessage: async msg => { site = msg.ev.site } } },
    })
    assert.ok(site, m + ' is not a site watch.js knows')
  }
})
