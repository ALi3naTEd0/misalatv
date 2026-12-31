// A Chrome of its own for the tests, driven over its debugging pipe with
// nothing but Node: a throwaway profile, the real extension loaded, and no
// network. The pages of the streaming sites are the tests' own.
import { spawn } from 'node:child_process'
import { accessSync, mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

export const sleep = ms => new Promise(ok => setTimeout(ok, ms))

// until calls f until it gives something, or says what never came
export async function until(what, f, ms = 15000) {
  const end = Date.now() + ms
  for (;;) {
    const v = await f()
    if (v) return v
    if (Date.now() > end) throw new Error('waited in vain for ' + what)
    await sleep(50)
  }
}

function findChrome() {
  const all = [process.env.CHROME, '/usr/bin/google-chrome-stable', '/usr/bin/google-chrome', '/usr/bin/chromium',
    '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'].filter(Boolean)
  for (const p of all) try { accessSync(p); return p } catch {}
  throw new Error('no Chrome found: set CHROME to its path')
}

export async function launch(extension) {
  const profile = mkdtempSync(join(tmpdir(), 'misalatv-ext-'))
  const proc = spawn(findChrome(), [
    '--headless=new', '--remote-debugging-pipe', '--enable-unsafe-extension-debugging', `--user-data-dir=${profile}`,
    '--no-first-run', '--no-default-browser-check', '--disable-background-networking', '--disable-component-update',
    '--disable-sync', '--password-store=basic', '--mute-audio', '--autoplay-policy=no-user-gesture-required', '--window-size=1280,720',
    '--host-resolver-rules=MAP * ~NOTFOUND , EXCLUDE 127.0.0.1', // never the real sites
    'about:blank',
  ], { stdio: ['ignore', 'ignore', 'ignore', 'pipe', 'pipe'] })
  const exited = new Promise(ok => proc.once('exit', ok))

  let n = 0, buf = ''
  const waiting = new Map(), listeners = new Set()
  const fail = why => { for (const w of waiting.values()) w.no(new Error(why)); waiting.clear() }
  proc.once('error', e => fail(String(e)))
  exited.then(() => fail('Chrome closed'))
  proc.stdio[3].on('error', () => {})
  proc.stdio[4].setEncoding('utf8').on('data', chunk => {
    buf += chunk
    for (let i; (i = buf.indexOf('\0')) >= 0; buf = buf.slice(i + 1)) {
      const m = JSON.parse(buf.slice(0, i))
      if (!m.id) { for (const l of listeners) l(m); continue }
      const w = waiting.get(m.id)
      waiting.delete(m.id)
      if (w) m.error ? w.no(new Error(w.method + ': ' + m.error.message)) : w.ok(m.result)
    }
  })
  const send = (method, params = {}, sessionId) => new Promise((ok, no) => {
    waiting.set(++n, { ok, no, method })
    proc.stdio[3].write(JSON.stringify({ id: n, method, params, sessionId }) + '\0')
  })
  const attach = async targetId => (await send('Target.attachToTarget', { targetId, flatten: true })).sessionId
  const run = async (session, expression) => {
    const r = await send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true }, session)
    if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text)
    return r.result.value
  }

  const close = async () => {
    send('Browser.close').catch(() => {})
    await Promise.race([exited, sleep(4000).then(() => proc.kill('SIGKILL'))])
    await exited
    rmSync(profile, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 })
  }

  try {
    const { id } = await send('Extensions.loadUnpacked', { path: extension })
    const worker = await attach(await until("the extension's background", async () =>
      (await send('Target.getTargets')).targetInfos.find(t => t.type === 'service_worker' && t.url.includes(id))?.targetId))

    // open shows url; with html, that is what the address answers
    const open = async (url, html) => {
      const { targetId } = await send('Target.createTarget', { url: 'about:blank' })
      const s = await attach(targetId)
      let l
      if (html != null) {
        l = m => {
          if (m.sessionId !== s || m.method !== 'Fetch.requestPaused') return
          const doc = m.params.resourceType === 'Document'
          send('Fetch.fulfillRequest', {
            requestId: m.params.requestId, responseCode: doc ? 200 : 404,
            responseHeaders: [{ name: 'Content-Type', value: 'text/html; charset=utf-8' }],
            body: Buffer.from(doc ? html : '').toString('base64'),
          }, s).catch(() => {})
        }
        listeners.add(l)
        await send('Fetch.enable', {}, s)
      }
      await send('Page.navigate', { url }, s)
      return {
        run: js => run(s, js),
        close: async () => { if (l) listeners.delete(l); await send('Target.closeTarget', { targetId }) },
      }
    }
    return { id, open, close, background: js => run(worker, js) }
  } catch (e) {
    await close()
    throw e
  }
}
