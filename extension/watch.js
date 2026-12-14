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
    [/(^|\.)usanetwork\.com$/, 'usanetwork'],
    [/^tv\.nrk\.no$/, 'nrk'],
  ]
  const site = (SITES.find(([re]) => re.test(location.hostname)) || [])[1]
  if (!site) return

  // Where a site plays its titles: elsewhere a video is a preview (Netflix's
  // and YouTube's home pages play trailers and previews on their own).
  const WATCH = {
    netflix: /^\/watch\//,
    youtube: /^\/(watch|live\/)/,
    hbomax: /^\/video\/watch\//,
    crunchyroll: /\/watch\//,
    vix: /\/video\//,
    disneyplus: /\/(play|video)\//,
    tubi: /\/(movies|tv-shows|series)\//,
    pluto: /\/(movies|series|on-demand)\//,
    nrk: /^\/(program\/|serie\/.+\/episode\/)/,
  }

  // the main video: the largest one that has something loaded and fills a
  // good part of the window (not a corner preview)
  function mainVideo() {
    if (WATCH[site] && !WATCH[site].test(location.pathname)) return null
    let best = null, area = 0
    for (const v of document.querySelectorAll('video')) {
      const r = v.getBoundingClientRect(), a = r.width * r.height
      if (v.readyState > 0 && a > area) { best = v; area = a }
    }
    if (!best || area < 0.25 * innerWidth * innerHeight) return null
    // Prime plays its trailers muted behind the page; its player has sound
    if (site === 'primevideo' && best.muted) return null
    if (site === 'nrk' && nrkTrailer(best)) return null
    return best
  }

  function mediaId() {
    const u = new URL(location.href)
    if (site === 'netflix') return (u.pathname.match(/\/watch\/(\d+)/) || [])[1] || ''
    if (site === 'youtube') return u.searchParams.get('v') || (u.pathname.match(/^\/live\/([\w-]+)/) || [])[1] || ''
    if (site === 'nrk') return (u.pathname.match(/\/(?:program|episode)\/([^/]+)/) || [])[1] || ''
    if (WATCH[site]) return u.pathname.replace(/\/+$/, '') // the title's own page
    return ''
  }

  function isAd() {
    if (site === 'youtube') return !!document.querySelector('#movie_player.ad-showing')
    return false
  }

  // Netflix's player names the title only while its controls show: keep it
  let seen = { id: '', show: '', season: 0, episode: 0, title: '' }
  function netflixTitle(id) {
    if (seen.id !== id) seen = { id, show: '', season: 0, episode: 0, title: '' }
    const box = document.querySelector('[data-uia="video-title"]')
    if (box) {
      const h = box.querySelector('h4')
      const parts = [...box.querySelectorAll('span')].map(s => s.textContent.trim()).filter(Boolean)
      if (h) {
        seen.show = h.textContent.trim()
        const m = (parts[0] || '').match(/^(?:S(\d+):)?E(\d+)$/)
        if (m) {
          seen.season = +(m[1] || 1); seen.episode = +m[2]
          seen.title = parts.slice(1).join(' ')
        } else seen.title = parts.join(' ')
      } else seen.title = box.textContent.trim()
    }
    if (seen.show) return { title: seen.title || seen.show, artist: seen.show, season: seen.season, episode: seen.episode }
    return { title: seen.title }
  }

  // What the page says it is, for sites without a media session: its
  // schema.org data, else its title without the site's own words.
  const strip = t => t.replace(/[\u2066-\u2069]/g, '').replace(/\s+/g, ' ').trim()
  function fromSchema() {
    const items = []
    for (const s of document.querySelectorAll('script[type="application/ld+json"]')) {
      try {
        const d = JSON.parse(s.textContent)
        for (const x of [].concat(d)) items.push(x, ...[].concat(x['@graph'] || []))
      } catch {}
    }
    const is = (x, ...t) => t.some(k => [].concat(x['@type'] || []).includes(k))
    const ep = items.find(x => is(x, 'TVEpisode', 'Episode'))
    if (ep && ep.name) {
      const show = ep.partOfSeries && ep.partOfSeries.name
      const season = ep.partOfSeason && +ep.partOfSeason.seasonNumber
      return { title: strip(ep.name), artist: show ? strip(show) : '', season: season || 0, episode: +ep.episodeNumber || 0 }
    }
    // a film's year tells namesakes apart ("Rocketman (2019)"); a video's
    // upload date is not its year
    const film = items.find(x => is(x, 'Movie'))
    if (film && film.name) {
      const y = String(film.datePublished || film.dateCreated || '').match(/^((?:19|20)\d\d)/)
      // its director, then its leads: a translated title TMDB does not
      // know is found by them and the year ("Amor, romance y chocolate")
      const names = (v) => [].concat(v || []).map(p => (typeof p === 'string' ? p : p && p.name) || '').filter(Boolean)
      const people = [...names(film.director), ...names(film.actor).slice(0, 3)].map(strip).slice(0, 6)
      return { title: strip(film.name) + (y ? ` (${y[1]})` : ''), people }
    }
    const one = items.find(x => is(x, 'TVSeries', 'VideoObject'))
    return one && one.name ? { title: strip(one.name) } : null
  }
  function fromTitle() {
    // og:title, unless it is the site's own tagline (Prime keeps its home
    // page's while a show plays; the tab's title names the show)
    const generic = /movies, TV shows|películas y series|series y películas/i
    const og = (document.querySelector('meta[property="og:title"]') || {}).content || ''
    let t = strip(og && !generic.test(og) ? og : document.title || '')
    if (generic.test(t)) t = ''
    // "Black Clover | E1 - Asta y Yuno" (Crunchyroll)
    const ep = t.match(/^(.+?)\s*\|\s*(?:S(\d+)\s*)?E(\d+)\s*-\s*(.+)$/)
    if (ep) return { title: ep[4], artist: ep[1], season: +(ep[2] || 1), episode: +ep[3] }
    t = t.replace(/^Prime Video:\s*/i, '')
      .split(/\s+[|•]\s+|\s+-\s+(?=(?:Películas|Series|Watch|Ver)\b)/)[0]
      .replace(/^(Ver|Watch|Mira)\s+/i, '')
      .replace(/\s+(gratis en línea|gratis online|free online|online|en línea)$/i, '')
      .replace(/\s+por ViX$/i, '')
      .trim()
    return t ? { title: t } : {}
  }
  // Prime's player says which episode plays only while its controls show
  // (the "Now playing" card of its episode row: "S1 E1", "The Circle"), so
  // it is noted when it appears and kept while the same video plays.
  let primeEp = null // { season, episode, dur }
  function primeNote() {
    const st = [...document.querySelectorAll('.atvweb-inplayback-carousel-card-status')]
      .find((e) => /now playing|reproduciendo|en reproducci/i.test(e.textContent))
    if (!st) return
    let card = st.parentElement // the smallest box with its own title is the card
    while (card && !card.querySelector('.atvweb-inplayback-carousel-card-title')) card = card.parentElement
    const t = card && card.querySelector('.atvweb-inplayback-carousel-card-title')
    const m = t && t.textContent.match(/(?:S|T)\s*(\d+)\s*[:.,]?\s*E(?:p\.?)?\s*(\d+)/i)
    if (!m) return
    const v = mainVideo()
    if (!v) return
    primeEp = { season: +m[1], episode: +m[2], dur: v && isFinite(v.duration) ? Math.round(v.duration) : 0 }
  }
  if (site === 'primevideo') {
    let queued = false
    new MutationObserver(() => {
      if (queued) return
      queued = true
      setTimeout(() => { queued = false; primeNote() }, 500)
    }).observe(document.documentElement, { childList: true, subtree: true })
  }
  function primeTitle() {
    const v = mainVideo()
    const dur = v && isFinite(v.duration) ? Math.round(v.duration) : 0
    // another episode: a video of another length (ads and previews are short,
    // and Prime's ads are inside the episode's own stream)
    if (primeEp && dur > 600 && primeEp.dur > 600 && Math.abs(dur - primeEp.dur) > 2) primeEp = null
    const base = fromTitle() // "Prime Video: La Oficina": the show
    return primeEp && base.title ? { title: base.title, season: primeEp.season, episode: primeEp.episode } : base
  }
  // NRK TV (Norway) has no media session, and when it goes on to the next
  // episode its schema.org data and og:title stay at the one before: the
  // headings on the page are what is right. The show is the h1 the tab's
  // title names, the episode the h2 after it: "1. Testkjøring", or its date
  // ("4. desember") on shows that have no numbers.
  function nrkTitle() {
    const name = strip((document.title || '').replace(/\s+-\s+NRK TV$/, ''))
    if (!name || name === 'NRK TV') return {}
    if (/^\/program\//.test(location.pathname)) {
      const y = [...document.querySelectorAll('div, span')]
        .find((e) => !e.children.length && /^\s*(19|20)\d\d\s*$/.test(e.textContent))
      return { title: name + (y ? ` (${y.textContent.trim()})` : '') }
    }
    const heads = [...document.querySelectorAll('h1, h2')]
    const at = heads.findIndex((h) => h.tagName === 'H1' && strip(h.textContent) === name)
    const h = at >= 0 ? heads[at + 1] : null
    const title = h && h.tagName === 'H2' ? strip(h.textContent) : ''
    const date = /^\d+\.\s*(januar|februar|mars|april|mai|juni|juli|august|september|oktober|november|desember)\b/i
    const ep = !date.test(title) && title.match(/^(\d+)\.\s*(.+)$/)
    if (!ep) return { title: title || name, artist: name }
    return { title: ep[2] === 'episode' ? title : ep[2], artist: name, season: nrkSeason(), episode: +ep[1] }
  }
  // the season is in the address, or (opened from a short link) in that of
  // the same episode in the page's list
  function nrkSeason() {
    const re = /\/sesong\/(\d+)\/episode\/([^/?#]+)/
    const own = location.pathname.match(re)
    if (own) return +own[1]
    const id = mediaId()
    for (const a of document.querySelectorAll('a[href*="/sesong/"]')) {
      const m = a.pathname.match(re)
      if (m && m[2] === id) return +m[1]
    }
    return 0
  }
  // a film's trailer plays at the film's own address: it is much shorter
  // than the length the page gives the film ("PT1H47M8.4S")
  function nrkTrailer(v) {
    if (!/^\/program\//.test(location.pathname) || !isFinite(v.duration)) return false
    for (const s of document.querySelectorAll('script[type="application/ld+json"]')) {
      try {
        const d = JSON.parse(s.textContent)
        const m = String(d.embedUrl).endsWith('/' + mediaId()) &&
          String(d.duration).match(/^PT(?:(\d+)H)?(?:(\d+)M)?(?:([\d.]+)S)?$/)
        if (m) return v.duration < ((+m[1] || 0) * 3600 + (+m[2] || 0) * 60 + (+m[3] || 0)) / 2
      } catch {}
    }
    return false
  }
  function pageTitle(id) {
    if (site === 'nrk') return nrkTitle()
    if (site === 'primevideo') return primeTitle()
    if (site === 'netflix') return netflixTitle(id)
    if (site === 'youtube') return {} // its media session says it all
    return fromSchema() || fromTitle()
  }

  function report() {
    const v = mainVideo()
    let state = 'idle'
    if (v && !v.ended && v.currentTime > 0) state = v.paused ? 'paused' : 'playing'
    let md = null // what the page publishes, copied over by page.js
    try { md = JSON.parse(document.documentElement.dataset.misalatvMedia || 'null') } catch {}
    let stream = {} // the stream's declared types, noted by page.js
    try { stream = JSON.parse(document.documentElement.dataset.misalatvStream || '{}') || {} } catch {}
    const id = mediaId()
    const fromPage = pageTitle(id)
    const ev = {
      state, site, media_id: id,
      title: (md && md.title) || fromPage.title || '',
      artist: (md && md.artist) || fromPage.artist || '',
      album: (md && md.album) || '',
      people: fromPage.people || [],
      season: fromPage.season || 0,
      episode: fromPage.episode || 0,
      position: v ? v.currentTime : -1,
      duration: v && isFinite(v.duration) ? v.duration : 0,
      ad: isAd(),
      width: v ? v.videoWidth : 0,
      height: v ? v.videoHeight : 0,
      video_type: stream.video || '',
      audio_type: stream.audio || '',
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
