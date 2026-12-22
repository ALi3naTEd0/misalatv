<script lang="ts">
  import { api, type ForYou } from './api'
  import Fold from './Fold.svelte'
  import { folded } from './fold.svelte'
  import PosterCard from './PosterCard.svelte'
  import { asResult, toast } from './store.svelte'
  let { items = $bindable(), onlist }: { items: ForYou[]; onlist?: () => void } = $props()

  const without = (f: ForYou) => items.filter(x => !(x.kind === f.kind && x.tmdb === f.tmdb))
  async function save(f: ForYou) {
    items = without(f)
    try {
      await api.addToList(f.kind, f.tmdb)
      toast(`On your list: ${f.title}`)
      onlist?.()
    } catch (e) { toast(`Not added: ${(e as Error).message}`) }
  }
  async function hide(f: ForYou) {
    items = without(f)
    try { await api.hideForYou(f.kind, f.tmdb) } catch { /* it comes back on the next load */ }
  }
</script>

{#if items.length}
  <section aria-labelledby="foryou-h">
    <div class="sh"><h2 id="foryou-h"><Fold id="foryou" controls="foryou-grid">For you</Fold></h2>{#if !folded('foryou')}<span>Like what you finished, on services you have</span>{/if}</div>
    <div class="shelf" id="foryou-grid" hidden={folded('foryou')}>
      {#each items.slice(0, 6) as f (f.kind + f.tmdb)}
        <PosterCard t={asResult(f)} line={f.services.map(s => s.name).join(', ')} hint={`Because you watched ${f.because}${f.overview ? `\n\n${f.overview}` : ''}`}>
          <button type="button" aria-label="Add {f.title} to your list" title="Add to your list" onclick={() => save(f)}>+</button>
          <button type="button" aria-label="Not interested in {f.title}" title="Not interested" onclick={() => hide(f)}>×</button>
        </PosterCard>
      {/each}
    </div>
  </section>
{/if}
