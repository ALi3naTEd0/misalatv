<script lang="ts">
  // Five stars with halves: your rating, 1–10. Clicking the rating you gave
  // takes it away.
  import { app, rate } from './store.svelte'
  import { sinkName } from './format'

  let { kind, tmdb, title, year, size = 18 }: { kind: 'movie' | 'show'; tmdb: number; title: string; year?: number; size?: number } = $props()
  const uid = $props.id() // the same title may be twice on a page
  const r = $derived(app.ratings[`${kind}:${tmdb}`])
  let hover = $state(0)
  const shown = $derived(hover || r?.rating || 0)
  const from = $derived(r?.source ? (r.source === 'letterboxd' ? 'Letterboxd' : r.source === 'imdb' ? 'IMDb' : r.source === 'tvtime' ? 'TV Time' : r.source === 'csv' ? 'your file' : sinkName(r.source)) : '')

  function pick(e: MouseEvent, i: number) {
    const el = e.currentTarget as HTMLElement
    const half = e.clientX - el.getBoundingClientRect().left < el.offsetWidth / 2
    return i * 2 - (half ? 1 : 0)
  }
  function click(e: MouseEvent, i: number) {
    e.stopPropagation()
    const v = pick(e, i)
    hover = 0
    rate(kind, tmdb, v === r?.rating ? 0 : v, title, year)
  }
  function key(e: KeyboardEvent) {
    const cur = r?.rating || 0
    if (e.key === 'ArrowRight' || e.key === 'ArrowUp') { e.preventDefault(); rate(kind, tmdb, Math.min(10, cur + 1), title, year) }
    if (e.key === 'ArrowLeft' || e.key === 'ArrowDown') { e.preventDefault(); if (cur > 1) rate(kind, tmdb, cur - 1, title, year) }
    if (e.key === 'Delete' || e.key === 'Backspace') { e.preventDefault(); rate(kind, tmdb, 0, title, year) }
  }
</script>

<div class="stars" role="slider" tabindex="0" aria-label="Your rating of {title}" aria-valuemin={0} aria-valuemax={5}
  aria-valuenow={(r?.rating || 0) / 2} aria-valuetext={r ? `${r.rating / 2} of 5 stars${from ? `, from ${from}` : ''}` : 'Not rated'}
  title={r ? `${r.rating / 2} / 5${from ? ` · from ${from}` : ''} · click it again to remove` : 'Rate it'}
  onmouseleave={() => (hover = 0)} onkeydown={key}>
  {#each [1, 2, 3, 4, 5] as i (i)}
    {@const fill = shown >= i * 2 ? 1 : shown === i * 2 - 1 ? 0.5 : 0}
    <button tabindex="-1" aria-hidden="true" style:width="{size}px" style:height="{size}px"
      onmousemove={(e) => (hover = pick(e, i))} onclick={(e) => click(e, i)}>
      <svg viewBox="0 0 24 24" width={size} height={size} aria-hidden="true">
        <defs><linearGradient id="{uid}-{i}"><stop offset={fill * 100 + '%'} stop-color="currentColor" /><stop offset={fill * 100 + '%'} stop-color="transparent" /></linearGradient></defs>
        <path d="M12 2.8l2.8 5.8 6.3.9-4.6 4.4 1.1 6.3L12 17.2 6.4 20.2l1.1-6.3L2.9 9.5l6.3-.9z" fill="url(#{uid}-{i})" stroke="currentColor" stroke-width="1.4" stroke-linejoin="round" />
      </svg>
    </button>
  {/each}
</div>

<style>
  .stars { display: inline-flex; align-items: center; gap: 1px; color: var(--text-2); border-radius: 6px; }
  .stars:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  button { padding: 0; margin: 0; border: 0; background: none; color: inherit; cursor: pointer; display: flex; min-height: 0; min-width: 0; }
</style>
