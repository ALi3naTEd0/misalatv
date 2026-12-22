<script lang="ts">
  import type { Link } from './api'
  import Logo from './Logo.svelte'
  import { linked } from './store.svelte'
  // The same title on IMDb, TMDB, Trakt and Simkl: their marks, all in one color.
  let { links: all, size = 22 }: { links: Link[]; size?: number } = $props()
  const slug = { tmdb: 'themoviedatabase', trakt: 'trakt', simkl: 'simkl' } as Record<string, string>
  const links = $derived(linked(all))
</script>

{#if links.length}
  <div class="links">
    {#each links as l (l.site)}
      <a href={l.url} target="_blank" rel="noopener noreferrer" title="Open on {l.name}" aria-label="Open on {l.name}">
        {#if l.site === 'imdb'}<span class="imdb" style:height="{Math.round(size * 0.82)}px" style:font-size="{Math.round(size * 0.48)}px">IMDb</span>
        {:else}<Logo slug={slug[l.site]} {size} />{/if}
      </a>
    {/each}
  </div>
{/if}

<style>
  .links { display: flex; align-items: center; gap: 4px; }
  a { display: grid; place-items: center; min-width: 36px; height: 36px; color: inherit; text-decoration: none; opacity: 0.72; transition: opacity 0.15s; }
  a:hover, a:focus-visible { opacity: 1; }
  .imdb { display: inline-flex; align-items: center; padding: 0 5px; border: 1.5px solid currentColor; border-radius: 4px; font-weight: 800; letter-spacing: -0.03em; line-height: 1; }
</style>
