<script lang="ts">
  // Settings: bring history from other apps, and where your ratings go.
  import { onMount } from 'svelte'
  import { api, type ImportState, type Ratings } from './api'
  import { sinkName } from './format'
  import Logo from './Logo.svelte'
  import { loadRatings, toast } from './store.svelte'

  const NAME: Record<string, string> = { letterboxd: 'Letterboxd', imdb: 'IMDb', tvtime: 'TV Time', csv: 'Your CSV' }
  let st = $state<ImportState>()
  let rt = $state<Ratings>()
  let busy = $state(false)
  let showMissed = $state(false)
  let input: HTMLInputElement
  let timer: ReturnType<typeof setTimeout> | undefined

  async function refresh() {
    try { st = await api.importState() } catch { /* shown as nothing */ }
    clearTimeout(timer)
    if (st?.job?.state === 'matching') timer = setTimeout(refresh, 1500)
    else if (busy) { busy = false; loadRatings() }
  }
  onMount(() => {
    refresh()
    api.ratings().then(r => (rt = r)).catch(() => {})
    return () => clearTimeout(timer)
  })

  async function upload() {
    const f = input.files?.[0]
    if (!f) return
    busy = true
    showMissed = false
    try {
      await api.startImport(f)
      refresh()
    } catch (e) {
      busy = false
      toast((e as Error).message)
    } finally { input.value = '' }
  }
  async function remove(src: string) {
    if (!confirm(`Forget everything brought in from ${NAME[src] ?? src}? Your own history and the ratings you gave here stay.`)) return
    try { await api.removeImport(src); toast(`${NAME[src] ?? src} import removed`); refresh(); loadRatings() } catch (e) { toast((e as Error).message) }
  }
  async function setSend(k: string, on: boolean) {
    try {
      await api.setSetting(`rate:${k}`, on ? '1' : '')
      rt = await api.ratings()
      toast(on ? `Ratings you give here also go to ${sinkName(k)}` : `Ratings stay in MiSalaTV`)
    } catch (e) { toast((e as Error).message) }
  }
  const job = $derived(st?.job)
  const pct = $derived(job && job.titles ? Math.round((job.done / job.titles) * 100) : 0)
  const parts = (c: { movies: number; shows: number; episodes: number; ratings: number }) =>
    [c.movies && `${c.movies} films`, c.shows && `${c.shows} shows${c.episodes ? ` (${c.episodes} episodes)` : ''}`, c.ratings && `${c.ratings} ratings`].filter(Boolean).join(' · ')
</script>

