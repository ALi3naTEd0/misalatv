<script lang="ts">
  import { api, type Session } from './api'
  import { clock } from './clock.svelte'
  import { clockTime, current, episodeLine, moment, time, titleOf } from './format'
  import { slugFor } from './logos'
  import Logo from './Logo.svelte'
  import QualityChips from './QualityChips.svelte'
  import SiteLinks from './SiteLinks.svelte'
  import Share from './Share.svelte'
  import { autoBusy, autoIdentify, identify, notMine } from './actions.svelte'

  let { session }: { session?: Session } = $props()

  const it = $derived(session && current(session))
  const slug = $derived(session && slugFor(session.app.id, session.app.name))
  // the video's own length when the device says it (a browser), else TMDB's runtime
  const total = $derived(session?.duration_secs ?? (it?.runtime_min ? it.runtime_min * 60 : undefined))
  // The box is read every few seconds; between reads the clock keeps going
  // from the last sample (at most 30 s ahead, in case reads stop), so it
  // ticks every second instead of jumping by five.
  const sampled = $derived(session?.live_position_secs ?? session?.position_secs)
  const pos = $derived.by(() => {
    if (sampled === undefined || !session || session.paused || session.ad || !session.open) return sampled
    const ahead = Math.min(30, Math.max(0, (clock.now - Date.parse(session.last_seen_at)) / 1000))
    const p = sampled + ahead
    return total ? Math.min(total, p) : p
  })
  const left = $derived(total !== undefined && pos !== undefined ? Math.max(0, total - pos) : undefined)
  const frac = $derived(session?.progress === undefined ? undefined : total && pos !== undefined ? Math.min(1, pos / total) : session.progress)
  const pct = $derived(frac !== undefined ? Math.min(100, Math.round(frac * 100)) : undefined)
  // Not identified yet: what MiSalaTV is waiting for, in words
  // Netflix lists a title 2–6 minutes in; past this it is not coming (another
  // profile, or a VPN: the activity read from here leaves out what Netflix
  // does not carry in this country)
  const NETFLIX_SURE = 10 * 60
  const waitedSecs = $derived(session ? Math.max(0, Math.round((clock.now - Date.parse(session.started_at)) / 1000)) : 0)
  const netflix = $derived(!!session && /netflix/i.test(session.app.id))
  const prime = $derived(!!session && /amazon|prime/i.test(session.app.id))
  const waiting = $derived(!!session && !it && session.open && !session.live)
  // a Prime session MiSalaTV cannot read says so, instead of "wait"
  let primeOut = $state('')
  $effect(() => {
    if (!waiting || !prime) { primeOut = ''; return }
    let t: ReturnType<typeof setTimeout>
    let gone = false
    const check = () => api.prime().then(p => {
      if (gone) return
      primeConnecting = p.connecting
      if (!p.connecting) primeOut = p.saved && !p.works ? (p.error ?? '') : ''
    }).catch(() => {}).finally(() => {
      // the status may ask Amazon (paced): not often, but while the window is open
      if (!gone) t = setTimeout(check, primeConnecting ? 3000 : 120000)
    })
    primeCheck = () => { clearTimeout(t); check() }
    check()
    return () => { gone = true; clearTimeout(t) }
  })
  let primeConnecting = $state(false)
  let primeCheck = () => {}
  async function connectPrime() {
    primeConnecting = true
    try {
      await api.connectPrime()
    } catch (e) {
      primeConnecting = false
      primeOut = `Amazon signed MiSalaTV out, and connecting did not start: ${e instanceof Error ? e.message : e}`
      return
    }
    primeCheck()
  }
  const waitKind = $derived(!waiting ? '' : netflix ? (waitedSecs < NETFLIX_SURE ? 'netflix' : 'netflixlong') : prime ? (primeOut ? 'primeout' : 'prime') : session?.hint?.title ? (waitedSecs < 90 ? 'lookup' : 'unsure') : 'silent')
</script>

