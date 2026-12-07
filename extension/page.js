// Runs inside the streaming page itself (the extension's other scripts
// cannot see what the page puts in its media session): copies the title,
// show or channel the page publishes onto the page's root element, where
// watch.js reads it. Nothing leaves the page from here.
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
