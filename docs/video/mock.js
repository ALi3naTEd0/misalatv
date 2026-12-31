// The dashboard with invented data and a clock the stage moves.
(() => {
  const RD = Date, base = new RD(); base.setHours(21, 12, 0, 0)
  const T0 = base.getTime(); window.__ms = 0
  const now = () => T0 + window.__ms
  window.Date = class extends RD { constructor(...a) { a.length ? super(...a) : super(now()) } static now() { return now() } }
  const iso = ms => new RD(ms).toISOString()
  const ticks = []; window.setInterval = f => ticks.push(f); window.clearInterval = () => {}
  window.__tick = () => ticks.forEach(f => f())
  const L = (id, imdb) => ['imdb', 'tmdb', 'trakt', 'simkl'].map(site => ({ site, name: { imdb: 'IMDb', tmdb: 'TMDB', trakt: 'Trakt', simkl: 'Simkl' }[site], url: '#' }))
  const film = (id, title, year, poster, min, sent) => ({ id, kind: 'movie', title, year, poster: '/img/' + poster, runtime_min: min, ids: { tmdb: id }, links: L(),
    deliveries: sent ? { trakt: { status: 'added', updated_at: iso(T0) }, simkl: { status: 'added', updated_at: iso(T0) } } : {} })
  const q = { resolution: '4K', grade: 'UHD', hdr: 'HDR', codec: 'HEVC', width: 3840, height: 2160, label: '4K HDR', audio: 'Dolby Digital+ 5.1 · 640 kbps' }
  const tv = { id: 1, kind: 'androidtv', name: 'Living room TV' }, H = 3600e3
  const past = [
    { id: 2, device: { id: 2, kind: 'browser', name: 'Laptop' }, app: { id: 'web.youtube', name: 'YouTube' }, at: T0 - 5.2 * H, secs: 596, it: film(10378, 'Big Buck Bunny', 2008, 'i9jJzvoXET4D9pOkoEwncSdNNER.jpg', 10, true) },
    { id: 1, device: tv, app: { id: 'com.jellyfin', name: 'Jellyfin' }, at: T0 - 9.1 * H, secs: 732, it: film(358332, 'Cosmos Laundromat', 2015, '5ZXi0oitpEgAdoJglFTc5SZF9nt.jpg', 12, true) },
  ].map(p => ({ id: p.id, device: p.device, app: p.app, started_at: iso(p.at), ended_at: iso(p.at + p.secs * 1e3), last_seen_at: iso(p.at + p.secs * 1e3), open: false, played_secs: p.secs, items: [p.it], quality: p.id === 1 ? q : undefined }))
  window.__s = { on: false, pos: 0, done: false }
  const TOTAL = 888
  const sintel = () => {
    const s = window.__s, start = now() - s.pos * 1e3
    return { id: 3, device: tv, app: { id: 'com.plexapp.android', name: 'Plex' }, started_at: iso(start), ended_at: s.done ? iso(now()) : undefined, last_seen_at: iso(now()), open: !s.done,
      played_secs: s.pos, live_position_secs: s.done ? undefined : s.pos, progress: s.done ? undefined : s.pos / TOTAL, duration_secs: TOTAL, ends_at: iso(now() + (TOTAL - s.pos) * 1e3), quality: q, items: [film(45745, 'Sintel', 2010, 'l98Zns4oQe1BSvbF4hJ8oL6VSf0.jpg', 15, s.done)] }
  }
  const art = { 45745: ['msqeiEyIRpPAtrCeRGFNZQ9tkJL.jpg', 'p3NwyW8Jf5AGmKk5B0K69MhiMWv.png'], 10378: ['xtdybjRRZ15mCrPOvEld305myys.jpg'], 358332: ['f2wABsgj2lIR2dkDEfBZX8p4Iyk.jpg'] }
  const plots = { 45745: 'A girl crosses the world to find the dragon she once saved.' }
  const answer = u => {
    const st = iso(now()), s = window.__s
    if (u.includes('/status')) return { version: '0.1.0', server_time: st, sinks: ['trakt', 'simkl'], read_only: false, identify: true, discord: 'on', devices: [{ ...tv, state: { state: s.on ? 'playing' : 'idle' } }] }
    if (u.includes('/now')) return { server_time: st, sessions: s.on && !s.done ? [sintel()] : [] }
    if (u.includes('/history')) return { server_time: st, sessions: s.on ? [sintel(), ...past] : past }
    if (u.includes('/art/')) { const a = art[u.split('/').pop()]; return a ? { overview: plots[u.split('/').pop()], backdrop: '/img/' + a[0], logo: a[1] && '/img/' + a[1] } : {} }
    if (u.includes('/insights')) return { days: 30, from: st, hours: 0, sessions: 0, movies: { n: 0, hours: 0 }, episodes: { n: 0, hours: 0 }, sent: 0, services: [], weeks: [], top_shows: [], currency: 'USD' }
    if (u.includes('/ratings')) return { ratings: {}, send: [], can_send: [] }
    return []
  }
  window.fetch = async u => new Response(JSON.stringify(answer(String(u))), { status: 200, headers: { 'Content-Type': 'application/json' } })
  Object.defineProperty(navigator, 'serviceWorker', { value: { register: async () => ({}), addEventListener() {}, getRegistrations: async () => [] } })
  addEventListener('DOMContentLoaded', () => { const st = document.createElement('style'); st.textContent = '*,*::before,*::after{transition:none!important;animation:none!important}html{scrollbar-width:none;scroll-behavior:auto!important}'; document.head.append(st) })
})()
