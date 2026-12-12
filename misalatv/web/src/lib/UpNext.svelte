<script lang="ts">
  import type { UpNext } from './api'
  import Logo from './Logo.svelte'
  import Fold from './Fold.svelte'
  import { folded } from './fold.svelte'
  let { items, onhide }: { items: UpNext[]; onhide?: (n: UpNext) => void } = $props()
</script>

{#if items.length}
  <section aria-labelledby="next-h">
    <div class="head">
      <h2 id="next-h"><Fold id="upnext" controls="next-grid">Up next</Fold></h2>
      {#if !folded('upnext')}<span>The next episode of what you are watching, and where you watch it</span>{/if}
    </div>
    <div class="grid" id="next-grid" hidden={folded('upnext')}>
      {#each items.slice(0, 4) as n (n.tmdb)}
        <article>
          <div class="poster">
            {#if n.poster}<img src={n.poster} alt="" loading="lazy" />{:else}<span class="pt">{n.title}</span>{/if}
            <span class="logo"><Logo slug={n.service.key} size={28} fallback={n.service.name} /></span>
            {#if onhide}<button class="hide" title="Hide until you watch another episode" aria-label={`Hide ${n.title} from Up next`} onclick={() => onhide(n)}>×</button>{/if}
          </div>
          <div class="t">{n.title}</div>
          <div class="ep">S{n.season} · E{n.episode}{n.episode_title ? ` · ${n.episode_title}` : ''}</div>
          <div class="where">{n.service.name}</div>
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
  .poster { position: relative; aspect-ratio: 2 / 3; border-radius: 14px; overflow: hidden; background: var(--track);
    box-shadow: 0 16px 40px rgba(0, 0, 0, 0.45), 0 0 0 1px rgba(255, 255, 255, 0.05); display: flex; align-items: flex-end; padding: 12px; }
  .poster img { position: absolute; inset: 0; width: 100%; height: 100%; object-fit: cover; }
  .pt { font-family: var(--display); font-weight: 700; font-size: 18px; position: relative; }
  .hide { position: absolute; top: 8px; right: 8px; width: 30px; height: 30px; border-radius: 50%; border: 0; background: rgba(14, 15, 18, 0.7);
    color: #fff; font-size: 18px; line-height: 1; cursor: pointer; opacity: 0; transition: opacity .15s; }
  article:hover .hide, .hide:focus-visible { opacity: 1; }
  @media (hover: none) { .hide { opacity: 1; } }
  .logo { position: absolute; top: 10px; left: 10px; filter: drop-shadow(0 3px 8px rgba(0, 0, 0, 0.5)); }
  .t { margin-top: 10px; font-weight: 600; font-size: 15px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .ep { font-size: 13px; color: var(--text-2); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .where { font-size: 13px; color: var(--muted); }
  @media (max-width: 760px) { .grid { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
</style>
