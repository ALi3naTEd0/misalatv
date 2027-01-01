<script lang="ts">
  import { untrack } from 'svelte'
  import Stars from './Stars.svelte'
  import { api, type Result, type Place, type WhereTo, type WhereRow } from './api'
  import { app, toast } from './store.svelte'
  import PosterCard from './PosterCard.svelte'
  import MoreInfo from './MoreInfo.svelte'
  import Still from './Still.svelte'
  import { country, dequeue, enqueue, loadQueue, placeText, queue, queued } from './queue.svelte'

  // Where a title streams, in every country at once: with a VPN, any
  // country's catalog of a service you have is yours to watch.
  let q = $state('')
  let box: HTMLInputElement | undefined = $state()
  // ready to type as soon as the page opens, unless it opens on a title
  $effect(() => { if (box && !untrack(() => app.lookup ?? picked)) requestAnimationFrame(() => box?.focus({ preventScroll: true })) })
  let results = $state<Result[]>([])
  let searching = $state(false)
  let searchError = $state('')
  let picked = $state<Result>()
  let where = $state<WhereTo>()
  let details = $state(false)
  let error = $state('')
  let open = $state<Record<string, boolean>>({})
  let seq = 0
  let timer: ReturnType<typeof setTimeout>

  // a service and a country picked below, to queue the title there
  let choice = $state<Place & { provider: number }>()
  if (!queue.loaded) loadQueue()
  const inQueue = $derived(picked && queued(picked))
  const chosen = (r: WhereRow, how: string, c: string) => choice?.provider === r.provider && choice.how === how && choice.country === c
  function choose(r: WhereRow, how: 'stream' | 'free' | 'buy', c: string) {
    choice = chosen(r, how, c) ? undefined
      : { provider: r.provider, service: r.name, country: c, how, vpn: c !== where?.region, link: where?.links?.[c] }
  }
  const flag = (c: string) => /^[A-Z]{2}$/.test(c) ? String.fromCodePoint(...[...c].map(ch => 0x1f1a5 + ch.charCodeAt(0))) : ''
  const kindOf = (r: Result) => (r.kind === 'tv' ? 'show' : 'movie')
  const SHOWN = 14
  const NAMED = 6 // up to these, countries go by name: few know GG is Guernsey

  async function search(text: string) {
    const my = ++seq
    if (text.trim().length < 2) { results = []; searching = false; return }
    searching = true
    try {
      const r = await api.search(text.trim())
      if (my === seq) { results = r.slice(0, 12); searchError = '' }
    } catch (e) { if (my === seq) { results = []; searchError = (e as Error).message } }
    if (my === seq) searching = false
  }
  $effect(() => { const text = q; clearTimeout(timer); timer = setTimeout(() => search(text), 300) })

  let picks = 0
  async function pick(r: Result) {
    const my = ++picks // an answer for the one picked before is not shown
    picked = r; where = undefined; error = ''; open = {}; choice = undefined
    try {
      const w = await api.where(kindOf(r), r.tmdb)
      if (my === picks) where = w
    } catch (e) { if (my === picks) error = (e as Error).message }
  }
  // a title picked in the search, a shelf or your list
  $effect(() => {
    const r = app.lookup
    if (r) untrack(() => { app.lookup = undefined; q = ''; results = []; pick(r) })
  })
  async function add() {
    if (!picked) return
    try { await api.addToList(kindOf(picked), picked.tmdb); toast(`On your list: ${picked.title}`) } catch (e) { toast(`Not added: ${(e as Error).message}`) }
  }

  const watchable = $derived((where?.rows ?? []).filter(r => r.stream?.length || r.free?.length))
  const buyOnly = $derived((where?.rows ?? []).filter(r => !r.stream?.length && !r.free?.length))
  // a country no VPN has servers in (Guernsey) is not yours to watch
  const reached = (r: WhereRow) => !!where?.vpn && [...(r.stream ?? []), ...(r.free ?? [])].some(c => !where?.no_vpn?.includes(c))
  const here = (r: WhereRow) => !!where?.region && [...(r.stream ?? []), ...(r.free ?? [])].includes(where.region)
</script>

