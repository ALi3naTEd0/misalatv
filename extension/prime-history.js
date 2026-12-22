// Runs on Prime Video's watch history page, and does something only in the
// tab the extension itself opened there (background.js, primeTick): it reads
// the list the page carries (each title, its episodes and when they were
// watched, and the profile's name) and hands it over. On your own visits to
// that page it does nothing.
(async () => {
  if (!/\/settings\/watch-history\b/.test(location.pathname)) return
  const ours = await chrome.runtime.sendMessage({ type: 'prime-tab' }).catch(() => false)
  if (!ours) return

  // the first object in the page's data that test accepts
  const find = (v, test) => {
    if (!v || typeof v !== 'object') return null
    if (!Array.isArray(v) && test(v)) return v
    for (const c of Object.values(v)) {
      const f = find(c, test)
      if (f) return f
    }
    return null
  }
  const list = v => (Array.isArray(v) ? v.filter(x => x && typeof x === 'object') : [])
  const text = v => String((v && typeof v === 'object' ? v.text : v) || '').slice(0, 300)

  function read() {
    let widget = null, profile = ''
    for (const s of document.querySelectorAll('script[type="application/json"], script[type="text/template"]')) {
      let doc
      try { doc = JSON.parse(s.textContent) } catch { continue }
      if (!profile) {
        const p = find(doc, o => o.activeProfile && typeof o.activeProfile === 'object')
        if (p) profile = text(p.activeProfile.name)
      }
      widget ||= find(doc, o => o.widgetType === 'watch-history')
    }
    if (!widget) return null
    const c = widget.content || {}
    const entries = []
    for (const day of list((c.content || c).titles)) {
      for (const t of list(day.titles)) {
        const item = { id: text(t.gti), title: text(t.title), kind: text(t.titleType), time: Number(t.time) || 0 }
        const kids = list(t.children)
        if (!kids.length) entries.push(item)
        for (const e of kids) entries.push({ ...item, kind: text(e.titleType), episode_id: text(e.gti), episode_title: text(e.title), time: Number(e.time) || item.time })
      }
    }
    return { profile, entries: entries.slice(0, 200) }
  }

  let history = read()
  for (let i = 0; !history && i < 10; i++) { // the page may still be filling in
    await new Promise(ok => setTimeout(ok, 1000))
    history = read()
  }
  chrome.runtime.sendMessage({ type: 'prime-history', history: history || { error: 'empty' } }).catch(() => {})
})()
