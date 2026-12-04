<script lang="ts">
  import { onMount } from 'svelte'
  import { api, type AdsStatus, type AdService, type SmartTubeStatus } from './api'
  import { toast } from './store.svelte'
  import Logo from './Logo.svelte'

  let data = $state<AdsStatus>()
  let busy = $state(false)
  let copied = $state(false)
  let now = $state(Date.now())
  let tube = $state<Record<number, SmartTubeStatus>>({})
  let tubeBusy = $state<number | null>(null)

  onMount(() => {
    load()
    const poll = setInterval(load, 3000)
    const tick = setInterval(() => (now = Date.now()), 1000)
    return () => { clearInterval(poll); clearInterval(tick) }
  })

  async function load() {
    try {
      const first = !data
      data = await api.ads()
      if (first) data.boxes.forEach(b => check(b.id))
    } catch { /* the shell shows the offline banner */ }
  }

  async function check(id: number) {
    try { tube = { ...tube, [id]: await api.smarttube(id) } }
    catch (e) { tube = { ...tube, [id]: { installed: false, source: '', error: (e as Error).message } } }
  }

  async function install(id: number) {
    if (tubeBusy !== null) return
    tubeBusy = id
    try {
      tube = { ...tube, [id]: await api.installSmarttube(id) }
      toast('SmartTube installed. YouTube now opens in it.')
    } catch (e) {
      toast(`Not installed: ${(e as Error).message}`)
      check(id)
    } finally { tubeBusy = null }
  }

  const onCount = $derived(data?.services.filter(s => s.on).length ?? 0)
  const LEVEL: Record<string, string> = { effective: 'Blocks them', partial: 'Partly', tracking: 'Tracking only' }
  const LEVEL_WHY: Record<string, string> = {
    effective: 'The app fetches the ad from a separate server; with it blocked, the ad is skipped.',
    partial: 'Part of the inventory comes from ad servers; the rest is inside the video.',
    tracking: 'The ad is inside the video: only tracking and measurement can be blocked.',
  }

  async function put(body: { enabled?: boolean; services?: string[] }) {
    if (busy || !data) return
    busy = true
    const before = data
    if (body.enabled !== undefined) data = { ...data, enabled: body.enabled }
    if (body.services) data = { ...data, services: data.services.map(s => ({ ...s, on: body.services!.includes(s.key) })) }
    try {
      data = await api.setAds(body)
      if (data.error) toast(data.error)
    } catch (e) {
      data = before
      toast(`Not saved: ${(e as Error).message}`)
    } finally { busy = false }
  }

  function toggleService(s: AdService) {
    if (!data) return
    const keys = data.services.filter(x => x.on && x.key !== s.key).map(x => x.key)
    if (!s.on) keys.push(s.key)
    put({ services: keys })
  }

  function all(on: boolean) {
    if (!data) return
    put({ services: on ? data.services.map(s => s.key) : [] })
  }

  async function copy() {
    if (!data?.lan) return
    try {
      await navigator.clipboard.writeText(data.lan)
      copied = true
      setTimeout(() => (copied = false), 1500)
    } catch { toast(`Copy it by hand: ${data.lan}`) }
  }

  function ago(iso: string) {
    const s = Math.max(0, Math.round((now - new Date(iso).getTime()) / 1000))
    if (s < 60) return `${s}s ago`
    if (s < 3600) return `${Math.round(s / 60)}m ago`
    return `${Math.round(s / 3600)}h ago`
  }
  const num = (n: number) => n.toLocaleString('en-US')
  const share = $derived(data && data.queries ? Math.round((data.blocked / data.queries) * 100) : 0)
</script>

