<script lang="ts">
  import { api, type ListItem } from './api'
  import Fold from './Fold.svelte'
  import { folded } from './fold.svelte'
  import PosterCard from './PosterCard.svelte'
  import { asResult, toast } from './store.svelte'
  let { items = $bindable() }: { items: ListItem[] } = $props()

  const FRESH = 14 * 24 * 3600 * 1000
  const isNew = (it: ListItem) => !!it.arrived && Date.now() - Date.parse(it.arrived) <= FRESH
  // what just arrived on a service of yours goes first
  const watchable = $derived(items.filter(it => it.services.length > 0).sort((a, b) => Number(isNew(b)) - Number(isNew(a))))
  async function remove(it: ListItem) {
    items = items.flatMap(x => x.kind === it.kind && x.tmdb === it.tmdb
      ? (x.from.length > 1 ? [{ ...x, from: x.from.filter(f => f !== 'misalatv') }] : []) : [x])
    try { await api.removeFromList(it.kind, it.tmdb) } catch (e) { toast(`Not removed: ${(e as Error).message}`) }
  }
</script>

{#if watchable.length}
  <section aria-labelledby="list-h">
    <div class="sh"><h2 id="list-h"><Fold id="list" controls="list-grid">From your list</Fold></h2><a href="#/list">See all {items.length}</a></div>
    <div class="shelf" id="list-grid" hidden={folded('list')}>
      {#each watchable.slice(0, 6) as it (it.kind + it.tmdb)}
        <PosterCard t={asResult(it)} line={it.services.map(s => s.name).join(', ')} note={isNew(it) ? `New on ${it.new_on}` : ''}>
          {#if it.from.includes('misalatv')}<button type="button" aria-label="Take {it.title} off your list" title="Take off your list" onclick={() => remove(it)}>×</button>{/if}
        </PosterCard>
      {/each}
    </div>
  </section>
{/if}
