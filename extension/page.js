// Runs inside the streaming page itself (the extension's other scripts
// cannot see what the page puts in its media session): copies the title,
// show or channel the page publishes onto the page's root element, where
// watch.js reads it. Nothing leaves the page from here.
//
// It also notes the stream's type as the page declares it to the browser
// when it sets up playback (MediaSource.addSourceBuffer, a standard web
// API): 'video/mp4; codecs="hvc1.2.4.L150"' says HEVC 10-bit, "dvh1" Dolby
// Vision, "ec-3" Dolby Digital+. Only the declared type is read: nothing of
// the stream itself, its keys or its requests.
(() => {
  const root = document.documentElement
  const stream = { video: '', audio: '' }
  const note = (type) => {
    if (typeof type !== 'string') return
    const kind = /^video\//i.test(type) ? 'video' : /^audio\//i.test(type) ? 'audio' : ''
    if (!kind || stream[kind] === type) return
    stream[kind] = type.slice(0, 200)
    root.dataset.misalatvStream = JSON.stringify(stream)
  }
  for (const MS of [window.MediaSource, window.ManagedMediaSource]) {
    const add = MS && MS.prototype.addSourceBuffer
    if (!add) continue
    MS.prototype.addSourceBuffer = function (type) {
      const sb = add.apply(this, arguments) // as the page asked; only then noted
      try { note(type) } catch {}
      return sb
    }
  }
  const SB = window.SourceBuffer && window.SourceBuffer.prototype
  const change = SB && SB.changeType
  if (change) { // a player that switches codec mid-stream (YouTube)
    SB.changeType = function (type) {
      const r = change.apply(this, arguments)
      try { note(type) } catch {}
      return r
    }
  }
})();

(() => {
  let last = ''
  setInterval(() => {
    const md = navigator.mediaSession && navigator.mediaSession.metadata
    const v = md ? JSON.stringify({ title: md.title || '', artist: md.artist || '', album: md.album || '' }) : ''
    if (v !== last) {
      last = v
      if (v) document.documentElement.dataset.misalatvMedia = v
      else delete document.documentElement.dataset.misalatvMedia
    }
  }, 1000)
})()
