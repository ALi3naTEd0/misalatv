// Runs on pages of this computer (127.0.0.1, localhost). On MiSalaTV's
// dashboard it says the extension is here, and keeps the token the page
// hands it when you press "Link" on #/browser. Other pages are left alone.
(() => {
  function browserName() {
    const brands = (navigator.userAgentData && navigator.userAgentData.brands) || []
    const names = brands.map(b => b.brand)
    for (const [brand, name] of [['Microsoft Edge', 'Edge'], ['Brave', 'Brave'], ['Opera', 'Opera'], ['Vivaldi', 'Vivaldi'], ['Google Chrome', 'Chrome']])
      if (names.includes(brand)) return name
    if (/Firefox\//.test(navigator.userAgent)) return 'Firefox'
    return 'Chrome'
  }

  async function isMiSalaTV() {
    try {
      const r = await fetch(location.origin + '/api/v1/status', { headers: { Accept: 'application/json' } })
      if (!r.ok) return false
      const s = await r.json()
      return typeof s.version === 'string'
    } catch { return false }
  }

  isMiSalaTV().then(async ok => {
    if (!ok) return
    let name = browserName()
    try { name = (await chrome.runtime.sendMessage({ type: 'name' })) || name } catch {}
    document.documentElement.dataset.misalatvExtension = name
    postMessage({ type: 'misalatv:hello', browser: name }, location.origin)
    addEventListener('message', async e => {
      if (e.source !== window || e.origin !== location.origin || !e.data || e.data.type !== 'misalatv:token') return
      try {
        const ok = await chrome.runtime.sendMessage({ type: 'link', server: location.origin, token: String(e.data.token) })
        if (ok !== true) throw new Error('This browser links only to misala.tv at ' + 'http://127.0.0.1:7791')
        postMessage({ type: 'misalatv:linked' }, location.origin)
      } catch (err) {
        postMessage({ type: 'misalatv:failed', error: String(err) }, location.origin)
      }
    })
  })
})()
