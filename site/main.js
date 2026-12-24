// Small touches: sections fade in, the hero's episode plays and gets sent,
// and the search box types. Nothing here is needed to read the page.
const still = matchMedia('(prefers-reduced-motion: reduce)').matches

const io = new IntersectionObserver((entries) => {
  for (const e of entries) {
    if (!e.isIntersecting) continue
    e.target.classList.add('in')
    e.target.querySelectorAll('.typing').forEach(type)
    io.unobserve(e.target)
  }
}, { threshold: 0.18 })
document.querySelectorAll('.reveal').forEach((el) => io.observe(el))

// the hero: what plays, one title after another. Each plays from 76 %, and
// past 80 % it is sent. The page itself carries the first one.
const plays = [
  { pic: '', app: 'Netflix', tv: 'Living room TV', title: 'Stranger Things', ep: 'Season 2, episode 4, “Will the Wise”', q: '4K · HDR10 · Dolby Digital+ 5.1', min: 46 },
  { pic: '24Ov8wnusgnzXwjV1eDm0Lzo5da', app: 'Plex', tv: 'Living room TV', title: 'Dune: Part Two', ep: '2024, movie', q: '4K · Dolby Vision · Dolby Atmos', min: 167 },
  { pic: 'coaPCIqQBPUZsOnJcWZxhaORcDT', app: 'Prime Video', tv: 'Bedroom TV', title: 'Fallout', ep: 'Season 1, episode 1, “The End”', q: '4K · HDR10 · Dolby Digital+ 5.1', min: 74 },
  { pic: 'lY2DhbA7Hy44fAKddr06UrXWWaQ', app: 'HBO Max', tv: 'Living room TV', title: 'The Last of Us', ep: 'Season 1, episode 3, “Long, Long Time”', q: '4K · Dolby Vision · Dolby Atmos', min: 76 },
]
const hero = (id) => document.getElementById(`hero-${id}`)
const now = document.querySelector('.hero-now')
const pics = document.querySelector('.hero-pic')
const two = (n) => String(n).padStart(2, '0')
const fmt = (s) => (s >= 3600 ? `${Math.floor(s / 3600)}:${two(Math.floor(s / 60) % 60)}` : Math.floor(s / 60)) + `:${two(s % 60)}`
let playing = 0
let secs = 0
let stopped = still
function draw() {
  const p = plays[playing]
  const total = p.min * 60
  const at = Math.round(total * (0.76 + secs * 0.01))
  hero('progress').style.width = `${(at / total) * 100}%`
  hero('time').textContent = `${fmt(at)} / ${fmt(total)}`
  hero('left').textContent = `${Math.ceil((total - at) / 60)} min left`
  hero('sent').classList.toggle('on', at / total >= 0.8 || still)
}
let turn = 0
async function show(n) {
  const mine = ++turn
  const p = plays[n]
  dots.forEach((b, i) => b.setAttribute('aria-current', String(i === n)))
  const pic = pics.children[n]
  if (!pic.dataset.ready && p.pic) {
    // the picture comes only when its turn does, and is whole before it shows
    const img = new Image()
    img.src = `https://image.tmdb.org/t/p/${innerWidth > 1280 ? 'w1920_and_h1080_multi_faces' : 'w1280'}/${p.pic}.jpg`
    try { await img.decode() } catch { if (mine === turn) dots.forEach((b, i) => b.setAttribute('aria-current', String(i === playing))); return }
    pic.style.backgroundImage = `url(${img.src})`
    pic.dataset.ready = '1'
  }
  if (mine !== turn) return
  ;[...pics.children].forEach((el, i) => el.classList.toggle('on', i === n))
  now.classList.add('swap')
  setTimeout(() => {
    if (mine !== turn) return
    playing = n
    secs = 0
    hero('app').textContent = `Now on ${p.app}`
    hero('tv').textContent = p.tv
    hero('title').textContent = p.title
    hero('ep').textContent = p.ep
    hero('q').textContent = p.q
    draw()
    now.classList.remove('swap')
  }, still ? 0 : 350)
}
const dots = plays.map((p, i) => {
  if (i) pics.append(document.createElement('i'))
  const b = document.createElement('button')
  b.type = 'button'
  b.setAttribute('aria-label', p.title)
  b.setAttribute('aria-current', String(i === 0))
  b.addEventListener('click', () => show(i))
  hero('dots').append(b)
  return b
})
if (!still) {
  // what moves by itself can be stopped
  const stop = document.createElement('button')
  stop.type = 'button'
  stop.className = 'stop'
  stop.setAttribute('aria-label', 'Pause')
  stop.addEventListener('click', () => {
    stopped = !stopped
    stop.setAttribute('aria-pressed', String(stopped))
    stop.setAttribute('aria-label', stopped ? 'Play' : 'Pause')
  })
  hero('dots').append(stop)
  setInterval(() => {
    if (stopped || document.hidden) return
    secs++
    if (secs % 9 === 0) show((playing + 1) % plays.length)
    else draw()
  }, 1000)
}
hero('dots').hidden = false
draw()

