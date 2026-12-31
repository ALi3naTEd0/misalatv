<script lang="ts">
  // What waits for you, and under it how every device and connection is: in
  // one place, out of the way while all is well.
  import { autoBusy, autoIdentify, confirmGuess, identify, markFinished, notMine, setHidden } from './actions.svelte'
  import type { Session } from './api'
  import { current, howLong, shortDate, sinkName, time, titleOf, versionText } from './format'
  import { app, maybeFinished, needsYou, notListed } from './store.svelte'

  let { onclose }: { onclose: () => void } = $props()
  let dialog: HTMLDialogElement
  $effect(() => { dialog.showModal() })

  // media servers and the apps followed on their own: where you play from, not a screen you play on
  const LIBRARIES: Record<string, string> = { plex: 'Plex', jellyfin: 'Jellyfin', emby: 'Emby' }
  const STATE: Record<string, string> = { playing: 'Playing', paused: 'Paused', idle: 'On', off: 'Off', waiting: 'Accept it on the TV' }
  const st = $derived(app.status)
  const needs = $derived(needsYou(app.history))
  const later = $derived(notListed(app.history))
  const maybe = $derived(maybeFinished(app.history))
  const screens = $derived(st?.devices.filter(d => !LIBRARIES[d.kind] && d.kind !== 'kodi') ?? [])
  const libraries = $derived(st?.devices.filter(d => LIBRARIES[d.kind]) ?? [])
  const playing = (id: number) => app.now.some(s => s.device.id === id)
  function screenState(d: (typeof screens)[number]) {
    if (d.state) return d.kind === 'phoneapp' && d.state.state === 'off' ? 'Linked' : STATE[d.state.state] ?? ''
    return playing(d.id) ? 'Playing' : ''
  }
  const active = (s?: string) => s === 'playing' || s === 'paused'

  function why(s: Session) {
    const g = s.items.find(i => i.guessed)
    if (g?.kind === 'movie') return `${s.app.name} only said the name, and several films have it. ${g.year || 'The newest'} is a guess.`
    if (g) return `${s.app.name} didn't say which episode. Season ${g.season}, episode ${g.episode} is a guess from your progress.`
    if (s.not_in_profile) return `Not in your ${s.not_in_profile} profile: probably someone else's.`
    if (!s.items.length) return `${s.app.name} did not say what it was.`
    const bad = new Map(s.items.flatMap(i => Object.entries(i.deliveries)).filter(([, d]) => d.status === 'error'))
    return [...bad].map(([k]) => `${sinkName(k)} did not take it.`).join(' ')
  }
  const missing = (s: Session) => [...new Set(s.items.flatMap(i => Object.entries(i.deliveries)).filter(([, d]) => d.status === 'not_found').map(([k]) => sinkName(k)))].join(' and ')
  function which(s: Session) {
    const it = current(s)
    return [it?.kind === 'episode' && it.episode ? `Episode ${it.episode}` : '', `${shortDate(s.started_at)}, ${time(s.started_at)}`, howLong(s.played_secs)].filter(Boolean).join(' · ')
  }
  // the Identify dialog opens over the page, not over this one
  function pick(s: Session) { dialog.close(); identify(s) }
</script>

