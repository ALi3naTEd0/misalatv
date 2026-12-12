<script lang="ts">
  // TEMP: a home for the devices in test mode (a browser or TV you are
  // trying out). What they play is already kept apart (test profile, never
  // sent); this page only shows it. To remove: this file, its route in
  // store.svelte.ts and App.svelte, and its link in Nav.svelte.
  import { onMount } from 'svelte'
  import { api, type Session } from './api'
  import { app } from './store.svelte'
  import { minutes, shortDate, time, titleOf } from './format'
  import NowPlaying from './NowPlaying.svelte'

  let now = $state<Session[]>([])
  let past = $state<Session[]>([])
  async function load() {
    try { now = (await api.now(true)).sessions } catch { /* offline: the banner says so */ }
  }
  async function loadPast() {
    try { past = (await api.history(30, true)).sessions } catch {}
  }
  onMount(() => {
    load(); loadPast()
    const t = [setInterval(load, 5000), setInterval(loadPast, 30000)]
    return () => t.forEach(clearInterval)
  })
  const tests = $derived(app.status?.devices.filter(d => d.test) ?? [])
  const recent = $derived(past.filter(s => !s.open).slice(0, 30))
</script>

<div class="page">
  <h1>Test</h1>
  <p class="lead">What {tests.map(d => d.name).join(', ') || 'your test devices'} play{tests.length === 1 ? 's' : ''}: kept apart from your history and stats, and never sent to Trakt, Simkl or Discord.</p>

  {#each now as s (s.id)}
    <NowPlaying session={s} />
  {:else}
    <section class="card empty">Nothing playing on a test device.</section>
  {/each}

  <section class="card">
    <h2>Last 30 days</h2>
    {#each recent as s (s.id)}
      <div class="row">
        <span class="t">{titleOf(s)}</span>
        <span class="m">{s.app.name} · {s.device.name} · {shortDate(s.started_at)} {time(s.started_at)} · {minutes(s.played_secs)}</span>
      </div>
    {:else}
      <p class="m">Nothing yet.</p>
    {/each}
  </section>
</div>

<style>
  .page { padding: 32px 40px 56px; max-width: 980px; width: 100%; margin: 0 auto; box-sizing: border-box; display: flex; flex-direction: column; gap: 20px; }
  h1 { margin: 0; font-size: 28px; }
  h2 { margin: 0 0 6px; font-size: 18px; }
  .lead { margin: 0; color: var(--text-2); font-size: 15px; line-height: 1.5; }
  .card { padding: 20px 24px; border-radius: 18px; background: var(--surface); border: 1px solid var(--line); }
  .empty { color: var(--text-2); }
  .row { display: flex; flex-direction: column; padding: 8px 0; border-top: 1px solid var(--line); }
  .row:first-of-type { border-top: 0; }
  .t { font-weight: 600; }
  .m { color: var(--text-2); font-size: 13px; margin: 0; }
  @media (max-width: 640px) { .page { padding: 24px 16px 40px; } }
</style>
