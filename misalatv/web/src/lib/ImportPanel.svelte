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
      toast(on ? `Ratings you give here also go to ${sinkName(k)}` : `Ratings stay in misala.tv`)
    } catch (e) { toast((e as Error).message) }
  }
  const job = $derived(st?.job)
  const pct = $derived(job && job.titles ? Math.round((job.done / job.titles) * 100) : 0)
  const parts = (c: { movies: number; shows: number; episodes: number; ratings: number }) =>
    [c.movies && `${c.movies} films`, c.shows && `${c.shows} shows${c.episodes ? ` (${c.episodes} episodes)` : ''}`, c.ratings && `${c.ratings} ratings`].filter(Boolean).join(' · ')

  let { open = false }: { open?: boolean } = $props()
</script>

<details class="step" {@attach (d) => { d.open = open }}>
  <summary><h2>Bring your history</h2></summary>
  <div class="body">
    <p class="tip">What you logged in Letterboxd, IMDb, TV Time or a spreadsheet. It stays in misala.tv: For you learns your taste from it and leaves out what you've seen.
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
        <div class="dn"><b>{sinkName(k)}</b><span>{rt?.send.includes(k) ? 'Ratings you give here go there too' : 'Ratings stay in misala.tv'}</span></div>
        <label class="live">
          <input type="checkbox" role="switch" checked={rt?.send.includes(k)} onchange={(e) => setSend(k, e.currentTarget.checked)} />
          <span>Send ratings</span>
        </label>
      </div>
    {/each}
  </div>
</details>

<style>
  h3 { margin: 14px 0 0; font-size: 16px; }
  .how { margin: 0; padding-left: 18px; color: var(--text-2); font-size: 14px; line-height: 1.7; }
  .prog { height: 3px; border-radius: 3px; background: var(--track); overflow: hidden; }
  .prog div { height: 100%; background: var(--text); transition: width 0.4s; }
  .small { margin: 0; font-size: 13px; color: var(--muted); }
  .link { padding: 0; border: 0; background: none; color: var(--text); text-decoration: underline; font: inherit; }
</style>