<dialog bind:this={dialog} aria-labelledby="panel-h" {onclose} onclick={(e) => e.target === dialog && dialog.close()}>
  <div class="in">
    <header>
      <h1 id="panel-h">{needs.length ? `${needs.length} to review` : 'All good'}</h1>
      <button class="close" onclick={() => dialog.close()}>Close</button>
    </header>
    {#if !needs.length}<p class="none">{later.length || maybe.length ? 'Nothing needs you.' : 'Everything you watched is identified and sent.'}</p>{/if}
    {#each needs as s (s.id)}
      <section class="need">
        <b>{titleOf(s)}</b>
        <span class="m">{which(s)}</span>
        <p>{why(s)}</p>
        <div class="acts">
          {#if s.items.some(i => i.guessed)}
            <button class="primary" onclick={() => confirmGuess(s)}>Yes, send it</button>
            <button class="ghost" onclick={() => pick(s)}>Change</button>
          {:else if s.not_in_profile}
            <button class="primary" onclick={() => notMine(s)}>Not mine</button>
            <button class="ghost" onclick={() => pick(s)}>It was me</button>
          {:else}
            <button class={s.items.length ? 'ghost' : 'primary'} onclick={() => pick(s)}>{s.items.length ? 'Change title' : 'Identify'}</button>
            {#if !s.items.length}<button class="ghost" title="Look it up again now: Netflix activity, Prime Video history or TMDB" disabled={autoBusy[s.id]} onclick={() => autoIdentify(s)}>{autoBusy[s.id] ? 'Asking…' : 'Try again'}</button>{/if}
            <button class="ghost" onclick={() => setHidden(s, true)}>Hide</button>
          {/if}
        </div>
      </section>
    {/each}

    {#if later.length}
      <details class="later">
        <summary>{later.length} {later.length === 1 ? 'waits' : 'wait'} for {[...new Set(later.map(missing))].join(', ')} to list {later.length === 1 ? 'it' : 'them'}</summary>
        <p>misala.tv asks again every day and sends {later.length === 1 ? 'it' : 'them'} by itself.</p>
        {#each later as s (s.id)}
          <div class="wait"><span>{titleOf(s)}<small>{which(s)}</small></span><button onclick={() => pick(s)}>Change title</button></div>
        {/each}
      </details>
    {/if}

    {#if maybe.length}
      <details class="later">
        <summary>{maybe.length} not sent: did you finish {maybe.length === 1 ? 'it' : 'them'}?</summary>
        <p>Played for the whole length, but the app did not say it got to the end.</p>
        {#each maybe as s (s.id)}
          <div class="wait"><span>{titleOf(s)}<small>{which(s)}</small></span><button onclick={() => markFinished(s)}>I finished it</button></div>
        {/each}
      </details>
    {/if}

    {#if st}
      <h2>Screens</h2>
      {#each screens as d (d.id)}
        <div class="li"><i class="dot" class:on={active(d.state?.state) || playing(d.id)} class:warn={d.state?.state === 'waiting'}></i>
          <span>{d.name}{#if d.test}<small title="Test mode: kept apart from your history"> test</small>{/if}{#if d.state?.model}<small title="What the device says it is">{d.state.model}</small>{/if}</span>
          <em>{screenState(d)}</em></div>
      {/each}
      <a class="li" href="#/setup" onclick={() => dialog.close()}><i></i><span>Add a TV or box</span></a>

      <h2>Connections</h2>
      {#each libraries as d (d.id)}
        {@const off = d.kind !== 'plex' && d.state?.state === 'off'}
        <div class="li"><i class="dot" class:on={!off}></i><span>{LIBRARIES[d.kind]}</span><em>{playing(d.id) ? 'Playing' : off ? 'Off' : 'Connected'}</em></div>
      {/each}
      {#each st.sinks as k (k)}
        <div class="li"><i class="dot" class:on={!st.read_only}></i><span>{sinkName(k)}</span>
          <em title={st.live?.includes(k) ? `${sinkName(k)} shows what you watch while it plays` : undefined}>{st.read_only ? 'Check only' : st.live?.includes(k) ? 'Live' : 'When you finish'}</em></div>
      {/each}
      {#if st.discord !== 'off'}
        <div class="li"><i class="dot" class:on={st.discord_live}></i><span>Discord</span><em>{st.discord === 'dry-run' ? 'Preview only' : st.discord_live ? 'Live' : 'Discord is closed'}</em></div>
      {/if}
      <a class="li" href="#/setup" onclick={() => dialog.close()}><i class="dot" class:on={st.cloud?.state === 'linked' && st.cloud.relay}></i>
        <span>Your account{#if st.cloud?.state === 'linked'}<small>{st.cloud.account}</small>{/if}</span>
        <em>{st.cloud?.state === 'linked' ? (st.cloud.relay ? 'Connected' : 'Connecting…') : st.cloud?.state === 'waiting' ? 'Waiting for the code' : 'Connect'}</em></a>
      <a class="ver" href="#/about" onclick={() => dialog.close()}>misala.tv {versionText(st.version)}</a>
    {/if}
  </div>
</dialog>

<style>
  dialog { width: min(430px, 100vw); max-width: none; height: 100dvh; max-height: none; margin: 0 0 0 auto; padding: 0; border: 0; background: var(--surface); color: var(--text); overflow-y: auto; }
  dialog::backdrop { background: rgba(0, 0, 0, 0.6); }
  .in { padding: 26px 30px 48px; }
  header { display: flex; align-items: center; justify-content: space-between; margin-bottom: 10px; }
  h1 { margin: 0; font-size: 26px; }
  .close { min-height: 44px; padding: 0; border: 0; background: none; color: var(--text-2); }
  .close:hover { color: var(--text); }
  .none { margin: 0; color: var(--text-2); }
  .need { padding: 18px 0; border-top: 1px solid var(--line); }
  .need b, .m { display: block; }
  b { font-weight: 600; }
  .m, small, em, .ver { color: var(--muted); font-size: 13px; }
  .need p { margin: 6px 0 14px; color: var(--text-2); font-size: 14px; }
  .acts { display: flex; flex-wrap: wrap; gap: 8px; }
  .acts button { min-height: 38px; padding: 0 15px; font-size: 13px; }
  .later { margin-top: 18px; padding: 14px 0; border-top: 1px solid var(--line); font-size: 14px; }
  .later summary { color: var(--text-2); cursor: pointer; }
  .later p { margin: 8px 0; color: var(--muted); font-size: 13px; }
  .wait { display: flex; align-items: center; justify-content: space-between; gap: 14px; padding: 9px 0; }
  .wait small { display: block; }
  .wait button { flex: none; min-height: 36px; padding: 0; border: 0; background: none; color: var(--text-2); font-size: 13px; text-decoration: underline; text-underline-offset: 3px; }
  h2 { margin: 34px 0 6px; font-size: 17px; }
  .li { display: grid; grid-template-columns: 7px minmax(0, 1fr) auto; align-items: center; gap: 14px; min-height: 44px; padding: 4px 0; color: inherit; text-decoration: none; }
  a.li:hover, .ver:hover { text-decoration: underline; }
  .li small { display: block; line-height: 1.3; }
  em { font-style: normal; }
  .dot { width: 7px; height: 7px; border-radius: 50%; background: #6b6a6e; }
  .dot.on { background: var(--ok); }
  .dot.warn { background: var(--warn); }
  .ver { display: inline-block; margin-top: 28px; text-decoration: none; }
</style>
