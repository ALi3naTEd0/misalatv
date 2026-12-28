<script lang="ts">
  import { dateText } from './format'
  import type { News } from './api'
  import Still from './Still.svelte'
  let { items }: { items: News[] } = $props()

  const when = (d: string) => {
    const at = new Date(d + 'T12:00:00')
    const days = Math.round((at.getTime() - Date.now()) / 86_400_000)
    if (days === 0) return 'today'
    if (days === 1) return 'tomorrow'
    if (days === -1) return 'yesterday'
    if (days < 0 && days > -7) return `${-days} days ago`
    return dateText(at, { month: 'short', day: 'numeric' })
  }
</script>

{#if items.length}
  <section aria-labelledby="news-h">
    <div class="sh"><h2 id="news-h">New episodes</h2><span>Of the shows you watch</span></div>
    <div class="grid">
      {#each items.slice(0, 6) as n (n.tmdb)}
        <article>
          <Still kind="show" tmdb={n.tmdb} poster={n.poster} title={n.title} size="w300" />
          <div>
            <b>{n.title}</b>
            <span>{n.upcoming ? `Season ${n.season} starts ${when(n.air_date)}` : n.episode === 1 ? `Season ${n.season}, out ${when(n.air_date)}` : `Season ${n.season}, episode ${n.episode}, out ${when(n.air_date)}`}</span>
            {#if n.service.name}<small>{n.service.name}</small>{/if}
          </div>
        </article>
      {/each}
    </div>
  </section>
{/if}

<style>
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 330px), 1fr)); gap: 18px 32px; }
  article { display: grid; grid-template-columns: 124px minmax(0, 1fr); gap: 18px; align-items: center; }
  b { font-weight: 600; } b, span, small { display: block; }
  span { color: var(--text-2); font-size: 14px; }
  small { color: var(--muted); font-size: 13px; }
</style>