<section class="step">
  <div class="num"></div>
  <div class="body">
    <h2>Bring your history</h2>
    <p class="tip">What you logged in Letterboxd, IMDb, TV Time or a spreadsheet. It stays in MiSalaTV: For you learns your taste from it and leaves out what you've seen.
      <b>It is never sent to Trakt or Simkl</b>, and it doesn't count in your hours.</p>
    <ul class="how">
      <li><b>Letterboxd</b> · Settings → Data → Export your data (the ZIP as it comes)</li>
      <li><b>IMDb</b> · Your ratings → ⋯ → Export (the CSV)</li>
      <li><b>TV Time</b> · the ZIP from its data export, if you saved one before it closed</li>
      <li><b>Any CSV</b> · columns like title, year, type, season, episode, date, rating, imdb or tmdb id</li>
    </ul>
    <div class="row">
      <input bind:this={input} type="file" accept=".zip,.csv,text/csv,application/zip" hidden onchange={upload} />
      <button class="primary" disabled={busy || job?.state === 'matching'} onclick={() => input.click()}>
        {job?.state === 'matching' ? 'Importing…' : 'Choose a file'}</button>
    </div>
    {#if job?.state === 'matching'}
      <div class="prog" role="progressbar" aria-valuenow={pct} aria-valuemin={0} aria-valuemax={100}>
        <div style:width="{pct}%"></div>
      </div>
      <p class="small">Finding {NAME[job.source] ?? job.source} titles on TMDB: {job.done} of {job.titles || '…'}</p>
    {:else if job?.state === 'done'}
      <p class="ok">From {NAME[job.source] ?? job.source}: {job.watched} new viewings{job.ratings ? ` and ${job.ratings} ratings` : ''}.
        {#if job.missed_count}<button class="link" onclick={() => (showMissed = !showMissed)}>{job.missed_count} not found</button>{/if}</p>
      {#if showMissed && job.missed?.length}
        <p class="small">TMDB didn't know these, or they could be more than one: {job.missed.join(' · ')}{job.missed_count > job.missed.length ? ' …' : ''}</p>
      {/if}
    {:else if job?.state === 'failed'}
      <p class="warn">The import stopped: {job.error}</p>
    {/if}
    {#each st?.imports ?? [] as c (c.source)}
      <div class="sink">
        <Logo slug={c.source} size={26} fallback={NAME[c.source] ?? c.source} />
        <div class="dn"><b>{NAME[c.source] ?? c.source}</b><span>{parts(c)}</span></div>
        <button class="ghost" onclick={() => remove(c.source)}>Remove</button>
      </div>
    {/each}

    <h3>Ratings</h3>
    <p class="tip">Rate with the stars in History and in Where to watch. Your ratings, and the ones you keep on Trakt or Simkl, tell For you what you like and what you don't.</p>
    {#each rt?.can_send ?? [] as k (k)}
      <div class="sink">
        <Logo slug={k} size={26} />
        <div class="dn"><b>{sinkName(k)}</b><span>{rt?.send.includes(k) ? 'Ratings you give here go there too' : 'Ratings stay in MiSalaTV'}</span></div>
        <label class="live">
          <input type="checkbox" role="switch" checked={rt?.send.includes(k)} onchange={(e) => setSend(k, e.currentTarget.checked)} />
          <span>Send ratings</span>
        </label>
      </div>
    {/each}
  </div>
</section>

<style>
  .step { display: flex; gap: 18px; padding: 22px 24px; border-radius: 18px; background: var(--surface); border: 1px solid var(--line); }
  /* numbered only on the first run, like the rest of Settings */
  .num { display: none; }
  :global(.page.first) .num { flex: 0 0 34px; height: 34px; border-radius: 17px; background: var(--accent-soft); color: var(--accent);
    font-family: var(--display); font-weight: 700; display: flex; align-items: center; justify-content: center; }
  :global(.page.first) .num::before { counter-increment: step; content: counter(step); }
  .body { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 12px; }
  h2 { margin: 4px 0 0; font-size: 20px; }
  h3 { margin: 10px 0 0; font-size: 16px; }
  .tip { margin: 0; color: var(--text-2); font-size: 14px; line-height: 1.5; }
  .how { margin: 0; padding-left: 18px; color: var(--text-2); font-size: 13px; line-height: 1.7; }
  .row { display: flex; gap: 10px; }
  .primary { min-height: 42px; padding: 0 18px; border-radius: 11px; border: 0; background: var(--accent); color: var(--surface-2); font-weight: 700; font-size: 14px; }
  .primary:disabled { opacity: 0.55; }
  .ghost { min-height: 38px; padding: 0 14px; border-radius: 11px; border: 1px solid var(--line-2); background: none; color: var(--text-2); font-weight: 600; font-size: 13px; }
  .prog { height: 8px; border-radius: 4px; background: var(--line); overflow: hidden; }
  .prog div { height: 100%; background: var(--accent); transition: width 0.4s; }
  .small { margin: 0; font-size: 13px; color: var(--muted); line-height: 1.5; }
  .ok { margin: 0; color: var(--ok); font-size: 14px; }
  .warn { margin: 0; color: var(--accent); font-size: 14px; }
  .link { background: none; border: 0; padding: 0; color: var(--text); text-decoration: underline; font: inherit; cursor: pointer; min-height: 0; }
  .sink { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; padding: 12px 14px; border-radius: 12px; background: var(--surface-2); border: 1px solid var(--line); }
  .dn { flex: 1; min-width: 160px; display: flex; flex-direction: column; }
  .dn span { font-size: 12px; color: var(--muted); }
  .live { display: inline-flex; align-items: center; gap: 8px; font-size: 13px; font-weight: 600; cursor: pointer; }
  .live input { appearance: none; flex: none; width: 38px; height: 22px; padding: 0; border: 0; border-radius: 11px; background: var(--track); position: relative; cursor: pointer; margin: 0; }
  .live input::after { content: ''; position: absolute; top: 3px; left: 3px; width: 16px; height: 16px; border-radius: 8px; background: #cdd; transition: transform 0.15s; }
  .live input:checked { background: var(--ok); }
  .live input:checked::after { transform: translateX(16px); background: #fff; }
  @media (max-width: 640px) { .step { padding: 18px 16px; gap: 12px; } }
</style>
