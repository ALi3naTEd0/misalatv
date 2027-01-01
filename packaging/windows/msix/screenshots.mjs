// The listing's pictures (screenshots/*.png): a misala.tv of its own in a
// temporary folder, with an invented history of the Blender open movies.
//   node screenshots.mjs <misalatv binary>        needs Chrome
import { spawn } from 'node:child_process'
import { DatabaseSync } from 'node:sqlite'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'

const bin = path.resolve(process.argv[2]), out = import.meta.dirname + '/screenshots'
const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'misala-shots-'))
const PORT = 7899, CDP = 9471, url = `http://127.0.0.1:${PORT}/`
// an evening, whatever the time here: the zone where it is past 9 PM
const ahead = (21 - new Date().getUTCHours() + 36) % 24 - 12
const env = { ...process.env, TZ: 'Etc/GMT' + (ahead > 0 ? '-' : '+') + Math.abs(ahead) }
const nap = ms => new Promise(f => setTimeout(f, ms))
const img = (size, f) => `https://image.tmdb.org/t/p/${size}/${f}`

// id, title, year, minutes, poster
const films = [
  [45745, 'Sintel', 2010, 15, 'l98Zns4oQe1BSvbF4hJ8oL6VSf0.jpg'],
  [133701, 'Tears of Steel', 2012, 12, '8qy3jRmaHR7f8VZh3iXCqCWfFsH.jpg'],
  [10378, 'Big Buck Bunny', 2008, 10, 'i9jJzvoXET4D9pOkoEwncSdNNER.jpg'],
  [358332, 'Cosmos Laundromat', 2015, 12, '5ZXi0oitpEgAdoJglFTc5SZF9nt.jpg'],
  [891761, 'Sprite Fright', 2024, 11, 'AjWJQOogG4Irpff6K49tzrUTb1s.jpg'],
  [9761, 'Elephants Dream', 2006, 11, '9zROtU9TkpZQrOuEaMAp68FOWLK.jpg'],
  [457784, 'Agent 327: Operation Barbershop', 2017, 4, 'tSIMZK9XZSIb1dL3iQeTESEZvHw.jpg'],
  [406956, 'Caminandes: Llamigos', 2016, 3, '753kJbZ5iS7DUomTKX9qF5Cs5NY.jpg'],
]
const art = JSON.parse(fs.readFileSync(import.meta.dirname + '/screenshots.json'))
const apps = [['com.plexapp.android', 'Plex', 1], ['com.jellyfin.androidtv', 'Jellyfin', 1], ['web.youtube', 'YouTube', 2], ['org.xbmc.kodi', 'Kodi', 1]]

const start = () => spawn(bin, ['server', '-config', dir + '/config.toml', '-listen', `127.0.0.1:${PORT}`, '-no-browser'], { env, stdio: 'ignore' })
const up = async () => { for (let i = 0; i < 50; i++) { if (await fetch(url).then(r => r.ok, () => false)) return; await nap(200) } throw new Error('misala.tv did not start') }
const stop = p => new Promise(f => { p.on('exit', f); p.kill() })

fs.writeFileSync(dir + '/config.toml', 'presence = "off"\nlanguage = "en-US"\n')
let server = start(); await up(); await stop(server) // makes the database
const db = new DatabaseSync(dir + '/misalatv.db'), now = Date.now(), min = 60e3, day = 1440 * min
db.exec(`INSERT INTO devices(id,user_id,kind,name,created_at) VALUES (1,1,'androidtv','Living room TV',${now}),(2,1,'browser','Laptop',${now})`)
db.exec("INSERT OR REPLACE INTO settings(user_id,key,value) VALUES (1,'setup_done','1')")
const ses = db.prepare(`INSERT INTO sessions(id,user_id,device_id,source_key,app_id,app_name,started_at,last_seen_at,last_play_at,ended_at,played_ms,state)
  VALUES (?,1,?,?,?,?,?,?,?,?,?,'closed')`)