<div class="page">
  <header>
    <div>
      <h1>Ads</h1>
      <div class="sub">A DNS blocker for your TVs, with a switch per service. Couchlog answers the ad
        and tracking names itself and forwards everything else.</div>
    </div>
    {#if data}
      <label class="master" class:on={data.enabled} class:busy>
        <span>{data.enabled ? 'Blocking' : 'Off'}</span>
        <input type="checkbox" checked={data.enabled} onchange={() => put({ enabled: !data!.enabled })}
          aria-label="Turn ad blocking on or off" />
        <span class="track"><span class="knob"></span></span>
      </label>
    {/if}
  </header>

  {#if data}
    <section class="status" aria-label="Status">
      <div class="k">
        <div class="kl">Questions answered</div>
        <div class="kv">{num(data.queries)}</div>
        <div class="ks">since {new Date(data.since).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}</div>
      </div>
      <div class="k">
        <div class="kl">Ads and trackers stopped</div>
        <div class="kv accent">{num(data.blocked)}</div>
        <div class="ks">{share}% of what the TVs asked</div>
      </div>
      <div class="k">
        <div class="kl">{data.listening ? 'Listening on' : 'Not listening'}</div>
        <div class="kv small">{data.listening || '—'}</div>
        <div class="ks">{onCount} of {data.services.length} services on</div>
      </div>
    </section>

    {#if data.error}
      <div class="error" role="alert">
        <strong>Port 53 needs permission.</strong>
        <span>{data.error}</span>
      </div>
    {/if}

    <section class="setup">
      <div class="setup-text">
        <h2>Point the TVs here</h2>
        <p>In the TV's network settings, set its DNS server to this computer. A router's DHCP
          DNS setting does it for every device at once. Couchlog has to be on when the TV is.</p>
        <ul>
          <li><b>Android TV:</b> Settings → Network → your network → IP settings → Static → DNS 1.</li>
          <li><b>LG webOS:</b> Settings → Network → Wired/Wi-Fi → Edit → uncheck “Set automatically” → DNS server.</li>
        </ul>
        <p class="fine">With blocking switched off, Couchlog keeps answering anyway (without
          blocking), so a TV pointed here never loses DNS.</p>
      </div>
      <div class="addr">
        <div class="addr-label">DNS server</div>
        <div class="addr-row">
          <code>{data.lan || 'no LAN address found'}</code>
          {#if data.lan}<button onclick={copy}>{copied ? 'Copied' : 'Copy'}</button>{/if}
        </div>
        <div class="addr-note">Port 53 · forwarding to this computer's own resolvers</div>
      </div>
    </section>

    <section class="services" aria-labelledby="svc-h">
      <div class="sec-head">
        <div>
          <h2 id="svc-h">Services</h2>
          <p>Each app has its own switch. Shared ad exchanges are blocked for all of them.</p>
        </div>
        <div class="bulk">
          <button onclick={() => all(true)} disabled={busy}>All on</button>
          <button onclick={() => all(false)} disabled={busy}>All off</button>
        </div>
      </div>
      <div class="grid">
        {#each data.services as s (s.key)}
          <div class="svc" class:on={s.on}>
            <div class="svc-top">
              <Logo slug={s.key} size={38} fallback={s.name} />
              <div class="svc-id">
                <div class="svc-name">{s.name}</div>
                <div class="chip {s.level}" title={LEVEL_WHY[s.level]}>{LEVEL[s.level]}</div>
              </div>
              <label class="sw" class:on={s.on} class:busy>
                <input type="checkbox" checked={s.on} onchange={() => toggleService(s)}
                  aria-label="Block ads on {s.name}" />
                <span class="track"><span class="knob"></span></span>
              </label>
            </div>
            <p class="svc-note">{s.note}</p>
            <div class="svc-foot">
              <span>{num(s.blocked)} blocked</span>
              <span>{s.names} names</span>
              {#if s.key === 'youtube' && s.on}
                <a href="https://github.com/yuliskov/SmartTube" target="_blank" rel="noreferrer">SmartTube ↗</a>
              {/if}
            </div>
          </div>
        {/each}
      </div>
    </section>

    {#if data.boxes.length}
      <section class="tube" aria-labelledby="tube-h">
        <div class="sec-head">
          <div>
            <h2 id="tube-h">YouTube on the TV</h2>
            <p>Pre-rolls come inside the video, so DNS cannot remove them. SmartTube is a YouTube
              client that plays without ads and keeps your subscriptions.</p>
          </div>
        </div>
        {#each data.boxes as b (b.id)}
          {@const t = tube[b.id]}
          <div class="box">
            <div class="box-id">
              <div class="box-name">{b.name}</div>
              <div class="box-sub">{b.model || 'Android TV'}{b.state ? ` · ${b.state}` : ''}</div>
            </div>
            <div class="box-state">
              {#if tubeBusy === b.id}
                <span class="muted">Installing… this takes a minute or two.</span>
              {:else if !t}
                <span class="muted">Checking…</span>
              {:else if t.error}
                <span class="warn">{t.error}</span>
              {:else if t.installed}
                <span class="ok">Installed {t.version ? `· ${t.version}` : ''}{t.update && (t.latest_name || t.latest) ? ` (newer: ${t.latest_name || t.latest})` : ''}</span>
              {:else}
                <span class="muted">{t.latest_name || t.latest ? `Not installed · latest ${t.latest_name || t.latest}` : 'Not installed'}</span>
              {/if}
            </div>
            <div class="box-actions">
              <button onclick={() => check(b.id)} disabled={tubeBusy !== null}>Check</button>
              {#if t && !t.installed && !t.error}
                <button class="primary" onclick={() => install(b.id)} disabled={tubeBusy !== null}>Install SmartTube</button>
              {:else if t && t.installed && t.update}
                <button class="primary" onclick={() => install(b.id)} disabled={tubeBusy !== null}>Update</button>
              {/if}
            </div>
          </div>
        {/each}
        <p class="fine">
          The APK comes from the official <a href="https://github.com/yuliskov/SmartTube" target="_blank" rel="noreferrer">yuliskov/SmartTube</a> release.
          On the LG, YouTube is a web app and SmartTube does not exist; the TV's own ad tier is the only lever there.
        </p>
      </section>
    {/if}

    <div class="cols">
      <section class="panel" aria-labelledby="top-h">
        <h2 id="top-h">Most blocked</h2>
        {#if data.top.length}
          <ol class="top">
            {#each data.top as t (t.name)}
              <li>
                <code>{t.name}</code>
                <span class="n">{num(t.count)}</span>
              </li>
            {/each}
          </ol>
        {:else}
          <p class="empty">Nothing yet. When a TV asks for an ad name, it shows up here.</p>
        {/if}
      </section>

      <section class="panel" aria-labelledby="who-h">
        <h2 id="who-h">Who is asking</h2>
        {#if data.clients.length}
          <ul class="clients">
            {#each data.clients as c (c.ip)}
              <li>
                <div>
                  <div class="who">{c.device || c.ip}</div>
                  <div class="sub2">{c.device ? `${c.ip}${c.app ? ' · ' + c.app : ''}` : (c.app || 'unknown device')}</div>
                </div>
                <div class="count"><b>{num(c.blocked)}</b> of {num(c.queries)}</div>
              </li>
            {/each}
          </ul>
        {:else}
          <p class="empty">No TV has used this DNS yet. Change the DNS on one and it appears here.</p>
        {/if}
      </section>
    </div>

    <section class="panel" aria-labelledby="recent-h">
      <h2 id="recent-h">Just blocked</h2>
      {#if data.recent.length}
        <ul class="recent">
          {#each data.recent as e (e.at + e.name + e.client)}
            <li>
              <span class="dot"></span>
              <code>{e.name}</code>
              <span class="from">{e.device ? `${e.device}${e.app ? ' · ' + e.app : ''}` : e.client}</span>
              <span class="when">{ago(e.at)}</span>
            </li>
          {/each}
        </ul>
      {:else}
        <p class="empty">Quiet. That is either good news or the TVs are still using their own DNS.</p>
      {/if}
    </section>

    <p class="fine last">Names are answered with 0.0.0.0 and nothing leaves this computer. Ads that are
      part of the video (Netflix, Disney+, Prime Video) cannot be removed this way; the switch only
      stops their tracking. YouTube pre-rolls need SmartTube on the Android TV.</p>
  {/if}
</div>

<style>
  .page { padding: 32px 40px 56px; max-width: 1180px; width: 100%; margin: 0 auto; box-sizing: border-box;
    display: flex; flex-direction: column; gap: 24px; }
  header { display: flex; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: 16px; }
  h1 { margin: 0; font-size: 34px; }
  h2 { margin: 0; font-size: 19px; }
  .sub { margin-top: 6px; font-size: 14px; color: var(--muted); max-width: 720px; }
  .master { display: flex; align-items: center; gap: 12px; font-size: 14px; color: var(--text-2);
    cursor: pointer; user-select: none; }
  .master.on { color: var(--accent); font-weight: 600; }
  .master.busy, .sw.busy { opacity: .6; }

  .sw, .master { position: relative; }
  .sw input, .master input { position: absolute; opacity: 0; width: 1px; height: 1px; }
  .track { display: inline-flex; align-items: center; width: 44px; height: 26px; border-radius: 99px;
    background: #2b2f37; transition: background .15s; }
  .master .track { width: 54px; height: 30px; }
  .knob { width: 20px; height: 20px; border-radius: 50%; background: #fff; margin-left: 3px;
    transition: transform .15s; box-shadow: 0 1px 3px rgba(0,0,0,.4); }
  .master .knob { width: 24px; height: 24px; }
  .sw.on .track, .master.on .track { background: var(--accent); }
  .sw.on .knob { transform: translateX(18px); }
  .master.on .knob { transform: translateX(24px); }

  .status { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 16px; }
  .k { padding: 20px; border-radius: 16px; background: #16181d; border: 1px solid #23262e; }
  .kl { font-size: 13px; color: var(--muted); }
  .kv { margin-top: 6px; font-family: var(--display); font-size: 32px; font-weight: 700; }
  .kv.small { font-size: 20px; letter-spacing: -0.01em; }
  .kv.accent { color: var(--accent); }
  .ks { margin-top: 4px; font-size: 13px; color: var(--text-2); }

  .error { display: flex; flex-wrap: wrap; gap: 8px; padding: 14px 16px; border-radius: 12px;
    background: #2a1518; border: 1px solid #5b2329; color: #ffc9cd; font-size: 14px; }
  .error span { color: #f0a5ab; }

  .setup { display: grid; grid-template-columns: minmax(0, 1.6fr) minmax(260px, 1fr); gap: 20px;
    padding: 22px; border-radius: 18px; background: #16181d; border: 1px solid #23262e; }
  .setup p { margin: 8px 0 0; font-size: 14px; color: var(--text-2); line-height: 1.5; }
  .setup ul { margin: 12px 0 0; padding-left: 18px; font-size: 14px; color: var(--text-2); line-height: 1.7; }
  .setup .fine { color: var(--muted); font-size: 13px; }
  .addr { align-self: start; padding: 16px; border-radius: 14px; background: #0e0f12; border: 1px solid #2a2d35; }
  .addr-label { font-size: 12px; letter-spacing: .06em; text-transform: uppercase; color: var(--muted); }
  .addr-row { display: flex; align-items: center; gap: 10px; margin-top: 8px; }
  .addr-row code { font-family: var(--display); font-size: 22px; font-weight: 700; color: var(--text); }
  .addr-row button { margin-left: auto; padding: 7px 12px; border-radius: 9px; border: 1px solid #333845;
    background: #1b1e25; color: var(--text-2); font-size: 13px; }
  .addr-row button:hover { border-color: var(--accent); color: var(--accent); }
  .addr-note { margin-top: 8px; font-size: 12px; color: var(--muted); }

  .sec-head { display: flex; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: 12px; }
  .sec-head p { margin: 6px 0 0; font-size: 14px; color: var(--muted); }
  .bulk { display: flex; gap: 8px; }
  .bulk button { padding: 7px 12px; border-radius: 9px; border: 1px solid #333845; background: #1b1e25;
    color: var(--text-2); font-size: 13px; }
  .bulk button:hover { border-color: var(--accent); color: var(--accent); }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(290px, 1fr)); gap: 14px; margin-top: 14px; }
  .svc { padding: 16px; border-radius: 16px; background: #16181d; border: 1px solid #23262e;
    display: flex; flex-direction: column; gap: 10px; transition: border-color .15s, background .15s; }
  .svc.on { border-color: #23554d; background: #131c1a; }
  .svc-top { display: flex; align-items: center; gap: 12px; }
  .svc-id { min-width: 0; flex: 1; }
  .svc-name { font-weight: 600; font-size: 15px; }
  .chip { display: inline-block; margin-top: 4px; padding: 2px 8px; border-radius: 99px; font-size: 11px;
    font-weight: 600; letter-spacing: .02em; }
  .chip.effective { background: rgba(74, 222, 128, .14); color: var(--ok); }
  .chip.partial { background: rgba(250, 204, 21, .13); color: #facc15; }
  .chip.tracking { background: rgba(138, 144, 154, .16); color: var(--muted); }
  .svc-note { margin: 0; font-size: 13px; line-height: 1.5; color: var(--muted); flex: 1; }
  .svc-foot { display: flex; gap: 12px; align-items: center; font-size: 12px; color: var(--text-2); }
  .svc-foot a { margin-left: auto; color: var(--accent); text-decoration: none; }
  .svc-foot a:hover { text-decoration: underline; }

  .tube { padding: 22px; border-radius: 18px; background: #16181d; border: 1px solid #23262e; }
  .tube .sec-head p { max-width: 760px; }
  .box { display: flex; flex-wrap: wrap; align-items: center; gap: 14px; margin-top: 16px; padding-top: 16px;
    border-top: 1px solid var(--row-line); }
  .box-id { min-width: 160px; }
  .box-name { font-weight: 600; font-size: 15px; }
  .box-sub { margin-top: 2px; font-size: 12px; color: var(--muted); text-transform: capitalize; }
  .box-state { flex: 1; font-size: 13px; }
  .box-state .muted { color: var(--muted); }
  .box-state .ok { color: var(--ok); }
  .box-state .warn { color: #f0a5ab; }
  .box-actions { display: flex; gap: 8px; }
  .box-actions button { padding: 8px 14px; border-radius: 9px; border: 1px solid #333845; background: #1b1e25;
    color: var(--text-2); font-size: 13px; }
  .box-actions button:hover:not(:disabled) { border-color: var(--accent); color: var(--accent); }
  .box-actions button.primary { background: var(--accent); border-color: var(--accent);
    color: #08120f; font-weight: 600; }
  .box-actions button.primary:hover:not(:disabled) { color: #08120f; filter: brightness(1.08); }
  .box-actions button:disabled { opacity: .55; cursor: default; }
  .tube .fine { margin: 16px 0 0; }
  .tube .fine a { color: var(--accent); text-decoration: none; }
  .tube .fine a:hover { text-decoration: underline; }
  .cols { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); gap: 20px; }  .panel { padding: 20px; border-radius: 18px; background: #16181d; border: 1px solid #23262e; }
  .panel h2 { margin-bottom: 12px; }
  .top { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; }
  .top li { display: flex; gap: 12px; align-items: center; padding: 9px 0; border-top: 1px solid var(--row-line); }
  .top li:first-child { border-top: 0; }
  .top code { font-size: 13px; color: var(--text-2); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .top .n { margin-left: auto; font-size: 12px; color: var(--muted); font-variant-numeric: tabular-nums; }
  .clients { list-style: none; margin: 0; padding: 0; }
  .clients li { display: flex; gap: 12px; align-items: center; padding: 10px 0; border-top: 1px solid var(--row-line); }
  .clients li:first-child { border-top: 0; }
  .who { font-size: 14px; font-weight: 600; }
  .sub2 { margin-top: 2px; font-size: 12px; color: var(--muted); }
  .count { margin-left: auto; font-size: 12px; color: var(--muted); white-space: nowrap; }
  .count b { color: var(--accent); }
  .recent { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; }
  .recent li { display: flex; gap: 10px; align-items: center; padding: 8px 0; border-top: 1px solid var(--row-line); }
  .recent li:first-child { border-top: 0; }
  .recent .dot { width: 7px; height: 7px; border-radius: 50%; background: var(--accent); flex: 0 0 auto; }
  .recent code { font-size: 13px; color: var(--text-2); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .from { font-size: 12px; color: var(--muted); margin-left: auto; white-space: nowrap; }
  .when { font-size: 12px; color: var(--muted); width: 64px; text-align: right; white-space: nowrap; }
  .empty { margin: 4px 0 0; font-size: 13px; color: var(--muted); line-height: 1.5; }
  .fine { font-size: 13px; color: var(--muted); line-height: 1.6; }
  .fine.last { margin: 0; }

  @media (max-width: 860px) {
    .page { padding: 24px 20px 48px; }
    .status, .cols, .setup { grid-template-columns: minmax(0, 1fr); }
  }
</style>
