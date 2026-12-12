<script lang="ts">
  import { api, type ListItem, type Result } from './api'
  import Logo from './Logo.svelte'
  import { toast } from './store.svelte'

  type Tab = 'all' | 'now' | 'new' | 'elsewhere'
  const FRESH = 14 * 24 * 3600 * 1000
  const NAMES: Record<string, string> = { misalatv: 'MiSalaTV', trakt: 'Trakt', simkl: 'Simkl', plex: 'Plex' }

  let items = $state<ListItem[]>()
  let error = $state('')
  let tab = $state<Tab>('all')
  let source = $state('')
  let kind = $state<'' | 'movie' | 'show'>('')
  let filter = $state('')

  // add a title by searching TMDB
  let q = $state('')
  let results = $state<Result[]>([])
  let seq = 0
  let timer: ReturnType<typeof setTimeout>

  const load = (fresh = false) => (fresh ? api.watchlistFresh() : api.watchlist())
    .then(l => { items = l; error = '' }).catch(e => (error = (e as Error).message))
  load()

  const watchable = (it: ListItem) => it.services.length > 0 || !!it.plex || !!it.vpn?.length
  function whereText(it: ListItem) {
    const parts = it.services.map(s => s.name)
    if (it.plex) parts.push('Your Plex')
    for (const v of it.vpn ?? []) parts.push(`${v.name} with a VPN (${v.countries.slice(0, 2).join(', ')}${v.countries.length > 2 ? '…' : ''})`)
    return parts.join(', ') || 'Not on your services'
  }
  const isNew = (it: ListItem) => !!it.arrived && Date.now() - Date.parse(it.arrived) <= FRESH
  const groups: Record<Tab, (it: ListItem) => boolean> = {
    all: () => true,
    now: watchable,
    new: isNew,
    elsewhere: it => !watchable(it),
  }
  const labels: [Tab, string][] = [['all', 'All'], ['now', 'You can watch'], ['new', 'Just arrived'], ['elsewhere', 'Not on them yet']]
  const sources = $derived([...new Set((items ?? []).flatMap(it => it.from))])
  const counts = $derived(Object.fromEntries(labels.map(([t]) => [t, (items ?? []).filter(groups[t]).length])) as Record<Tab, number>)
  // a list that emptied (its last title watched) no longer filters: its chip is gone
  const from = $derived(sources.includes(source) ? source : '')
  const srcCount = (s: string) => (items ?? []).filter(it => it.from.includes(s)).length
  const shown = $derived((items ?? []).filter(it => groups[tab](it) && (!from || it.from.includes(from)) && (!kind || it.kind === kind) &&
    (!filter || it.title.toLowerCase().includes(filter.toLowerCase()))))
  const onList = (kind: string, tmdb: number) => (items ?? []).some(it => it.kind === kind && it.tmdb === tmdb)

  function ago(iso: string) {
    const d = Math.floor((Date.now() - Date.parse(iso)) / 86400000)
    return d <= 0 ? 'today' : d === 1 ? 'yesterday' : `${d} days ago`
  }
  const link = (it: { kind: string; tmdb: number }) => `https://www.themoviedb.org/${it.kind === 'show' ? 'tv' : 'movie'}/${it.tmdb}`

  async function search(text: string) {
    const my = ++seq
    if (text.trim().length < 2) { results = []; return }
    try {
      const r = await api.search(text.trim())
      if (my === seq) results = r.slice(0, 6)
    } catch { if (my === seq) results = [] }
  }
  $effect(() => { const text = q; clearTimeout(timer); timer = setTimeout(() => search(text), 300) })

  async function add(r: Result) {
    const kind = r.kind === 'tv' ? 'show' : 'movie'
    q = ''; results = []
    try {
      await api.addToList(kind, r.tmdb)
      toast(`On your list: ${r.title}`)
      await load()
    } catch (e) { toast(`Not added: ${(e as Error).message}`) }
  }
  async function remove(it: ListItem) {
    items = (items ?? []).flatMap(x => x.kind === it.kind && x.tmdb === it.tmdb
      ? (x.from.length > 1 ? [{ ...x, from: x.from.filter(f => f !== 'misalatv') }] : []) : [x])
    try { await api.removeFromList(it.kind, it.tmdb) } catch (e) { toast(`Not removed: ${(e as Error).message}`) }
  }
</script>

