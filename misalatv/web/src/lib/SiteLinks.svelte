<script lang="ts">
  import type { Link } from './api'
  import Logo from './Logo.svelte'
  import { PLATES } from './logos'
  import { linked } from './store.svelte'
  // The same title on IMDb, TMDB, Trakt and Simkl: their marks, all in one color.
  let { links: all, size = 22 }: { links: Link[]; size?: number } = $props()
  const slug = { trakt: 'trakt', simkl: 'simkl' } as Record<string, string>
  const links = $derived(linked(all))
</script>

{#if links.length}
  <div class="links">
    {#each links as l (l.site)}
      <a href={l.url} target="_blank" rel="noopener noreferrer" title="Open on {l.name}" aria-label="Open on {l.name}">
        {#if PLATES[l.site]}<svg viewBox={PLATES[l.site].vb} height={Math.round(size * 0.88)} aria-hidden="true"><path d={PLATES[l.site].d} fill="currentColor" fill-rule="evenodd" /></svg>
        {:else}<Logo slug={slug[l.site]} {size} />{/if}
      </a>
    {/each}
  </div>
{/if}

<style>
  .links { display: flex; align-items: center; }
  a { display: grid; place-items: center; height: 36px; padding: 0 6px; color: inherit; text-decoration: none; transition: transform 0.15s; }
  a:hover, a:focus-visible { transform: translateY(-1px); }
  svg { display: block; }
</style>
