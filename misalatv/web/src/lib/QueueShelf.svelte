<script lang="ts">
  import Fold from './Fold.svelte'
  import { folded } from './fold.svelte'
  import PosterCard from './PosterCard.svelte'
  import { country, dequeue, moved, placeText, queue } from './queue.svelte'
  import { asResult } from './store.svelte'
</script>

{#if queue.items.length}
  <section aria-labelledby="queue-h">
    <div class="sh"><h2 id="queue-h"><Fold id="queue" controls="queue-grid">Your queue</Fold></h2><a href="#/list" onclick={() => (queue.show = true)}>{queue.items.length > 6 ? `See all ${queue.items.length}` : 'Change the order'}</a></div>
    <div class="shelf" id="queue-grid" hidden={folded('queue')}>
      {#each queue.items.slice(0, 6) as q (q.kind + q.tmdb)}
        <PosterCard t={asResult(q)} line={placeText(q.gone ? q.instead : q.place)} note={q.gone ? `No longer in ${country(q.place?.country ?? '')}` : q.instead ? 'No VPN needed now' : ''}
          hint={`${q.title}\n${placeText(q.place)}${moved(q) ? `\n${moved(q)}` : ''}${q.overview ? `\n\n${q.overview}` : ''}`}>
          <button type="button" aria-label="Take {q.title} out of your queue" title="Take out of your queue" onclick={() => dequeue(q)}>×</button>
        </PosterCard>
      {/each}
    </div>
  </section>
{/if}

<style>
  /* where to watch it is what the shelf is for: never cut */
  .shelf :global(small) { white-space: normal; }
</style>