{#snippet mark(s: string, size: number)}
  {#if s === 'misalatv'}<img class="own" src="favicon.svg" alt="MiSalaTV" width={size} height={size} />
  {:else}<Logo slug={s} {size} fallback={NAMES[s] ?? s} />{/if}
{/snippet}

<div class="page">
  <header>
    <div>
      <h1>Your list</h1>
      <div class="sub">What you want to watch: kept here, plus your {sources.filter(s => s !== 'misalatv').map(s => NAMES[s] ?? s).join(', ') || 'Trakt, Simkl and Plex'} lists. What you watch leaves it.</div>
    </div>
    <div class="adder">
      <label class="search">
        <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><path d="M12 5v14M5 12h14"/></svg>
        <input bind:value={q} placeholder="Add a movie or show…" aria-label="Add a movie or show" />
      </label>
      {#if results.length}
        <div class="results" role="listbox">
          {#each results as r (r.kind + r.tmdb)}
            {@const kind = r.kind === 'tv' ? 'show' : 'movie'}
            <button role="option" aria-selected="false" disabled={onList(kind, r.tmdb)} onclick={() => add(r)}>
              {#if r.poster}<img src={r.poster} alt="" />{:else}<span class="ph"></span>{/if}
              <span class="rt">{r.title}{r.year ? ` (${r.year})` : ''}<small>{kind === 'show' ? 'Series' : 'Movie'}{onList(kind, r.tmdb) ? ' · on your list' : ''}</small></span>
            </button>
          {/each}
        </div>
      {/if}
    </div>
  </header>

  <div class="tabs" role="group" aria-label="Show">
    {#each labels as [t, label] (t)}
      <button aria-pressed={tab === t} class:on={tab === t} onclick={() => (tab = t)}>{label} <span>{counts[t]}</span></button>
    {/each}
    <span class="grow"></span>
    <label class="search small">
      <svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="11" cy="11" r="7"/><path d="M21 21l-4.3-4.3"/></svg>
      <input bind:value={filter} placeholder="Find on your list…" aria-label="Find on your list" />
    </label>
  </div>

  <div class="refine">
    {#if sources.length > 1}
      <div class="seg" role="group" aria-label="Saved on">
        <button aria-pressed={!from} class:on={!from} onclick={() => (source = '')}>Every list</button>
        {#each sources as s (s)}
          <button aria-pressed={source === s} class:on={source === s} onclick={() => (source = source === s ? '' : s)}>
            {@render mark(s, 18)}{NAMES[s] ?? s} <span>{srcCount(s)}</span>
          </button>
        {/each}
      </div>
    {/if}
    <div class="seg" role="group" aria-label="Kind">
      {#each [['', 'All'], ['movie', 'Movies'], ['show', 'Series']] as [k, label] (k)}
        <button aria-pressed={kind === k} class:on={kind === k} onclick={() => (kind = k as typeof kind)}>{label}</button>
      {/each}
    </div>
  </div>

  {#if error}
    <p class="empty">Could not load your list: {error}</p>
  {:else if !items}
    <p class="empty">Reading your lists… the first time takes a minute or two (every title is looked up on TMDB).</p>
  {:else if !shown.length}
    <p class="empty">{items.length ? 'Nothing here.' : 'Your list is empty: add a title above, or + on a For you suggestion.'}</p>
  {:else}
    <div class="grid">
      {#each shown as it (it.kind + it.tmdb)}
        <article class:dim={!watchable(it)}>
          <a class="poster" href={link(it)} target="_blank" rel="noopener" title={it.overview}>
            {#if it.poster}<img src={it.poster} alt="" loading="lazy" />{:else}<span class="pt">{it.title}</span>{/if}
            <span class="logos">
              {#each it.services as s (s.key)}<Logo slug={s.key} size={24} fallback={s.name} />{/each}
              {#if it.plex}<Logo slug="plex" size={24} fallback="Plex" />{/if}
              {#each it.vpn ?? [] as v (v.key)}<span class="vpn" title="{v.name} with a VPN: {v.countries.join(', ')}"><Logo slug={v.key} size={24} fallback={v.name} /><b>VPN</b></span>{/each}
            </span>
            {#if isNew(it)}<span class="new">New on {it.new_on}</span>{/if}
          </a>
          {#if it.from.includes('misalatv')}
            <button class="x" type="button" aria-label="Take {it.title} off your list" title="Take off your list" onclick={() => remove(it)}>×</button>
          {/if}
          <div class="t">{it.title}{it.year ? ` (${it.year})` : ''}</div>
          <div class="where">{whereText(it)}{isNew(it) ? ` · since ${ago(it.arrived!)}` : ''}</div>
          <div class="from" title="Saved on {it.from.map(f => NAMES[f] ?? f).join(', ')}">
            <span>{it.kind === 'show' ? 'Series' : 'Movie'}</span>
            <span class="marks">{#each it.from as f (f)}{@render mark(f, 14)}{/each}</span>
          </div>
        </article>
      {/each}
    </div>
  {/if}
</div>

<style>
  .page { padding: 32px 40px 56px; max-width: 1200px; width: 100%; margin: 0 auto; box-sizing: border-box; display: flex; flex-direction: column; gap: 20px; }
  header { display: flex; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: 16px; }
  h1 { margin: 0; font-size: 34px; }
  .sub { margin-top: 6px; font-size: 14px; color: var(--muted); max-width: 560px; }
  .adder { position: relative; flex: 0 1 340px; }
  .search { display: flex; align-items: center; gap: 10px; min-height: 44px; padding: 0 14px; border-radius: 12px; background: var(--panel);
    border: 1px solid var(--line-2); color: var(--muted); }
  .search.small { flex: 0 1 240px; min-height: 40px; }
  .search input { flex: 1; min-width: 0; background: none; border: 0; outline: none; color: var(--text); font: inherit; font-size: 14px; }
  .results { position: absolute; z-index: 10; top: calc(100% + 6px); left: 0; right: 0; background: var(--panel); border: 1px solid var(--line-2);
    border-radius: 12px; padding: 6px; box-shadow: 0 16px 40px rgba(0, 0, 0, 0.5); }
  .results button { display: flex; align-items: center; gap: 10px; width: 100%; padding: 6px; border: 0; border-radius: 8px; background: none;
    color: var(--text); font: inherit; text-align: left; cursor: pointer; }
  .results button:hover:not(:disabled) { background: rgba(255, 255, 255, 0.06); }
  .results button:disabled { opacity: 0.5; cursor: default; }
  .results img, .results .ph { width: 32px; height: 48px; border-radius: 4px; object-fit: cover; background: var(--track); flex: none; }
  .rt { display: flex; flex-direction: column; font-size: 14px; font-weight: 600; }
  .rt small { font-weight: 400; color: var(--muted); font-size: 12px; }
  .tabs { display: flex; flex-wrap: wrap; gap: 10px; align-items: center; }
  .tabs button { min-height: 40px; padding: 0 16px; border-radius: 999px; border: 1px solid var(--line-2); background: transparent;
    color: var(--text-2); font: inherit; font-size: 14px; cursor: pointer; }
  .tabs button span { opacity: 0.65; }
  .tabs button.on { background: var(--text); color: var(--surface-2); border-color: var(--text); }
  .grow { flex: 1; }
  select { min-height: 40px; padding: 0 12px; border-radius: 12px; border: 1px solid var(--line-2); background: var(--panel); color: var(--text); font: inherit; font-size: 14px; }
  .empty { color: var(--muted); }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(150px, 1fr)); gap: 18px; }
  article { position: relative; min-width: 0; }
  article.dim .poster { opacity: 0.55; }
  .poster { position: relative; aspect-ratio: 2 / 3; border-radius: 12px; overflow: hidden; background: var(--track); color: inherit; text-decoration: none;
    box-shadow: 0 12px 30px rgba(0, 0, 0, 0.4), 0 0 0 1px rgba(255, 255, 255, 0.05); display: flex; align-items: flex-end; padding: 10px; }
  .poster img { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
  .pt { font-family: var(--display); font-weight: 700; font-size: 16px; position: relative; }
  .logos { position: absolute; top: 8px; left: 8px; display: flex; gap: 5px; filter: drop-shadow(0 3px 8px rgba(0, 0, 0, 0.5)); }
  .vpn { position: relative; display: flex; }
  .vpn b { position: absolute; right: -4px; bottom: -5px; padding: 0 3px; border-radius: 4px; background: #e8eaf0; color: var(--surface-2);
    font-size: 8px; line-height: 12px; font-weight: 800; }
  .new { position: absolute; left: 8px; bottom: 8px; padding: 3px 8px; border-radius: 999px; background: #2fbf71; color: #06130b;
    font-size: 11px; font-weight: 700; }
  .x { position: absolute; top: 6px; right: 6px; width: 26px; height: 26px; border-radius: 50%; border: 0; cursor: pointer;
    background: rgba(0, 0, 0, 0.55); color: #fff; font-size: 17px; line-height: 1; opacity: 0; transition: opacity 0.15s; }
  article:hover .x, .x:focus-visible { opacity: 1; }
  @media (hover: none) { .x { opacity: 0.8; } }
  .t { margin-top: 8px; font-weight: 600; font-size: 14px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .where { font-size: 12px; color: var(--text-2); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .from { display: flex; align-items: center; justify-content: space-between; gap: 6px; margin-top: 3px; font-size: 12px; color: var(--muted); }
  .marks { display: flex; gap: 3px; }
  .own { border-radius: 4px; flex: none; }
  .refine { display: flex; flex-wrap: wrap; gap: 10px; align-items: center; margin-top: -8px; }
  .seg { display: inline-flex; flex-wrap: wrap; gap: 2px; padding: 3px; border-radius: 12px; background: var(--panel); border: 1px solid var(--line-2); }
  .seg button { display: inline-flex; align-items: center; gap: 7px; min-height: 32px; padding: 0 12px; border: 0; border-radius: 9px;
    background: none; color: var(--text-2); font: inherit; font-size: 13px; cursor: pointer; }
  .seg button span { opacity: 0.6; }
  .seg button:hover:not(.on) { background: rgba(255, 255, 255, 0.05); }
  .seg button.on { background: var(--line-2); color: var(--text); }
  @media (max-width: 760px) { .page { padding: 20px 16px 40px; } .adder { flex-basis: 100%; } }
</style>
