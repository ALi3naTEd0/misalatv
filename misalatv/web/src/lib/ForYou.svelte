<script lang="ts">
  import { api, type ForYou } from './api'
  import Logo from './Logo.svelte'
  import Fold from './Fold.svelte'
  import { folded } from './fold.svelte'
  import { toast } from './store.svelte'
  let { items = $bindable(), onlist }: { items: ForYou[]; onlist?: () => void } = $props()

  async function save(f: ForYou) {
    items = items.filter(x => !(x.kind === f.kind && x.tmdb === f.tmdb))
    try {
      await api.addToList(f.kind, f.tmdb)
      toast(`On your list: ${f.title}`)
      onlist?.()
    } catch (e) { toast(`Not added: ${(e as Error).message}`) }
  }

  async function hide(f: ForYou) {
    items = items.filter(x => !(x.kind === f.kind && x.tmdb === f.tmdb))
    try { await api.hideForYou(f.kind, f.tmdb) } catch { /* it comes back on the next load */ }
  }
  const link = (f: ForYou) => `https://www.themoviedb.org/${f.kind === 'show' ? 'tv' : 'movie'}/${f.tmdb}`
</script>

{#if items.length}
  <section aria-labelledby="foryou-h">
    <div class="head">
      <h2 id="foryou-h"><Fold id="foryou" controls="foryou-grid">For you</Fold></h2>
      {#if !folded('foryou')}<span>Like what you finished, not seen yet, on services you have</span>{/if}
    </div>
    <div class="grid" id="foryou-grid" hidden={folded('foryou')}>
      {#each items.slice(0, 8) as f (f.kind + f.tmdb)}
        <article>
          <a class="poster" href={link(f)} target="_blank" rel="noopener" title={f.overview}>
            {#if f.poster}<img src={f.poster} alt="" loading="lazy" />{:else}<span class="pt">{f.title}</span>{/if}
            <span class="logos">
              {#each f.services as s (s.key)}<Logo slug={s.key} size={26} fallback={s.name} />{/each}
            </span>
          </a>
          <button class="x" type="button" aria-label="Not interested in {f.title}" title="Not interested" onclick={() => hide(f)}>×</button>
          <button class="x add" type="button" aria-label="Add {f.title} to your list" title="Add to your list" onclick={() => save(f)}>+</button>
          <div class="t">{f.title}{f.year ? ` (${f.year})` : ''}</div>
          <div class="why">Because you watched {f.because}</div>
          <div class="where">{f.kind === 'show' ? 'Series' : 'Movie'} · {f.services.map(s => s.name).join(', ')}</div>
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
  .x { position: absolute; top: 8px; right: 8px; width: 28px; height: 28px; border-radius: 50%; border: 0; cursor: pointer;
    background: rgba(0, 0, 0, 0.55); color: #fff; font-size: 18px; line-height: 1; opacity: 0; transition: opacity 0.15s; }
  .add { right: 42px; }
  article:hover .x, .x:focus-visible { opacity: 1; }
  @media (hover: none) { .x { opacity: 0.8; } }
  .t { margin-top: 10px; font-weight: 600; font-size: 15px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .why { font-size: 13px; color: var(--text-2); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .where { font-size: 13px; color: var(--muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  @media (max-width: 760px) { .grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
</style>