{#snippet chips(row: WhereRow, how: 'stream' | 'free' | 'buy', label: string)}
  {@const list = row[how] ?? []}
  {#if list.length}
    {@const key = `${row.provider}:${how}`}
    {@const sorted = [...list].sort((a, b) => (a === where?.region ? -1 : b === where?.region ? 1 : a === 'US' ? -1 : b === 'US' ? 1 : 0))}
    <div class="how">
      <span class="lbl">{label} <small>{list.length}</small></span>
      <span class="chips">
        {#each open[key] ? sorted : sorted.slice(0, SHOWN) as c (c)}
          <button class="chip" class:mine={c === where?.region} class:on={chosen(row, how, c)} aria-pressed={chosen(row, how, c)} onclick={() => choose(row, how, c)} title={country(c)}>{flag(c)} {list.length <= NAMED ? country(c) : c}</button>
        {/each}
        {#if list.length > SHOWN && !open[key]}
          <button class="chip more" onclick={() => (open[key] = true)}>+{list.length - SHOWN} more</button>
        {/if}
      </span>
    </div>
  {/if}
{/snippet}

{#snippet row(r: WhereRow)}
  <div class="row" class:yours={r.yours}>
    <div class="who">
      {#if r.logo}<img src={r.logo} alt="" />{:else}<span class="ph"></span>{/if}
      <div>
        <div class="name">{r.name}</div>
        {#if r.yours}<span class="tag" class:far={!here(r) && !reached(r)}>{here(r) ? 'You have it' : reached(r) ? 'You have it · with a VPN' : where?.vpn ? 'Yours, but no VPN goes there' : `Yours, but not in ${where?.region ?? 'your country'}`}</span>{/if}
      </div>
    </div>
    <div class="hows">
      {@render chips(r, 'stream', 'Subscription')}
      {@render chips(r, 'free', 'Free')}
      {@render chips(r, 'buy', 'Rent or buy')}
      {#if choice?.provider === r.provider}
        <div class="pick">
          <span>{placeText(choice)}{choice.vpn ? '' : `, ${country(choice.country!)}`}</span>
          <button class="primary" onclick={() => { if (picked) enqueue(picked, choice); choice = undefined }}>{inQueue ? 'Watch it here' : 'Add to queue'}</button>
          {#if choice.link}<a href={choice.link} target="_blank" rel="noopener">Open its page</a>{/if}
        </div>
      {/if}
    </div>
  </div>
{/snippet}

<div class="page">
  {#if picked}
    <div class="head" class:opened={details}>
      <div class="pic"><Still kind={kindOf(picked)} tmdb={picked.tmdb} poster={picked.poster} title={picked.title} size="w1280" fill /></div>
      <MoreInfo kind={kindOf(picked)} tmdb={picked.tmdb} title={picked.title} bind:open={details}>
      <h1>{picked.title}</h1>
      <div class="orig">{picked.kind === 'tv' ? 'Series' : 'Movie'}{picked.year ? ` · ${picked.year}` : ''}{picked.original_title && picked.original_title !== picked.title ? ` · ${picked.original_title}` : ''}</div>
      {#if picked.overview}<p class="ov">{picked.overview}</p>{/if}
      </MoreInfo>
      <div class="acts">{#if inQueue}<button class="ghost" onclick={() => picked && dequeue(picked)}>Take out of your queue</button>{:else}<button class="primary" onclick={() => picked && enqueue(picked)}>Add to queue</button>{/if}
        <button class="ghost" onclick={add}>Add to your list</button>
        <a class="ghost" href="https://www.themoviedb.org/{picked.kind}/{picked.tmdb}" target="_blank" rel="noopener noreferrer">TMDB</a>
        <Stars kind={kindOf(picked)} tmdb={picked.tmdb} title={picked.title} year={picked.year} size={22} /></div>
      <p class="tip">{#if inQueue}In your queue: {placeText(inQueue.place)}. Pick another country below to change it.{:else}Or pick the country below where you will watch it.{/if}</p>
    </div>
    <section class="detail" aria-label="Where to watch it">
      {#if error}
        <p class="empty">Could not look it up: {error}</p>
      {:else if !where}
        <p class="empty">Looking it up…</p>
      {:else if !where.rows.length}
        <p class="empty">No service lists it anywhere yet.</p>
      {:else}
        {#if watchable.length}
          <h3>To stream</h3>
          {#each watchable as r (r.provider)}{@render row(r)}{/each}
        {:else}
          <p class="empty">It streams nowhere: only to rent or buy.</p>
        {/if}
        {#if buyOnly.length}
          <h3>Only to rent or buy</h3>
          {#each buyOnly as r (r.provider)}{@render row(r)}{/each}
        {/if}
      {/if}
    </section>
  {:else}
    <h1>Where to watch</h1>
    <p class="lead">Every country at once: if it streams elsewhere, a VPN gets you there. Data from TMDB and JustWatch.</p>
  {/if}

  <div class="find">
    <input type="search" bind:this={box} bind:value={q} placeholder={picked ? 'Look up another title' : 'A movie or show, an IMDb id or a TMDB link'} aria-label="Search a movie or show" />
    {#if searching}<span>Searching…</span>{/if}
  </div>
  {#if results.length}
    <div class="wall">
      {#each results as r (r.kind + r.tmdb)}<PosterCard t={r} line={`${r.kind === 'tv' ? 'Series' : 'Movie'}${r.year ? ` · ${r.year}` : ''}`} />{/each}
    </div>
  {:else if searchError && /tmdb key/i.test(searchError)}
    <p class="empty">Searching needs a TMDB key: add one in <a href="#/setup">Settings</a> (it is free).</p>
  {:else if searchError && q.trim().length >= 2}
    <p class="empty">Could not search: {searchError}</p>
  {:else if q.trim().length >= 2 && !searching}
    <p class="empty">Nothing found.</p>
  {/if}
</div>

<style>
  .head { position: relative; isolation: isolate; margin: 0 calc(-1 * var(--side)); padding: 190px var(--side) 30px; margin-top: -56px; }
  .pic { position: absolute; inset: 0 0 1px; z-index: -1; }
  /* turned over to its details, the picture steps back */
  .pic::before { content: ''; position: absolute; inset: 0; z-index: 1; background: rgba(10, 10, 11, 0.7); opacity: 0; transition: opacity 0.45s; }
  .opened .pic::before { opacity: 1; }
  .pic::after { content: ''; position: absolute; inset: -2px; background: linear-gradient(0deg, var(--bg) 2%, rgba(10, 10, 11, 0.62) 60%, rgba(10, 10, 11, 0.55)), linear-gradient(90deg, rgba(10, 10, 11, 0.8), rgba(10, 10, 11, 0.2) 70%); }
  .head h1 { margin: 0; max-width: 18ch; font-size: clamp(34px, 4.4vw, 56px); text-wrap: balance; }
  .orig { margin-top: 12px; color: var(--text-2); }
  .ov { max-width: 68ch; margin: 14px 0 0; font-size: 16px; }
  .acts { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; margin-top: 26px; }
  .acts > :global(.stars) { margin-left: 8px; }
  .tip { margin: 14px 0 0; color: var(--text-2); font-size: 14px; }
  .chip.on { color: var(--text); font-weight: 600; text-decoration: underline; text-underline-offset: 5px; }
  .pick { display: flex; flex-wrap: wrap; align-items: center; gap: 10px 18px; margin-top: 6px; }
  .pick a { color: var(--text-2); font-size: 14px; }
  .page > h1 { margin-top: var(--head); }
  .empty { color: var(--text-2); }
  h3 { margin: 40px 0 10px; font-size: 20px; }
  .detail h3:first-child { margin-top: 24px; }
  .row { display: grid; grid-template-columns: 260px minmax(0, 1fr); gap: 24px; padding: 18px 0; border-top: 1px solid var(--line); }
  .who { display: flex; align-items: center; gap: 16px; min-width: 0; }
  .who img, .who .ph { width: 44px; height: 44px; border-radius: 10px; flex: none; background: var(--track); filter: grayscale(1); }
  .yours .who img { filter: none; }
  .name { font-weight: 600; }
  .tag { display: flex; align-items: center; gap: 8px; color: var(--text-2); font-size: 13px; }
  .tag::before { content: ''; width: 7px; height: 7px; border-radius: 50%; background: var(--ok); }
  .tag.far::before { background: #6b6a6e; }
  .hows { display: grid; align-content: center; gap: 10px; min-width: 0; }
  .how { display: flex; gap: 14px; align-items: baseline; }
  .lbl { flex: none; width: 124px; font-size: 14px; color: var(--muted); }
  .lbl small { opacity: 0.7; }
  .chips { display: flex; flex-wrap: wrap; gap: 4px 14px; }
  .chip { padding: 2px 0; border: 0; background: none; color: var(--text-2); font-size: 14px; text-decoration: none; }
  .chip:hover { color: var(--text); text-decoration: underline; }
  .chip.mine { color: var(--text); font-weight: 600; }
  .find { display: flex; align-items: center; gap: 16px; margin: 40px 0 30px; color: var(--muted); }
  .find input { width: min(520px, 100%); min-height: 50px; font-size: 16px; }
  @media (max-width: 760px) {
    .head { margin-top: -28px; padding-top: 240px; }
    .pic { bottom: 38%; }
    .pic::after { background: linear-gradient(0deg, var(--bg) 0, transparent 55%, rgba(10, 10, 11, 0.6)); }
    .row { grid-template-columns: minmax(0, 1fr); gap: 14px; }
    .how { flex-direction: column; gap: 2px; }
  }
</style>
