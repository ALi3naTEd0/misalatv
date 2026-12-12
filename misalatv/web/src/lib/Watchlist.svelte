<script lang="ts">
  import { api, type ListItem } from './api'
  import Logo from './Logo.svelte'
  import Fold from './Fold.svelte'
  import { folded } from './fold.svelte'
  import { toast } from './store.svelte'
  let { items = $bindable() }: { items: ListItem[] } = $props()

  const FRESH = 14 * 24 * 3600 * 1000
  const isNew = (it: ListItem) => !!it.arrived && Date.now() - Date.parse(it.arrived) <= FRESH
  const watchable = $derived(items.filter(it => it.services.length > 0))
  const elsewhere = $derived(items.length - watchable.length)
  const names: Record<string, string> = { misalatv: 'MiSalaTV', trakt: 'Trakt', simkl: 'Simkl', plex: 'Plex' }
  const fromText = (it: ListItem) => `On your ${it.from.map(f => names[f] ?? f).join(', ')} list`
  function ago(iso: string) {
    const d = Math.floor((Date.now() - Date.parse(iso)) / 86400000)
    return d <= 0 ? 'today' : d === 1 ? 'yesterday' : `${d} days ago`
  }
  async function remove(it: ListItem) {
    items = items.flatMap(x => x.kind === it.kind && x.tmdb === it.tmdb
      ? (x.from.length > 1 ? [{ ...x, from: x.from.filter(f => f !== 'misalatv') }] : []) : [x])
    try { await api.removeFromList(it.kind, it.tmdb) } catch (e) { toast(`Not removed: ${(e as Error).message}`) }
  }
  const link = (it: ListItem) => `https://www.themoviedb.org/${it.kind === 'show' ? 'tv' : 'movie'}/${it.tmdb}`
</script>

{#if watchable.length}
  <section aria-labelledby="list-h">
    <div class="head">
      <h2 id="list-h"><Fold id="list" controls="list-grid">From your list</Fold></h2>
      <span>On services you have now{elsewhere ? ` · ${elsewhere} more are not on them yet` : ''} · <a href="#/list">See all →</a></span>
    </div>
    <div class="grid" id="list-grid" hidden={folded('list')}>
      {#each watchable.slice(0, 8) as it (it.kind + it.tmdb)}
        <article>
          <a class="poster" href={link(it)} target="_blank" rel="noopener" title={it.overview}>
            {#if it.poster}<img src={it.poster} alt="" loading="lazy" />{:else}<span class="pt">{it.title}</span>{/if}
            <span class="logos">
              {#each it.services as s (s.key)}<Logo slug={s.key} size={26} fallback={s.name} />{/each}
            </span>
            {#if isNew(it)}<span class="new">New on {it.new_on}</span>{/if}
          </a>
          {#if it.from.includes('misalatv')}
            <button class="x" type="button" aria-label="Take {it.title} off your list" title="Take off your list" onclick={() => remove(it)}>×</button>
          {/if}
          <div class="t">{it.title}{it.year ? ` (${it.year})` : ''}</div>
          <div class="why">{isNew(it) ? `Arrived ${ago(it.arrived!)}` : fromText(it)}</div>
          <div class="where">{it.kind === 'show' ? 'Series' : 'Movie'} · {it.services.map(s => s.name).join(', ')}</div>
        </article>
      {/each}
    </div>
  </section>
{/if}

<style>
  .head { display: flex; min-height: 30px; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 8px; margin-bottom: 16px; }
  h2 { margin: 0; font-size: 24px; }
  .head span { font-size: 13px; color: var(--muted); }
  .grid[hidden] { display: none; }
  .grid { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 18px; }
  article { position: relative; min-width: 0; }
  .poster { position: relative; aspect-ratio: 2 / 3; border-radius: 14px; overflow: hidden; background: var(--track); color: inherit; text-decoration: none;
    box-shadow: 0 16px 40px rgba(0, 0, 0, 0.45), 0 0 0 1px rgba(255, 255, 255, 0.05); display: flex; align-items: flex-end; padding: 12px; }
  .poster img { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
  .pt { font-family: var(--display); font-weight: 700; font-size: 18px; position: relative; }
  .logos { position: absolute; top: 10px; left: 10px; display: flex; gap: 6px; filter: drop-shadow(0 3px 8px rgba(0, 0, 0, 0.5)); }
  .new { position: absolute; left: 10px; bottom: 10px; padding: 4px 9px; border-radius: 999px; background: #2fbf71; color: #06130b;
    font-size: 12px; font-weight: 700; box-shadow: 0 4px 12px rgba(0, 0, 0, 0.4); }
  .x { position: absolute; top: 8px; right: 8px; width: 28px; height: 28px; border-radius: 50%; border: 0; cursor: pointer;
    background: rgba(0, 0, 0, 0.55); color: #fff; font-size: 18px; line-height: 1; opacity: 0; transition: opacity 0.15s; }
  article:hover .x, .x:focus-visible { opacity: 1; }
  @media (hover: none) { .x { opacity: 0.8; } }
  .t { margin-top: 10px; font-weight: 600; font-size: 15px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .why { font-size: 13px; color: var(--text-2); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .where { font-size: 13px; color: var(--muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  @media (max-width: 760px) { .grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
</style>