function type(el) {
  const text = el.dataset.text || ''
  if (still) { el.textContent = text; return }
  let i = 0
  const step = () => {
    el.textContent = text.slice(0, ++i)
    if (i < text.length) setTimeout(step, 90 + Math.random() * 80)
  }
  setTimeout(step, 400)
}

// Get the server: straight links to the newest beta's files, and the
// visitor's system marked. Without GitHub, the cards keep the releases page.
// Windows goes to the Microsoft Store and Linux to its repository (index.html).
const files = { macos: /_macos\.pkg$/ }
const apps = { phone: /^misalatv-phone_.*\.apk$/, tv: /^misalatv-androidtv_.*\.apk$/ }
const ua = navigator.userAgent
const mine = /Windows/.test(ua) ? 'windows' : /Mac OS X/.test(ua) && !/iPhone|iPad/.test(ua) ? 'macos' : /Linux/.test(ua) && !/Android/.test(ua) ? 'linux' : ''
const myCard = mine && document.querySelector(`.os[data-os="${mine}"]`)
if (myCard) myCard.classList.add('mine')
// The extension's cards go to the browsers' stores (index.html), always
// Chrome first; the visitor's own is marked
const isFirefox = /Firefox\//.test(ua)
const myExt = document.querySelector(`.ext[data-ext="${isFirefox ? 'firefox' : 'chrome'}"]`)
if (myExt) myExt.classList.add('mine')
fetch('https://api.github.com/repos/ALi3naTEd0/misalatv/releases?per_page=30')
  .then((r) => (r.ok ? r.json() : []))
  .then((list) => {
    list = list.filter((r) => !r.draft)
    // the extension's releases ("extension-v0.1.10") are not MiSalaTV's
    const rel = list.find((r) => !r.tag_name.startsWith('extension-'))
    if (!rel) return
    const cards = [
      ...Object.entries(files).map(([os, re]) => [`.os[data-os="${os}"]`, re]),
      ...Object.entries(apps).map(([app, re]) => [`.os[data-app="${app}"]`, re]),
    ]
    for (const [sel, re] of cards) {
      const a = rel.assets.find((x) => re.test(x.name))
      const card = document.querySelector(sel)
      if (!a || !card) continue
      card.href = a.browser_download_url
      const dl = card.querySelector('.dl')
      dl.textContent = `Download ${rel.tag_name} · ${Math.round(a.size / 1e6)} MB`
      dl.hidden = false
    }
    const note = document.getElementById('release-note')
    const when = new Date(rel.published_at).toLocaleDateString(undefined, { year: 'numeric', month: 'long', day: 'numeric' })
    const b = document.createElement('b'); b.textContent = rel.tag_name
    const all = document.createElement('a'); all.href = rel.html_url; all.textContent = 'all files'
    note.prepend(b, `, ${when}. Other systems and ARM: `, all, '. ')
  })
  .catch(() => {})

// the bar at the top: how far down the page you are
const scrollbar = document.querySelector('.scrollbar')
const nav = document.querySelector('.nav')
const onScroll = () => {
  const max = document.documentElement.scrollHeight - innerHeight
  scrollbar.style.setProperty('--p', max > 0 ? scrollY / max : 0)
  nav.classList.toggle('solid', scrollY > 30)
}
addEventListener('scroll', onScroll, { passive: true })
onScroll()

// the story: the beat in the middle of the screen picks the scene
const story = document.getElementById('story')
const beats = [...document.querySelectorAll('.beat')]
const pct = story.querySelector('.pct')
let counting = 0
function showScene(n) {
  if (story.dataset.scene === n) return
  story.dataset.scene = n
  beats.forEach((b) => b.classList.toggle('on', b.dataset.scene === n))
  cancelAnimationFrame(counting)
  if (n !== '3') { pct.textContent = '0%'; return }
  const t0 = performance.now(), dur = still ? 0 : 2400
  const step = (t) => {
    const k = dur ? Math.min(1, (t - t0) / dur) : 1
    pct.textContent = `${Math.round(92 * (1 - Math.pow(1 - k, 3)))}%`
    if (k < 1) counting = requestAnimationFrame(step)
  }
  counting = requestAnimationFrame(step)
}
const beatIO = new IntersectionObserver((entries) => {
  for (const e of entries) if (e.isIntersecting) showScene(e.target.dataset.scene)
}, { rootMargin: '-45% 0px -45% 0px' })
beats.forEach((b) => beatIO.observe(b))
showScene('1')