<section class="hero" aria-label="Now playing" style:--poster={it?.poster ? `url("${it.poster}")` : 'none'}>
  <div class="veil"></div>
  <div class="inner">
  <header>
    <div class="when">
      {#if session}<span class="live" class:paused={session.paused || session.ad}><span class="dot"></span>{session.ad ? 'AD BREAK' : session.paused ? 'PAUSED' : 'NOW PLAYING'}</span>{/if}
    </div>
    <time class="clock">{moment(clock.now)}</time>
  </header>

  {#if session}
    <div class="body">
      <div class="poster">
        {#if it?.poster}
          <img src={it.poster} alt="" />
        {:else}
          <span class="ptitle">{titleOf(session)}</span>
        {/if}
        <span class="plogo"><Logo {slug} size={32} fallback={session.app.name} /></span>
      </div>

      <div class="info">
        <QualityChips q={session.quality} />
        <h1>{titleOf(session)}</h1>
        {#if it}
          {#if episodeLine(it)}<div class="ep">{episodeLine(it)}{#if it.kind === 'episode' && it.year}<span class="yr">{` · ${it.year}`}</span>{/if}</div>{/if}
        {:else if session.hint?.subtitle}
          <div class="ep">{session.hint.subtitle}</div>
        {/if}
        <div class="where">
          <Logo {slug} size={22} fallback={session.app.name} />
          {session.app.name}{session.device.name !== session.app.name ? ` on ${session.device.name}` : ""}
        </div>
        {#if waiting}
          <div class="identifying" role="status">
            <div class="ihead">
              {#if waitKind === 'netflix' || waitKind === 'lookup'}<span class="spin" aria-hidden="true"></span><b>Identifying…</b>
              {:else}<b>Not identified</b>{/if}
              <span class="elapsed">{clockTime(waitedSecs)}</span>
            </div>
            {#if waitKind === 'netflix' || waitKind === 'lookup'}<div class="ibar"><span></span></div>{/if}
            <p>
              {#if waitKind === 'netflix'}Netflix does not say on the TV what plays: MiSalaTV reads it from your Netflix activity, which Netflix fills in a few minutes after you start (usually 2–6 min).
              {:else if waitKind === 'netflixlong'}Netflix still does not list this in your activity. That happens when it plays on another Netflix profile, or through a VPN: Netflix leaves out what it does not carry in the country MiSalaTV reads from. Pick it and it goes as usual.
              {:else if waitKind === 'primeout' && /signed/i.test(primeOut)}{#if primeConnecting}Opening Prime Video in a window on the computer with MiSalaTV. It closes by itself; sign in there only if it asks.{:else}Amazon signed MiSalaTV out of Prime Video, so it cannot read what plays. Connect it again: a window opens on the computer with MiSalaTV, and often closes by itself without asking for your password. This, and anything else from this week, gets identified then.{/if}
              {:else if waitKind === 'primeout'}{primeOut}.
              {:else if waitKind === 'prime'}Prime Video does not say on the TV what plays: MiSalaTV reads it from your Prime Video watch history, which Prime fills in a few minutes after you start. It reads one profile's history: if this never shows, check in Settings that it is the profile used on the TV.
              {:else if waitKind === 'lookup'}Looking up “{session.hint?.title}”{session.hint?.subtitle ? ` · ${session.hint.subtitle}` : ''}.
              {:else if waitKind === 'unsure'}MiSalaTV is not sure what “{session.hint?.title}” is: pick it and it goes as usual.
              {:else}{session.app.name} does not say what plays: pick it and it goes as usual.{/if}
            </p>
          </div>
        {/if}

        {#if session.progress !== undefined && pos !== undefined && total}
          <div class="progress">
            <div class="track">
              <div class="bar" role="progressbar" aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100}><span style:width="{((frac ?? 0) * 100).toFixed(1)}%"></span></div>
              <span class="pct">{pct}%</span>
            </div>
            <div class="meta">
              <span>{clockTime(pos)} / {it?.runtime_estimated && !session.duration_secs ? '~' : ''}{clockTime(total)}</span>
              <span>
                {#if session.ends_at}Ends at <strong>{time(session.ends_at)}</strong> · {/if}
                {Math.round((left ?? 0) / 60)} min left
              </span>
            </div>
          </div>
        {:else if it && session.open && pos !== undefined && pos > 0}
          <div class="progress">
            <div class="meta">
              <span>{clockTime(pos)} watched</span>
              <span>No one lists how long this is yet</span>
            </div>
          </div>
        {/if}

        <div class="acts">
          {#if !session.live}
            {#if waitKind === 'primeout' && /signed/i.test(primeOut)}<button class="primary" disabled={primeConnecting} onclick={connectPrime}>{primeConnecting ? 'Connecting…' : 'Connect Prime Video'}</button>{/if}
            <button class={waitKind === 'primeout' ? 'ghost' : 'primary'} onclick={() => session && identify(session)}>{it ? 'Not this? Change' : 'Identify'}</button>
            {#if !it && session.id}<button class="ghost" title="Look it up again now: Netflix activity, Prime Video history or TMDB" disabled={autoBusy[session.id]} onclick={() => session && autoIdentify(session)}>{autoBusy[session.id] ? 'Asking…' : 'Auto identify'}</button>{/if}
          {/if}
          <Share {session} item={it} />
          {#if session.id && !session.hidden}<button class="ghost" title="Someone else is watching: hide it and keep it out of Trakt and Simkl" onclick={() => session && notMine(session)}>Not mine</button>{/if}
          {#if it}<SiteLinks links={it.links} size={32} />{/if}
        </div>
      </div>
    </div>
  {:else}
    <div class="idle">
      <h1>Nothing playing</h1>
      <p>When the TV, the box or Plex plays something, it shows up here.</p>
    </div>
  {/if}
  </div>
</section>

<style>
  .hero { position: relative; overflow: hidden; background: #241a2c; border-bottom: 1px solid #2e2236;
    padding: 28px 40px 40px; isolation: isolate; }
  .inner { max-width: 1200px; margin: 0 auto; display: flex; flex-direction: column; gap: 28px; }
  .hero::before { content: ''; position: absolute; inset: -40px; z-index: -2; background: var(--poster) center / cover;
    filter: blur(48px) saturate(1.3); opacity: 0.55; transform: scale(1.1); }
  .veil { position: absolute; inset: 0; z-index: -1;
    background: linear-gradient(90deg, rgba(20, 14, 26, 0.92) 0%, rgba(20, 14, 26, 0.7) 55%, rgba(20, 14, 26, 0.45) 100%),
      linear-gradient(0deg, rgba(11, 12, 15, 0.9) 0%, transparent 45%); }
  header { display: flex; align-items: center; justify-content: space-between; gap: 16px; }
  .when { display: flex; align-items: center; gap: 10px; font-size: 14px; color: #cdb9d8; }
  .live { display: inline-flex; align-items: center; gap: 6px; padding: 5px 10px; border-radius: 999px;
    background: rgba(74, 222, 128, 0.16); color: #86efac; font-size: 12px; font-weight: 700; }
  .dot { width: 7px; height: 7px; border-radius: 4px; background: var(--ok); animation: pulse 2s infinite; }
  .live.paused { background: rgba(251, 191, 36, 0.16); color: #fcd34d; }
  .live.paused .dot { background: #fbbf24; animation: none; }
  .clock { margin-left: auto; padding: 6px 12px; border-radius: 10px; background: rgba(0, 0, 0, 0.35);
    color: #f4ecf8; font-size: 16px; font-weight: 600; font-variant-numeric: tabular-nums; white-space: nowrap; }
  @keyframes pulse { 50% { opacity: 0.35; } }
  .body { display: flex; flex-wrap: wrap; align-items: flex-end; gap: 36px; }
  .poster { position: relative; flex: 0 0 240px; aspect-ratio: 2 / 3; border-radius: 16px; overflow: hidden;
    background: #4a3458; box-shadow: 0 30px 70px rgba(0, 0, 0, 0.55), 0 0 0 1px rgba(255, 255, 255, 0.06);
    display: flex; align-items: flex-end; padding: 18px; }
  .poster img { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
  .plogo { position: absolute; top: 14px; left: 14px; filter: drop-shadow(0 4px 10px rgba(0, 0, 0, 0.5)); }
  .ptitle { font-family: var(--display); font-weight: 700; font-size: 26px; line-height: 1.05; }
  .info { flex: 1 1 380px; min-width: 0; display: flex; flex-direction: column; gap: 14px; padding-bottom: 6px; }
  h1 { margin: 0; font-size: clamp(34px, 5vw, 56px); line-height: 1; letter-spacing: -0.03em; }
  .ep { font-size: 20px; color: #e3d6ea; }
  .where { display: flex; align-items: center; gap: 10px; font-size: 14px; color: #cdb9d8; }
  .progress { display: flex; flex-direction: column; gap: 8px; max-width: 640px; margin-top: 4px; }
  .track { display: flex; align-items: center; gap: 12px; }
  .pct { min-width: 3.5ch; text-align: right; font-size: 15px; font-weight: 700; color: var(--text);
    font-variant-numeric: tabular-nums; }
  .bar { flex: 1; height: 6px; border-radius: 3px; background: rgba(255, 255, 255, 0.14); overflow: hidden; }
  .bar span { display: block; height: 100%; background: var(--accent); border-radius: 3px; transition: width 1s linear; }
  .meta { display: flex; justify-content: space-between; gap: 12px; font-size: 13px; color: #cdb9d8;
    font-variant-numeric: tabular-nums; }
  .meta strong { color: var(--text); }
  .identifying { display: flex; flex-direction: column; gap: 8px; max-width: 640px; padding: 12px 14px; border-radius: 12px;
    background: rgba(0, 0, 0, 0.28); border: 1px solid rgba(255, 255, 255, 0.08); }
  .ihead { display: flex; align-items: center; gap: 8px; font-size: 14px; }
  .elapsed { margin-left: auto; font-size: 12px; color: #a995b6; font-variant-numeric: tabular-nums; }
  .identifying p { margin: 0; font-size: 13px; line-height: 1.45; color: #cdb9d8; }
  .spin { width: 14px; height: 14px; border-radius: 50%; border: 2px solid rgba(255, 255, 255, 0.2); border-top-color: var(--accent);
    animation: spin 0.9s linear infinite; flex: none; }
  .ibar { height: 4px; border-radius: 2px; background: rgba(255, 255, 255, 0.1); overflow: hidden; position: relative; }
  .ibar span { position: absolute; top: 0; bottom: 0; width: 35%; border-radius: 2px; background: var(--accent); animation: slide 1.6s ease-in-out infinite; }
  @keyframes spin { to { transform: rotate(360deg); } }
  @keyframes slide { 0% { left: -35%; } 100% { left: 100%; } }
  @media (prefers-reduced-motion: reduce) { .spin, .ibar span { animation: none; } .ibar span { left: 0; width: 100%; opacity: 0.4; } }
  .acts { display: flex; flex-wrap: wrap; align-items: center; gap: 14px; margin-top: 6px; }
  .primary { min-height: 44px; padding: 0 18px; border-radius: 12px; border: 0; background: var(--text); color: #0b0c0f;
    font-weight: 700; font-size: 14px; }
  .primary:hover { background: #fff; }
  .ghost { min-height: 44px; padding: 0 16px; border-radius: 12px; border: 1px solid rgba(255, 255, 255, 0.18); background: transparent;
    color: var(--text-2); font: inherit; font-weight: 600; cursor: pointer; }
  .ghost:hover { color: var(--text); border-color: rgba(255, 255, 255, 0.35); }
  .idle h1 { font-size: 40px; }
  .idle p { color: #cdb9d8; margin: 8px 0 0; }
  @media (max-width: 640px) {
    .hero { padding: 20px 16px 28px; }
    .poster { flex-basis: 150px; }
  }
  .yr { color: var(--muted); }
</style>
