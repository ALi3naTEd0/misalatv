<script lang="ts">
  import { api, type ListItem, type Result } from './api'
  import PosterCard from './PosterCard.svelte'
  import Queue from './Queue.svelte'
  import { loadQueue, queue } from './queue.svelte'
  import { asResult, toast } from './store.svelte'

  type Tab = 'all' | 'now' | 'new' | 'elsewhere'
  const FRESH = 14 * 24 * 3600 * 1000
  const NAMES: Record<string, string> = { misalatv: 'misala.tv', trakt: 'Trakt', simkl: 'Simkl', plex: 'Plex' }

  let items = $state<ListItem[]>()
  let error = $state('')
  let tab = $state<Tab>('now')
  let next = $state(queue.show) // the queue, not the list
  queue.show = false
  loadQueue()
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
  const labels: [Tab, string][] = [['now', 'You can watch now'], ['new', 'Just arrived'], ['elsewhere', 'Not on your services'], ['all', 'Everything']]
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

<div class="page">
  <h1>Your list</h1>
  <p class="lead">What you want to watch: kept here, plus your {sources.filter(s => s !== 'misalatv').map(s => NAMES[s] ?? s).join(', ') || 'Trakt, Simkl and Plex'} lists. What you watch leaves it.</p>

  <div class="bar">
    <div class="tabs" role="group" aria-label="Show">
      <button aria-pressed={next} class:on={next} onclick={() => (next = true)}>Queue <span>{queue.loaded ? queue.items.length : ''}</span></button>
      {#each labels as [t, label] (t)}
        {#if t !== 'new' || t === tab || counts[t]}<button aria-pressed={!next && tab === t} class:on={!next && tab === t} onclick={() => { tab = t; next = false }}>{label} <span>{items ? counts[t] : ''}</span></button>{/if}
      {/each}
    </div>
    <div class="adder">
      <input type="search" bind:value={q} placeholder="Add a movie or show" aria-label="Add a movie or show" />
      {#if results.length}
        <div class="pop">
          {#each results as r (r.kind + r.tmdb)}
            {@const k = r.kind === 'tv' ? 'show' : 'movie'}
            <button disabled={onList(k, r.tmdb)} onclick={() => add(r)}>
              {#if r.poster}<img src={r.poster} alt="" />{:else}<span class="ph"></span>{/if}
              <span>{r.title}<small>{k === 'show' ? 'Series' : 'Movie'}{r.year ? ` · ${r.year}` : ''}{onList(k, r.tmdb) ? ' · on your list' : ''}</small></span>
            </button>
          {/each}
        </div>
      {/if}
    </div>
  </div>
  {#if next}<Queue />{:else}
  <div class="refine">
    <select bind:value={kind} aria-label="Kind"><option value="">Movies and series</option><option value="movie">Movies</option><option value="show">Series</option></select>
    {#if sources.length > 1}
      <select value={from} onchange={(e) => (source = e.currentTarget.value)} aria-label="Saved on">
        <option value="">Every list</option>{#each sources as s (s)}<option value={s}>{NAMES[s] ?? s} ({srcCount(s)})</option>{/each}
      </select>
    {/if}
    <input type="search" bind:value={filter} placeholder="Find on your list" aria-label="Find on your list" />
  </div>

  {#if error}<p class="lead">Could not load your list: {error}</p>
  {:else if !items}<p class="lead">Loading your list… the first time each day takes a moment, while it checks where everything streams.</p>
  {:else if !shown.length}<p class="lead">{items.length ? 'Nothing here.' : 'Your list is empty: add a movie or show above.'}</p>{/if}
  <div class="wall">
    {#each shown as it (it.kind + it.tmdb)}
      <PosterCard t={asResult(it)} line={whereText(it)} note={isNew(it) ? `New on ${it.new_on}, ${ago(it.arrived!)}` : ''}
        hint={`${it.title}${it.year ? ` (${it.year})` : ''}\n${whereText(it)}\nOn your ${it.from.map(f => NAMES[f] ?? f).join(', ')} list${it.overview ? `\n\n${it.overview}` : ''}`}>
        {#if it.from.includes('misalatv')}<button type="button" aria-label="Take {it.title} off your list" title="Take off your list" onclick={() => remove(it)}>×</button>{/if}
      </PosterCard>
    {/each}
  </div>
  {/if}
</div>

<style>
  .bar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px 40px; margin-top: 26px; }
  .refine { display: flex; flex-wrap: wrap; gap: 10px; margin: 16px 0 34px; }
  .adder { position: relative; }
  .pop { width: min(380px, calc(100vw - 40px)); }
  .pop button { gap: 14px; padding: 8px 10px; }
  .pop img, .ph { width: 38px; aspect-ratio: 2 / 3; border-radius: 4px; object-fit: cover; background: var(--track); }
  .pop small { display: block; color: var(--muted); font-size: 13px; }
  .lead + .wall { margin-top: 34px; }
  @media (max-width: 760px) { .adder, .adder input { width: 100%; } .refine > * { flex: 1 1 130px; min-width: 0; } .pop { left: 0; right: auto; } }
</style>