const item = db.prepare(`INSERT INTO items(session_id,kind,title,year,tmdb,poster,runtime_min) VALUES (?,'movie',?,?,?,?,?)`)
let id = 0
const watch = (f, a, at) => {
  const [tmdb, title, year, m, poster] = films[f], [app, name, dev] = apps[a], end = at + m * min
  ses.run(++id, dev, 'shot:' + id, app, name, at, end, end, end, m * min)
  item.run(id, title, year, tmdb, img('w342', poster), m)
}
const tonight = now - 6.2 * min // Sintel, playing now (played below)
for (let d = 40; d >= 1; d--) { // the nights before, some without anything
  if (d % 6 === 5) continue
  let at = tonight - d * day - (30 + d % 4 * 11) * min
  for (let k = 0; k < 2 + d % 3; k++) { const f = (d * 3 + k * 5 + 4) % films.length; watch(f, [0, 1, 0, 3, 1, 2][(d + k) % 6], at); at += (films[f][3] + 4) * min }
}
watch(3, 1, tonight - 190 * min); watch(2, 2, tonight - 120 * min); watch(1, 0, tonight - 40 * min)
db.close()
server = start(); await up()

const chrome = spawn('google-chrome-stable', ['--headless=new', '--hide-scrollbars', '--no-first-run', `--remote-debugging-port=${CDP}`, `--user-data-dir=${dir}/chrome`, 'about:blank'], { env, stdio: 'ignore' })
let tab
for (let i = 0; i < 50 && !tab; i++) { await nap(200); tab = (await fetch(`http://127.0.0.1:${CDP}/json`).then(r => r.json(), () => [])).find(t => t.type === 'page') }
const ws = new WebSocket(tab.webSocketDebuggerUrl); await new Promise(f => (ws.onopen = f))
let n = 0; const wait = {}
ws.onmessage = m => { const d = JSON.parse(m.data); wait[d.id]?.(d.result) }
const call = (method, params = {}) => new Promise(f => { wait[++n] = f; ws.send(JSON.stringify({ id: n, method, params })) })

// What plays, and the pictures TMDB would give: laid over this server's answers.
const [s, title, year, m, poster] = films[0], pos = 6.2 * 60
const q = { resolution: '4K', grade: 'UHD', hdr: 'HDR', codec: 'HEVC', width: 3840, height: 2160, label: '4K HDR', audio: 'Dolby Digital+ 5.1 · 640 kbps' }
const live = { id: 9999, device: { id: 1, kind: 'androidtv', name: 'Living room TV' }, app: { id: apps[0][0], name: 'Plex' }, started_at: new Date(tonight), last_seen_at: new Date(now), open: true,
  played_secs: pos, live_position_secs: pos, progress: pos / (m * 60), duration_secs: m * 60, ends_at: new Date(tonight + m * min), quality: q,
  items: [{ id: 9999, kind: 'movie', title, year, poster: img('w342', poster), runtime_min: m, ids: { tmdb: s }, links: [], deliveries: {} }] }
await call('Page.enable')
await call('Page.addScriptToEvaluateOnNewDocument', { source: `(() => {
  addEventListener('DOMContentLoaded', () => document.head.insertAdjacentHTML('beforeend', '<style>html{scrollbar-gutter:auto!important;scrollbar-width:none}</style>'))
  const real = fetch, live = ${JSON.stringify(live)}, art = ${JSON.stringify(art)}
  window.fetch = async (u, o) => {
    const p = String(u), json = v => new Response(JSON.stringify(v), { headers: { 'Content-Type': 'application/json' } })
    const a = p.match(/\\/art\\/\\w+\\/(\\d+)/); if (a) return json(art[a[1]] ?? {})
    const r = await real(u, o)
    if (p.includes('/now')) return json({ ...await r.json(), sessions: [live] })
    if (p.includes('/history') && !p.includes('before')) { const h = await r.json(); return json({ ...h, sessions: [live, ...h.sessions] }) }
    return r
  } })()` })
await call('Emulation.setDeviceMetricsOverride', { width: 1600, height: 900, deviceScaleFactor: 1, mobile: false })
const last = new Date(now + ahead * 60 * min).getUTCMonth() === 0 // in January the year to show is the one before
for (const [file, at, then] of [['1-now', '#/'], ['2-history', '#/history'], ['3-insights', '#/insights'],
  ['4-year', '#/recap', last && `document.querySelector('[aria-label="Previous year"]').click()`]]) {
  await call('Page.navigate', { url: 'about:blank' }); await call('Page.navigate', { url: url + at }); await nap(2500)
  if (then) { await call('Runtime.evaluate', { expression: then }); await nap(2000) }
  const shot = await call('Page.captureScreenshot', { format: 'png' })
  fs.writeFileSync(`${out}/${file}.png`, Buffer.from(shot.data, 'base64'))
}
ws.close(); await stop(chrome); await stop(server)
fs.rmSync(dir, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 })
