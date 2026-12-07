// Runs on the streaming sites: says what the page's video plays, every few
// seconds and on play / pause, to the extension's background, which sends
// it to MiSalaTV. It reads the page's media session (title, show or
// channel) and its <video> (position, length, size). Nothing else.
(() => {
  const SITES = [
    [/(^|\.)netflix\.com$/, 'netflix'],
    [/(^|\.)primevideo\.com$|(^|\.)amazon\./, 'primevideo'],
    [/(^|\.)youtube\.com$/, 'youtube'],
    [/(^|\.)hbomax\.com$|(^|\.)max\.com$/, 'hbomax'],
    [/(^|\.)disneyplus\.com$/, 'disneyplus'],
    [/(^|\.)tubitv\.com$/, 'tubi'],
    [/(^|\.)crunchyroll\.com$/, 'crunchyroll'],
    [/^tv\.apple\.com$/, 'appletv'],
    [/(^|\.)paramountplus\.com$/, 'paramount'],
    [/(^|\.)peacocktv\.com$/, 'peacock'],
    [/(^|\.)hulu\.com$/, 'hulu'],
    [/(^|\.)mubi\.com$/, 'mubi'],
    [/(^|\.)vix\.com$/, 'vix'],
    [/(^|\.)pluto\.tv$/, 'pluto'],
  ]
  const site = (SITES.find(([re]) => re.test(location.hostname)) || [])[1]
  if (!site) return

  // the main video: the largest one that has something loaded
  function mainVideo() {
    let best = null, area = 0
    for (const v of document.querySelectorAll('video')) {
      const r = v.getBoundingClientRect(), a = r.width * r.height
      if (v.readyState > 0 && a > area) { best = v; area = a }
    }
    // YouTube plays muted previews on its home page: only /watch counts
    if (site === 'youtube' && !/^\/(watch|live\/)/.test(location.pathname)) return null
    return best
  }

  function mediaId() {
    const u = new URL(location.href)
    if (site === 'netflix') return (u.pathname.match(/\/watch\/(\d+)/) || [])[1] || ''
    if (site === 'youtube') return u.searchParams.get('v') || (u.pathname.match(/^\/live\/([\w-]+)/) || [])[1] || ''
    return ''
  }

  function isAd() {
    if (site === 'youtube') return !!document.querySelector('#movie_player.ad-showing')
    return false
  }

  // Netflix's player names the title only while its controls show: keep it
  let seen = { id: '', title: '', show: '' }
  function pageTitle(id) {
    if (site !== 'netflix') return {}
    if (seen.id !== id) seen = { id, title: '', show: '' }
    const box = document.querySelector('[data-uia="video-title"]')
    if (box) {
      const h = box.querySelector('h4')
      const parts = [...box.querySelectorAll('span')].map(s => s.textContent.trim()).filter(Boolean)
      if (h) { seen.show = h.textContent.trim(); seen.title = parts.join(' ') }
      else seen.title = box.textContent.trim()
    }
    return seen.show ? { title: seen.title || seen.show, artist: seen.show } : { title: seen.title }
  }

  function report() {
    const v = mainVideo()
    let state = 'idle'
    if (v && !v.ended && v.currentTime > 0) state = v.paused ? 'paused' : 'playing'
    let md = null // what the page publishes, copied over by page.js
    try { md = JSON.parse(document.documentElement.dataset.misalatvMedia || 'null') } catch {}
    const id = mediaId()
    const fromPage = pageTitle(id)
    const ev = {
      state, site, media_id: id,
      title: (md && md.title) || fromPage.title || '',
      artist: (md && md.artist) || fromPage.artist || '',
      album: (md && md.album) || '',
      position: v ? v.currentTime : -1,
      duration: v && isFinite(v.duration) ? v.duration : 0,
      ad: isAd(),
      width: v ? v.videoWidth : 0,
      height: v ? v.videoHeight : 0,
    }
    try {
      chrome.runtime.sendMessage({ type: 'report', ev }).catch(() => {})
    } catch { clearInterval(timer) } // the extension was updated or removed: this copy stops
  }

  const timer = setInterval(report, 5000)
  for (const e of ['play', 'pause', 'ended', 'seeked'])
    document.addEventListener(e, () => setTimeout(report, 300), true)
  addEventListener('pagehide', () => {
    try { chrome.runtime.sendMessage({ type: 'gone' }).catch(() => {}) } catch {}
  })
  report()
})()
