<script lang="ts">
  import Stars from './Stars.svelte'
  import { api, type Result, type WhereTo, type WhereRow } from './api'
  import { toast } from './store.svelte'

  // Where a title streams, in every country at once: with a VPN, any
  // country's catalog of a service you have is yours to watch.
  let q = $state('')
  let box: HTMLInputElement | undefined = $state()
  // ready to type as soon as the page opens, without a click
  $effect(() => { if (box) requestAnimationFrame(() => box?.focus({ preventScroll: true })) })
  let results = $state<Result[]>([])
  let searching = $state(false)
  let searchError = $state('')
  let picked = $state<Result>()
  let where = $state<WhereTo>()
  let error = $state('')
  let open = $state<Record<string, boolean>>({})
  let seq = 0
  let timer: ReturnType<typeof setTimeout>

  const names = new Intl.DisplayNames(['en'], { type: 'region' })
  const country = (c: string) => { try { return names.of(c) ?? c } catch { return c } }
  const flag = (c: string) => /^[A-Z]{2}$/.test(c) ? String.fromCodePoint(...[...c].map(ch => 0x1f1a5 + ch.charCodeAt(0))) : ''
  const kindOf = (r: Result) => (r.kind === 'tv' ? 'show' : 'movie')
  const SHOWN = 14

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

  async function pick(r: Result) {
    picked = r; where = undefined; error = ''; open = {}
    try { where = await api.where(kindOf(r), r.tmdb) } catch (e) { error = (e as Error).message }
  }
  async function add() {
    if (!picked) return
    try { await api.addToList(kindOf(picked), picked.tmdb); toast(`On your list: ${picked.title}`) } catch (e) { toast(`Not added: ${(e as Error).message}`) }
  }

  const watchable = $derived((where?.rows ?? []).filter(r => r.stream?.length || r.free?.length))
  const buyOnly = $derived((where?.rows ?? []).filter(r => !r.stream?.length && !r.free?.length))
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
          <a class="chip" class:mine={c === where?.region} href={where?.links?.[c]} target="_blank" rel="noopener" title={country(c)}>{flag(c)} {c}</a>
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
        {#if r.yours}<span class="tag" class:far={!here(r) && !where?.vpn}>{here(r) ? 'You have it' : where?.vpn ? 'You have it · with a VPN' : `Yours, but not in ${where?.region ?? 'your country'}`}</span>{/if}
      </div>
    </div>
    <div class="hows">
      {@render chips(r, 'stream', 'Subscription')}
      {@render chips(r, 'free', 'Free')}
      {@render chips(r, 'buy', 'Rent or buy')}
    </div>
  </div>
{/snippet}

<div class="page">
  <header>
    <h1>Where to watch</h1>
    <div class="sub">Every country at once{where && !where.vpn ? '' : ': if it streams elsewhere, a VPN gets you there'}. Data from TMDB and JustWatch.</div>
  </header>

  <label class="search">
    <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="11" cy="11" r="7"/><path d="M21 21l-4.3-4.3"/></svg>
    <input bind:this={box} bind:value={q} placeholder="A movie or show, an IMDb id or a TMDB link…" aria-label="Search a movie or show" />
    {#if searching}<span class="spin" aria-hidden="true"></span>{/if}
  </label>

  {#if results.length}
    <div class="results">
      {#each results as r (r.kind + r.tmdb)}
        <button class:on={picked?.tmdb === r.tmdb && picked?.kind === r.kind} onclick={() => pick(r)}>
          {#if r.poster}<img src={r.poster} alt="" loading="lazy" />{:else}<span class="ph">{r.title}</span>{/if}
          <span class="rt">{r.title}<small>{r.year ?? ''} · {r.kind === 'tv' ? 'Series' : 'Movie'}</small></span>
        </button>
      {/each}
    </div>
  {:else if searchError && /tmdb key/i.test(searchError)}
    <p class="empty">Searching needs a TMDB key: add one in <a href="#/setup">Settings</a> (it is free).</p>
  {:else if searchError && q.trim().length >= 2}
    <p class="empty">Could not search: {searchError}</p>
  {:else if q.trim().length >= 2 && !searching}
    <p class="empty">Nothing found.</p>
  {/if}

  {#if picked}
    <section class="detail">
      <div class="head">
        {#if picked.poster}<img class="poster" src={picked.poster} alt="" />{/if}
        <div>
          <h2>{picked.title}{picked.year ? ` (${picked.year})` : ''}</h2>
          {#if picked.original_title && picked.original_title !== picked.title}<div class="orig">{picked.original_title}</div>{/if}
          {#if picked.overview}<p class="ov">{picked.overview}</p>{/if}
          <div class="acts"><button class="btn" onclick={add}>+ Your list</button>
            <Stars kind={picked.kind === 'movie' ? 'movie' : 'show'} tmdb={picked.tmdb} title={picked.title} year={picked.year} size={22} /></div>
        </div>
      </div>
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
  {/if}
</div>

<style>
  .acts { display: flex; flex-wrap: wrap; align-items: center; gap: 14px; }
  .page { padding: 32px 40px 56px; max-width: 1100px; width: 100%; margin: 0 auto; box-sizing: border-box; display: flex; flex-direction: column; gap: 18px; }
  h1 { margin: 0; font-size: 38px; }
  .sub { margin-top: 6px; font-size: 15px; color: var(--muted); }
  .search { display: flex; align-items: center; gap: 12px; min-height: 60px; padding: 0 20px; border-radius: 16px; background: var(--panel);
    border: 1px solid var(--line-2); color: var(--muted); }
  .search input { flex: 1; min-width: 0; background: none; border: 0; outline: none; color: var(--text); font: inherit; font-size: 18px; }
  .spin { width: 16px; height: 16px; border-radius: 50%; border: 2px solid #3a3f4a; border-top-color: var(--text); animation: s 0.8s linear infinite; }
  @keyframes s { to { transform: rotate(360deg); } }
  .results { display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: 18px 16px; }
  .results button { display: flex; flex-direction: column; gap: 10px; padding: 0; border: 0; border-radius: 12px; background: none;
    color: var(--text); font: inherit; text-align: left; cursor: pointer; min-width: 0; }
  .results button:hover img, .results button:hover .ph { transform: translateY(-4px); box-shadow: 0 16px 30px rgba(0, 0, 0, 0.55); }
  .results button.on img, .results button.on .ph { outline: 3px solid var(--accent); outline-offset: 2px; }
  .results img, .results .ph { width: 100%; aspect-ratio: 2 / 3; border-radius: 12px; object-fit: cover; background: #1d2027; box-shadow: 0 8px 20px rgba(0, 0, 0, 0.35);
    transition: transform 0.15s, box-shadow 0.15s; }
  .results .ph { display: grid; place-items: center; padding: 12px; box-sizing: border-box; text-align: center; color: var(--muted); font-size: 14px; }
  .rt { display: flex; flex-direction: column; gap: 2px; font-size: 16px; font-weight: 600; line-height: 1.3; min-width: 0; }
  .rt small { font-weight: 400; color: var(--muted); font-size: 13px; }
  .empty { color: var(--muted); font-size: 15px; }
  .detail { display: flex; flex-direction: column; gap: 12px; margin-top: 10px; }
  .head { display: flex; gap: 26px; align-items: flex-start; }
  .head .poster { width: 170px; border-radius: 14px; flex: none; box-shadow: 0 16px 40px rgba(0, 0, 0, 0.5); }
  h2 { margin: 0; font-size: 32px; line-height: 1.15; }
  .orig { color: var(--muted); font-size: 15px; margin-top: 4px; }
  .ov { font-size: 16px; line-height: 1.6; color: var(--text-2); max-width: 720px; margin: 12px 0 16px; }
  .btn { min-height: 38px; padding: 0 14px; border-radius: 999px; border: 1px solid var(--line-2); background: transparent; color: var(--text); font: inherit; font-size: 14px; cursor: pointer; }
  .btn:hover { background: rgba(255, 255, 255, 0.06); }
  h3 { margin: 18px 0 2px; font-size: 14px; color: var(--muted); font-weight: 700; text-transform: uppercase; letter-spacing: 0.08em; }
  .row { display: grid; grid-template-columns: 250px 1fr; gap: 20px; padding: 18px 20px; border-radius: 16px; background: var(--panel); }
  .row.yours { box-shadow: inset 0 0 0 1px #2fbf71; }
  .who { display: flex; align-items: center; gap: 14px; min-width: 0; }
  .who img, .who .ph { width: 54px; height: 54px; border-radius: 12px; flex: none; background: var(--track); }
  .name { font-weight: 700; font-size: 18px; }
  .tag { display: inline-block; margin-top: 5px; padding: 3px 9px; border-radius: 999px; background: #2fbf71; color: #06130b; font-size: 12px; font-weight: 700; }
  .tag.far { background: #3a3e48; color: var(--text-2); }
  .hows { display: flex; flex-direction: column; gap: 10px; min-width: 0; justify-content: center; }
  .how { display: flex; gap: 10px; align-items: baseline; }
  .lbl { flex: none; width: 130px; font-size: 14px; color: var(--muted); }
  .lbl small { opacity: 0.7; }
  .chips { display: flex; flex-wrap: wrap; gap: 7px; }
  .chip { padding: 5px 11px; border-radius: 999px; background: #23262d; color: var(--text-2); font-size: 14px; text-decoration: none; border: 0; font-family: inherit; cursor: pointer; }
  .chip:hover { background: var(--line-2); color: var(--text); }
  .chip.mine { background: var(--text); color: var(--surface-2); font-weight: 700; }
  .chip.more { color: var(--muted); }
  @media (max-width: 760px) {
    .page { padding: 20px 16px 40px; }
    .row { grid-template-columns: 1fr; padding: 14px; }
    .results { grid-template-columns: repeat(auto-fill, minmax(110px, 1fr)); gap: 14px 12px; }
    .head .poster { width: 110px; }
    h2 { font-size: 24px; }
    .how { flex-direction: column; gap: 4px; }
  }
</style>
