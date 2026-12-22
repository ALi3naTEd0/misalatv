<script lang="ts">
  import { api, type Art, type Session } from './api'
  import { clock } from './clock.svelte'
  import { artOf, sized } from './art'
  import { clockTime, current, time, titleOf } from './format'
  import Menu from './Menu.svelte'
  import QualityChips from './QualityChips.svelte'
  import AppName from './AppName.svelte'
  import SiteLinks from './SiteLinks.svelte'
  import Share from './Share.svelte'
  import { autoBusy, autoIdentify, identify, notMine } from './actions.svelte'

  // last: what was watched last, shown while nothing plays
  let { session, last }: { session?: Session; last?: Session } = $props()

  const it = $derived(session ? current(session) : last && current(last))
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

  // the title's wide picture and its own logo
  let art = $state<Art>()
  let logoFailed = $state(false)
  const artKind = $derived(it?.ids.tmdb ? (it.kind === 'movie' ? 'movie' : 'show') : undefined)
  const artId = $derived(it?.ids.tmdb)
  $effect(() => {
    const kind = artKind, id = artId
    art = undefined
    logoFailed = false
    if (!kind || !id) return
    let gone = false
    artOf(kind, id).then(a => { if (!gone) art = a })
    return () => { gone = true }
  })
  const title = $derived(session ? titleOf(session) : last ? titleOf(last) : '')
  const place = $derived(!it ? (session?.hint?.subtitle ?? '') : it.kind === 'movie' ? (it.year ? String(it.year) : '')
    : it.season !== undefined && it.episode ? (it.season === 0 ? `Special ${it.episode}` : `Season ${it.season}, episode ${it.episode}`) : '')
</script>