// the account: one email link signs you in, or makes the account if it's new.
// It works where misala.tv answers; elsewhere (a local preview) it goes there.
const ACCOUNT = 'https://misalatv-api.edfortuny-66a.workers.dev/account'
const form = document.getElementById('acc-form')
const msg = document.getElementById('acc-msg')
const send = document.getElementById('acc-send')
const here = location.origin === new URL(ACCOUNT).origin
document.querySelectorAll('.tabs button').forEach((b) => b.addEventListener('click', () => {
  document.querySelectorAll('.tabs button').forEach((x) => x.setAttribute('aria-selected', String(x === b)))
  const up = b.dataset.tab === 'up'
  send.textContent = up ? 'Email me a link' : 'Email me a sign-in link'
  document.getElementById('acc-passkey').textContent = up ? 'Use a passkey' : 'Sign in with a passkey'
  msg.textContent = ''; msg.className = 'acc-msg muted small'
}))
form.addEventListener('submit', async (ev) => {
  ev.preventDefault()
  const email = document.getElementById('acc-email').value.trim()
  if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(email)) { msg.textContent = 'That email doesn’t look right.'; msg.className = 'acc-msg small err'; return }
  if (!here) { location.href = ACCOUNT; return }
  send.disabled = true
  try {
    const r = await fetch('/auth/email', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ email }) })
    const b = await r.json().catch(() => ({}))
    msg.textContent = b.message || b.error || (r.ok ? 'Check your email.' : 'Something went wrong. Try again in a minute.')
    msg.className = `acc-msg small ${r.ok ? 'ok' : 'err'}`
  } catch {
    msg.textContent = 'No connection. Try again.'; msg.className = 'acc-msg small err'
  } finally { send.disabled = false }
})

// How it works: the funnel is the same from a TV or from the browser; the
// switch changes the screen in the middle and the steps under it.
const flow = document.querySelector('#how .flow')
const sources = {
  tv: { icon: '#lg-googletv', wide: 'Google TV · Android TV', narrow: 'Google · Android TV', label: 'on your TVs' },
  browser: { icon: '#lg-browser', wide: 'Browser · Chrome, Firefox', narrow: 'Chrome · Firefox', label: 'in your browser' },
}
const stepsHow = [...document.querySelectorAll('#how .steps li[data-browser]')]
stepsHow.forEach((li) => { li.dataset.tv = li.innerHTML })
document.querySelectorAll('.flowswitch button').forEach((btn) => {
  btn.addEventListener('click', () => {
    const src = sources[btn.dataset.src]
    document.querySelectorAll('.flowswitch button').forEach((b) => b.setAttribute('aria-pressed', String(b === btn)))
    flow.classList.add('swapping')
    setTimeout(() => {
      flow.querySelectorAll('.flow-svg').forEach((svg) => {
        const dev = svg.querySelector('.dev:not(.opt)')
        dev.querySelector('use').setAttribute('href', src.icon)
        dev.querySelector('text').textContent = svg.classList.contains('narrow') ? src.narrow : src.wide
        svg.setAttribute('aria-label', `Streaming apps, Plex, Jellyfin, Emby and Kodi ${src.label} flow into MiSalaTV at home, which sends your history to Trakt, Simkl and Discord.`)
      })
      stepsHow.forEach((li) => { li.innerHTML = btn.dataset.src === 'browser' ? li.dataset.browser : li.dataset.tv })
      flow.classList.remove('swapping')
    }, 250)
  })
})

// the shelf keeps going: a copy of each row closes the loop, and Pause stops
// it (moving content must be stoppable)
document.querySelectorAll('.mq-track').forEach((t) => {
  for (const img of [...t.children]) {
    const c = img.cloneNode(true)
    c.alt = ''
    c.setAttribute('aria-hidden', 'true')
    t.appendChild(c)
  }
})
const pause = document.querySelector('.mq-pause')
pause?.addEventListener('click', () => {
  const on = pause.getAttribute('aria-pressed') !== 'true'
  pause.setAttribute('aria-pressed', String(on))
  pause.querySelector('.txt').textContent = on ? 'Play' : 'Pause'
  document.querySelectorAll('.mq').forEach((el) => el.classList.toggle('paused', on))
})

// The demo video: fetched whole when it comes on screen, as the host does not
// serve byte ranges and Safari plays nothing without them. It plays while
// on screen, not with reduced motion; with data saving it waits for a press.
const demo = document.querySelector('#demo video')
if (demo) {
  let loading, byUser = false, ours = false
  const load = () => loading ??= fetch(demo.dataset.src)
    .then((r) => { if (!r.ok) throw r.status; return r.blob() })
    .then((b) => { demo.src = URL.createObjectURL(b) })
    .catch(() => { demo.src = demo.dataset.src })
  const saving = navigator.connection?.saveData
  if (saving) demo.addEventListener('click', () => load().then(() => demo.play().catch(() => {})), { once: true })
  else new IntersectionObserver(([e], o) => { if (e.isIntersecting) { o.disconnect(); load() } }).observe(demo)
  demo.addEventListener('pause', () => { byUser = !ours; ours = false })
  demo.addEventListener('play', () => { byUser = false })
  if (!still && !saving) new IntersectionObserver(([e]) => {
    if (e.isIntersecting) { if (!byUser) load().then(() => demo.play().catch(() => {})) }
    else if (!demo.paused) { ours = true; demo.pause() }
  }, { threshold: 0.4 }).observe(demo)
}
