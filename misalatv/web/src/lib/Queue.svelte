<script lang="ts">
  // The whole queue, in your order: what is next, where, and what moved.
  import { onMount } from 'svelte'
  import { dequeue, enqueue, loadQueue, move, moved, placeText, queue } from './queue.svelte'
  import { asResult, openTitle } from './store.svelte'
  onMount(loadQueue)
</script>

{#if queue.items.length}
  <ol>
    {#each queue.items as q, i (q.kind + q.tmdb)}
      {@const news = moved(q)}
      <li>
        <button class="open" onclick={() => openTitle(asResult(q))}>
          {#if q.poster}<img src={q.poster} alt="" loading="lazy" />{:else}<span class="ph"></span>{/if}
          <span class="t"><b>{q.title}</b>
            <small>{q.kind === 'show' ? 'Series' : 'Movie'}{q.year ? `, ${q.year}` : ''}</small>
            <span class="at" class:gone={q.gone}>{placeText(q.place)}</span></span>
        </button>
        {#if news}
          <p class="news">{news}{#if q.instead}{' '}<button onclick={() => enqueue(q, q.instead)}>Use this</button>{/if}</p>
        {/if}
        <span class="tools">
          <button aria-label="Move {q.title} up" title="Move up" disabled={i === 0} onclick={() => move(i, -1)}>↑</button>
          <button aria-label="Move {q.title} down" title="Move down" disabled={i === queue.items.length - 1} onclick={() => move(i, 1)}>↓</button>
          <button aria-label="Take {q.title} out of your queue" title="Take out" onclick={() => dequeue(q)}>×</button>
        </span>
      </li>
    {/each}
  </ol>
  <p class="foot">Where each one is gets checked again every day. A series leaves once you start it, a movie once you finish it.</p>
{:else if queue.loaded}
  <p class="lead">Nothing in your queue. <a href="#/where">Look a title up</a> and pick the service and country where you will watch it.</p>
{:else}<p class="lead">Loading your queue…</p>{/if}

<style>
  ol { list-style: none; margin: 30px 0 0; padding: 0; }
  li { display: grid; grid-template-columns: minmax(0, 1fr) auto auto; align-items: center; gap: 8px 28px; padding: 14px 0; border-top: 1px solid var(--line); }
  .open { display: flex; align-items: center; gap: 18px; min-width: 0; padding: 0; border: 0; background: none; color: inherit; text-align: left; }
  img, .ph { flex: none; width: 54px; aspect-ratio: 2 / 3; border-radius: 6px; object-fit: cover; background: var(--track); }
  .t { display: grid; min-width: 0; }
  b { font-weight: 600; }
  small { color: var(--muted); font-size: 13px; }
  .at { margin-top: 2px; color: var(--text-2); }
  .at.gone { color: var(--muted); text-decoration: line-through; }
  .news { margin: 0; color: var(--text); font-size: 14px; }
  .news button { min-height: 32px; margin-left: 6px; padding: 0; border: 0; background: none; color: inherit; font-weight: 600; text-decoration: underline; text-underline-offset: 4px; }
  .tools { display: flex; grid-column: 3; }
  .tools button { width: 40px; height: 44px; padding: 0; border: 0; background: none; color: var(--muted); font-size: 18px; }
  .tools button:hover:not(:disabled) { color: var(--text); }
  .tools button:disabled { opacity: 0.3; }
  .foot { margin: 24px 0 0; color: var(--muted); font-size: 14px; }
  .lead { margin-top: 30px; }
  @media (max-width: 760px) { li { grid-template-columns: minmax(0, 1fr) auto; gap: 8px 10px; } .news { grid-column: 1 / -1; grid-row: 2; } .tools { grid-column: 2; } .tools button { width: 34px; } .open { gap: 14px; } }
</style>
