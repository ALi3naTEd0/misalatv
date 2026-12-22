<script lang="ts">
  import type { UpNext } from './api'
  import Fold from './Fold.svelte'
  import { folded } from './fold.svelte'
  import Still from './Still.svelte'
  let { items, onhide }: { items: UpNext[]; onhide?: (n: UpNext) => void } = $props()
</script>

{#if items.length}
  <section aria-labelledby="next-h">
    <div class="sh"><h2 id="next-h"><Fold id="upnext" controls="next-grid">Continue watching</Fold></h2></div>
    <div class="grid" id="next-grid" hidden={folded('upnext')}>
      {#each items.slice(0, 4) as n (n.tmdb)}
        <article>
          <span class="pic"><Still kind="show" tmdb={n.tmdb} poster={n.poster} title={n.title} size="w1280" fill /></span>
          {#if onhide}<button class="hide" title="Hide until you watch another episode" aria-label="Hide {n.title} from Continue watching" onclick={() => onhide(n)}>×</button>{/if}
          <b>{n.title}</b>
          <span class="ep" title="Season {n.season}, episode {n.episode}">{n.season > 1 ? `Season ${n.season}, episode` : 'Episode'} {n.episode}{n.episode_title && n.episode_title !== `Episode ${n.episode}` ? `, ${n.episode_title}` : ''}</span>
          <small>{n.service.name}</small>
        </article>
      {/each}
    </div>
  </section>
{/if}

<style>
  .grid[hidden] { display: none; }
  .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 280px), 1fr)); gap: 26px 22px; }
  /* one or two do not stretch over the whole screen */
  article { position: relative; min-width: 0; max-width: 720px; }
  .pic { position: relative; display: block; aspect-ratio: 21 / 9; border-radius: 8px; overflow: hidden; }
  b { display: block; margin-top: 14px; font-weight: 600; }
  .ep { display: block; color: var(--text-2); }
  small { color: var(--muted); font-size: 13px; }
  .hide { position: absolute; top: 8px; right: 8px; width: 32px; height: 32px; padding: 0; border: 0; border-radius: 50%; background: rgba(10, 10, 11, 0.72); color: #fff; font-size: 18px; line-height: 1; opacity: 0; transition: opacity 0.15s; }
  article:hover .hide, .hide:focus-visible { opacity: 1; }
  @media (hover: none) { .hide { opacity: 0.9; } }
</style>
