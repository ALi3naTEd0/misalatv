// What every page of the site shares: sections fade in, the download cards
// get their files and the bar at the top fills. main.js is the home's.
const still = matchMedia('(prefers-reduced-motion: reduce)').matches

const io = new IntersectionObserver((entries) => {
  for (const e of entries) {
    if (!e.isIntersecting) continue
    e.target.classList.add('in')
    e.target.querySelectorAll('.typing').forEach((x) => type(x)) // main.js: the home's search box
    io.unobserve(e.target)
  }
}, { threshold: 0.18 })
document.querySelectorAll('.reveal').forEach((el) => io.observe(el))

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
    note?.prepend(b, `, ${when}. Other systems and ARM: `, all, '. ')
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
