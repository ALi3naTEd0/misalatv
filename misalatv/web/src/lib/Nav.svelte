<script lang="ts">
  import { onMount } from 'svelte'
  import { app, needsYou, type Route } from './store.svelte'
  import Panel from './Panel.svelte'
  import Search from './Search.svelte'
  import Mark from './Mark.svelte'
  import { markState } from './mark.svelte'

  type Place = { r: Route; label: string; icon: string }
  const places = $derived<Place[]>([
    { r: 'home', label: 'Home', icon: 'M3 11l9-7 9 7v9H3z' },
    { r: 'history', label: 'History', icon: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 7v5l3 2' },
    { r: 'list', label: 'List', icon: 'M6 3h12v18l-6-4-6 4z' },
    { r: 'insights', label: 'Insights', icon: 'M5 20v-8M12 20V4M19 20v-5' },
    // TEMP: the test devices' home (see TestHome.svelte), while one is in test mode
    ...(app.status?.devices.some(d => d.test) ? [{ r: 'test' as Route, label: 'Test', icon: 'M9 3h6M10 3v6l-5 9a2 2 0 0 0 2 3h10a2 2 0 0 0 2-3l-5-9V3' }] : []),
  ])
  const GEAR = 'M4 7h10M18 7h2M4 17h2M10 17h10M14 7a2 2 0 1 0 4 0 2 2 0 0 0-4 0M6 17a2 2 0 1 0 4 0 2 2 0 0 0-4 0'
  const at = $derived(app.route === 'recap' || app.route === 'services' ? 'insights' : app.route === 'about' || app.route === 'browser' ? 'setup' : app.route)
  const href = (r: Route) => (r === 'home' ? '#/' : `#/${r}`)

  const count = $derived(needsYou(app.history).length)
  const mark = $derived(markState())
  const asking = $derived(app.status?.devices.some(d => d.state?.state === 'waiting') ?? false)
  // inside MiSalaTV's phone app: its own screen ("This phone") opens from
  // here, and its bar goes. An app from before that keeps its bar, with the mark
  const phone = (window as unknown as { MiSalaTVApp?: { start?(): void; phone?(): void } }).MiSalaTVApp
  const oldApp = navigator.userAgent.includes('MiSalaTV-App') && !phone?.phone
  onMount(() => phone?.start?.())
  let y = $state(0)
  let panel = $state(false)
  let search = $state(false)
  function key(e: KeyboardEvent) {
    const el = document.activeElement
    if (e.key !== '/' || e.ctrlKey || e.metaKey || e.altKey || document.querySelector('dialog[open]')
      || el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement || el instanceof HTMLSelectElement) return
    e.preventDefault()
    search = true
  }
</script>

<svelte:window bind:scrollY={y} onkeydown={key} />

{#snippet icon(d: string)}<svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path {d} /></svg>{/snippet}

<header class:solid={y > 30} class:over={app.route === 'home' || app.route === 'where'}>
  {#if !oldApp}<a class="mark" href="#/" aria-label="misala.tv home" title={{ on: 'Home: something is playing', ask: 'Home: something waits for you', rest: 'Home: nothing is playing' }[mark]} aria-current={app.route === 'home' ? 'page' : undefined}><span class="name"><Mark state={mark} /><span>misala<span class="tv">.tv</span></span></span></a>{/if}
  <nav class="places" aria-label="Main">
    {#each places.filter(p => p.r !== 'home') as p (p.r)}<a href={href(p.r)} class:on={at === p.r} aria-current={app.route === p.r ? 'page' : undefined}>{p.label}</a>{/each}
  </nav>
  <div class="tools">
    <button onclick={() => (search = true)} title="Search any movie or show, and where to watch it ( / )">
      {@render icon('M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14zM21 21l-5-5')}<span class="w">Search</span>
    </button>
    <button onclick={() => (panel = true)} title="What needs you, your devices and connections"
      aria-label={count ? `${count} to review` : asking ? 'A TV waits for you to accept' : 'All good: devices and connections'}>
      <i class="dot" class:warn={count || asking}></i><span>{#if count}{count} to review{:else if asking}Accept<span class="w"> on the TV</span>{:else}All good{/if}</span>
    </button>
    {#if phone?.phone}<button onclick={() => phone?.phone?.()} aria-label="This phone" title="This phone">{@render icon('M8 3h8a1.5 1.5 0 0 1 1.5 1.5v15A1.5 1.5 0 0 1 16 21H8a1.5 1.5 0 0 1-1.5-1.5v-15A1.5 1.5 0 0 1 8 3zM11 18h2')}</button>{/if}
    <a class="gear" class:on={at === 'setup'} href="#/setup" aria-label="Settings" title="Settings">{@render icon(GEAR)}</a>
  </div>
</header>

<!-- on a phone: at hand, at the bottom, each with its name -->
<nav class="tabs-bar" aria-label="Main">
  {#each [...places, { r: 'setup' as Route, label: 'Settings', icon: GEAR }] as p (p.r)}
    <a href={href(p.r)} class:on={at === p.r} aria-current={app.route === p.r ? 'page' : undefined}>{@render icon(p.icon)}{p.label}</a>
  {/each}
</nav>

{#if panel}<Panel onclose={() => (panel = false)} />{/if}
{#if search}<Search onclose={() => (search = false)} />{/if}

<style>
  header { position: sticky; top: 0; z-index: 10; height: var(--head); padding: 0 var(--side); display: flex; align-items: center; gap: 36px;
    background: var(--bg); transition: background 0.25s; }
  header.over { margin-bottom: calc(-1 * var(--head)); background: transparent; }
  header.solid { background: rgba(10, 10, 11, 0.88); backdrop-filter: blur(18px); }
  .places { flex: 1; display: flex; gap: 28px; }
  a, button { color: var(--text-2); font-weight: 500; text-decoration: none; }
  /* the name on the menu's own line of text, the sofa with it */
  .name { display: flex; align-items: baseline; gap: 9px; line-height: 1; position: relative; top: -6px; }
  .mark { display: flex; align-items: center; min-height: 44px; color: var(--text); font-size: 17px; font-weight: 600; letter-spacing: -0.02em; }
  .tv { color: var(--live); }
  .places a { display: flex; align-items: center; min-height: 44px; }
  .tools { display: flex; align-items: center; gap: 24px; }
  .tools button, .gear { display: flex; align-items: center; gap: 9px; min-width: 24px; min-height: 44px; padding: 0; border: 0; background: none; }
  a:hover, button:hover, a.on { color: var(--text); }
  /* over the picture: brighter, to read on any of them */
  .over:not(.solid) :is(a, button) { color: var(--text); }
  .over:not(.solid) .places a:not(.on, :hover) { opacity: 0.78; }
  .dot { width: 7px; height: 7px; border-radius: 50%; background: var(--ok); }
  .dot.warn { background: var(--warn); }
  .tabs-bar { display: none; }
  @media (max-width: 760px) {
    header { justify-content: space-between; gap: 0; }
    .places, .w, .gear { display: none; }
    .tools { margin-left: auto; gap: 8px; }
    .tools button { min-width: 44px; justify-content: center; gap: 7px; font-size: 14px; white-space: nowrap; }
    .tabs-bar { position: fixed; inset: auto 0 0; z-index: 10; display: flex; padding: 8px 4px calc(8px + env(safe-area-inset-bottom));
      background: var(--bg); border-top: 1px solid var(--line); }
    .tabs-bar a { flex: 1; display: grid; justify-items: center; gap: 4px; padding: 5px 0; color: var(--muted); font-size: 12px; }
    .tabs-bar a.on { color: var(--text); }
  }
  /* the narrowest: the mark without its name, to leave the state its words */
  @media (max-width: 350px) { .name { gap: 0; font-size: 0; } }
</style>
