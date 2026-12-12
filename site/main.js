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

// the hero: 31:12 of 46:00, ticking; past 80 % it is sent
const total = 46 * 60
let at = 31 * 60 + 12
const bar = document.getElementById('hero-progress')
const clock = document.getElementById('hero-time')
const sent = document.getElementById('hero-sent')
const fmt = (s) => `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`
function tick() {
  at = at >= total ? 31 * 60 + 12 : at + (still ? 0 : 9)
  bar.style.width = `${(at / total) * 100}%`
  clock.textContent = `${fmt(at)} / ${fmt(total)}`
  sent.classList.toggle('on', at / total >= 0.8 || still)
}
tick()
if (!still) setInterval(tick, 1000)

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
// visitor's system first. Without GitHub, the cards keep the releases page.
const files = { linux: /_linux_amd64\.tar\.gz$/, macos: /_macos\.pkg$/, windows: /_windows_setup\.exe$/ }
const apps = { phone: /^misalatv-phone_.*\.apk$/, tv: /^misalatv-androidtv_.*\.apk$/ }
const ua = navigator.userAgent
const mine = /Windows/.test(ua) ? 'windows' : /Mac OS X/.test(ua) && !/iPhone|iPad/.test(ua) ? 'macos' : /Linux/.test(ua) && !/Android/.test(ua) ? 'linux' : ''
const oses = document.querySelector('.oses')
const myCard = mine && document.querySelector(`.os[data-os="${mine}"]`)
if (myCard) { myCard.classList.add('mine'); oses.prepend(myCard) }
// The extension has its own releases ("extension-v0.1.10"): the Firefox
// card takes the signed .xpi when there is one, else the zip.
// Chrome's card goes to the Chrome Web Store (index.html); Firefox's to the release
const extFiles = { firefox: [/^misalatv-firefox-.*\.xpi$/, /^misalatv-firefox-.*\.zip$/] }
const isFirefox = /Firefox\//.test(ua)
const exts = document.querySelector('.exts')
const myExt = document.querySelector(`.ext[data-ext="${isFirefox ? 'firefox' : 'chrome'}"]`)
if (exts && myExt) { myExt.classList.add('mine'); exts.prepend(myExt) }
fetch('https://api.github.com/repos/ALi3naTEd0/misalatv/releases?per_page=30')
  .then((r) => (r.ok ? r.json() : []))
  .then((list) => {
    list = list.filter((r) => !r.draft)
    const ext = list.find((r) => r.tag_name.startsWith('extension-'))
    if (ext) {
      for (const [name, res] of Object.entries(extFiles)) {
        const a = res.map((re) => ext.assets.find((x) => re.test(x.name))).find(Boolean)
        const card = document.querySelector(`.ext[data-ext="${name}"]`)
        if (!a || !card) continue
        card.href = a.browser_download_url
        const dl = card.querySelector('.dl')
        dl.textContent = `Download ${ext.tag_name.replace('extension-', '')}${a.name.endsWith('.xpi') ? '' : ' · zip'}`
        dl.hidden = false
      }
    }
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
const onScroll = () => {
  const max = document.documentElement.scrollHeight - innerHeight
  scrollbar.style.setProperty('--p', max > 0 ? scrollY / max : 0)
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
// both it and the hero's wall (moving content must be stoppable)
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
  document.querySelectorAll('.mq, .wall').forEach((el) => el.classList.toggle('paused', on))
})