{#snippet picture()}
  <div class="bg">
    {#if art?.backdrop}<img src={sized(art.backdrop, 'w1280')} srcset="{sized(art.backdrop, 'w780')} 780w, {sized(art.backdrop, 'w1280')} 1280w, {sized(art.backdrop, 'original')} 3840w" sizes="100vw" alt="" />
    {:else if it?.poster}<img class="soft" src={it.poster} alt="" />{/if}
  </div>
{/snippet}
{#snippet names()}
  {#if art?.logo && !logoFailed}
    <h1 class="mark"><img src={art.logo} alt={title} onerror={() => (logoFailed = true)} /></h1>
  {:else}<h1>{title}</h1>{/if}
  {#if it?.kind === 'episode' && it.episode_title}<div class="ep">{it.episode_title}</div>{/if}
  {#if place}<div class="place">{place}</div>{/if}
{/snippet}

{#if session}
<section class="hero" class:bare={!it} aria-label="Now playing">
  {@render picture()}
  {@render names()}
  <!-- the time goes with its bar, and where it plays under it: nothing over the title's own logo -->
  <div class="meta">
    {#if session.quality}<QualityChips q={session.quality} />{/if}
    <div class="left">
      {#if session.progress !== undefined && pos !== undefined && total}
        <b title={session.progress_estimated ? 'The app does not say where it is: this goes by where you left it and what has played since' : undefined}>{session.progress_estimated ? 'About ' : ''}{Math.round((left ?? 0) / 60)} min left{#if session.ends_at}, ends at {time(session.ends_at)}{/if}</b>
        <span>{session.progress_estimated ? '~' : ''}{clockTime(pos)} / {it?.runtime_estimated && !session.duration_secs ? '~' : ''}{clockTime(total)}</span>
      {:else if it && session.open && pos !== undefined && pos > 0}
        <b>{clockTime(pos)} watched</b><span>No one lists how long this is yet</span>
      {/if}
    </div>
  </div>

  {#if waiting}
    <div class="wait" role="status">
      <b>{waitKind === 'netflix' || waitKind === 'lookup' ? 'Identifying…' : 'Not identified'} <span>{clockTime(waitedSecs)}</span></b>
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
    <div class="track">
      <div class="bar" role="progressbar" aria-label="Watched" aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100}><i style:width="{((frac ?? 0) * 100).toFixed(1)}%"></i></div>
      <span aria-hidden="true">{session.progress_estimated ? '~' : ''}{pct}%</span>
    </div>
  {:else}<div class="gap"></div>{/if}
  <div class="row">
    <div class="on"><i class="dot" class:still={session.paused || session.ad}></i>{session.ad ? 'Ad break on' : session.paused ? 'Paused on' : session.open ? 'Now on' : 'Just ended on'} <AppName app={session.app} />{#if session.device.name !== session.app.name}<span>{session.device.name}</span>{/if}</div>
    <div class="acts">
      {#if it}<SiteLinks links={it.links} size={28} />{/if}
      {#if !session.live && !it}
        {#if waitKind === 'primeout' && /signed/i.test(primeOut)}<button class="primary" disabled={primeConnecting} onclick={connectPrime}>{primeConnecting ? 'Connecting…' : 'Connect Prime Video'}</button>{/if}
        <button class={waitKind === 'primeout' ? 'ghost' : 'primary'} onclick={() => session && identify(session)}>Identify</button>
        {#if session.id}<button class="ghost" title="Look it up again now: Netflix activity, Prime Video history or TMDB" disabled={autoBusy[session.id]} onclick={() => session && autoIdentify(session)}>{autoBusy[session.id] ? 'Asking…' : 'Try again'}</button>{/if}
      {/if}
      {#if !session.live && it}<button class="ghost" onclick={() => session && identify(session)}>Wrong title?</button>{/if}
      <Share {session} item={it} />
      {#if !session.live && session.id && !session.hidden}
        <Menu up>
          <button title="Someone else is watching: hide it and keep it out of Trakt and Simkl" onclick={() => session && notMine(session)}>Not mine, someone else is watching</button>
        </Menu>
      {/if}
    </div>
  </div>
</section>
{:else if last && it}
<section class="hero rest" aria-label="Last watched">
  {@render picture()}
  {@render names()}
  <div class="on under">Nothing playing<span>Last watched on {last.app.name}, {time(last.ended_at ?? last.last_seen_at)}</span></div>
</section>
{:else}
<section class="idle">
  <h1>Nothing playing</h1>
  <p>When the TV, the box or Plex plays something, it shows up here.</p>
</section>
{/if}

<style>
  .hero { position: relative; isolation: isolate; display: flex; flex-direction: column; justify-content: flex-end; min-height: min(82vh, 780px); padding: 120px var(--side) 44px; }
  .hero.bare { min-height: 0; padding-top: 150px; }
  .hero.rest { min-height: min(62vh, 600px); }
  .rest .bg { opacity: 0.8; }
  .bg { position: absolute; inset: 0 0 1px; z-index: -1; overflow: hidden; }
  .bg img { width: calc(100% - 2px); height: calc(100% - 4px); object-fit: cover; object-position: center 22%; display: block; animation: in 0.5s; }
  .bg .soft { filter: blur(60px) saturate(1.2); opacity: 0.5; transform: scale(1.2); }
  @keyframes in { from { opacity: 0; } }
  .bg::after { content: ''; position: absolute; inset: -2px; background: linear-gradient(0deg, var(--bg) 2%, rgba(10, 10, 11, 0.74) 32%, rgba(10, 10, 11, 0.06) 70%),
    linear-gradient(90deg, rgba(10, 10, 11, 0.72), transparent 58%), linear-gradient(180deg, rgba(10, 10, 11, 0.76), transparent 190px); }
  .on { display: flex; align-items: center; gap: 10px; font-weight: 500; }
  .on span { color: var(--text-2); font-weight: 400; }
  .dot { width: 7px; height: 7px; border-radius: 50%; background: var(--live); }
  .dot.still { background: var(--text-2); }
  h1 { margin: 0 0 16px; max-width: 18ch; font-size: clamp(36px, 5.2vw, 64px); text-wrap: balance; }
  .mark { max-width: none; line-height: 0; }
  .mark img { max-width: min(400px, 72vw); max-height: 170px; object-fit: contain; object-position: left bottom; }
  .ep { font-size: 20px; font-weight: 500; letter-spacing: -0.01em; }
  .place { color: var(--text-2); }
  .meta { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 14px 28px; margin-top: 14px; }
  .under { margin-top: 14px; }
  .wait { max-width: 68ch; margin-top: 20px; }
  .wait b { font-weight: 600; }
  .wait span { margin-left: 6px; color: var(--muted); font-weight: 400; font-variant-numeric: tabular-nums; }
  .wait p { margin: 6px 0 0; color: var(--text-2); }
  .track { display: flex; align-items: center; gap: 18px; margin: 20px 0 16px; }
  .track span { color: var(--text); font-size: 14px; font-weight: 500; font-variant-numeric: tabular-nums; }
  .bar { flex: 1; height: 3px; border-radius: 3px; background: rgba(255, 255, 255, 0.22); }
  .bar i { display: block; height: 100%; border-radius: 3px; background: var(--live); transition: width 1s linear; }
  .gap { height: 24px; }
  .row { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 14px 28px; }
  .left { display: flex; flex-wrap: wrap; gap: 0 14px; font-variant-numeric: tabular-nums; }
  .left b { font-weight: 500; }
  .left span { color: var(--text-2); }
  .acts { display: flex; flex-wrap: wrap; align-items: center; gap: 10px; }
  .idle { padding: 150px var(--side) 30px; }
  .idle h1 { margin: 0; }
  .idle p { margin: 14px 0 0; color: var(--text-2); font-size: 16px; }
  @media (max-width: 760px) {
    .hero { min-height: 84vh; padding-bottom: 28px; }
    .hero.rest { min-height: 58vh; }
    .hero.bare, .idle { padding-top: 96px; }
    .bg { bottom: 42%; }
    .bg img { object-position: center; }
    .bg::after { background: linear-gradient(0deg, var(--bg) 0, transparent 46%, transparent 70%, rgba(10, 10, 11, 0.72)); }
    .mark img { max-width: 64vw; max-height: 96px; }
    .acts { width: 100%; }
    .acts > :global(.links) { flex-basis: 100%; margin: 0 0 0 -6px; }
  }
</style>
