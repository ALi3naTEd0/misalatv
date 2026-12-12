<script lang="ts">
  import { dateText } from './format'
  import type { News } from './api'
  import Logo from './Logo.svelte'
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
    <div class="head">
      <h2 id="news-h">New for you</h2>
      <span>New episodes and seasons of the shows you watch</span>
    </div>
    <div class="row">
      {#each items.slice(0, 6) as n (n.tmdb)}
        <article>
          <div class="poster">
            {#if n.poster}<img src={n.poster} alt="" loading="lazy" />{/if}
          </div>
          <div class="info">
            <div class="t">{n.title}</div>
            <div class="ep">
              {#if n.upcoming}Season {n.season} starts {when(n.air_date)}
              {:else}S{n.season} · E{n.episode}{n.episode_title ? ` · ${n.episode_title}` : ''}{/if}
            </div>
            <div class="where">
              <Logo slug={n.service.key} size={16} fallback={n.service.name} />
              {#if n.upcoming}on {n.service.name}{:else}Out {when(n.air_date)} · {n.service.name}{/if}
            </div>
          </div>
        </article>
      {/each}
    </div>
  </section>
{/if}

<style>
  section { margin-bottom: 28px; }
  .head { display: flex; flex-wrap: wrap; align-items: baseline; justify-content: space-between; gap: 8px; margin-bottom: 14px; }
  h2 { margin: 0; font-size: 24px; }
  .head span { font-size: 13px; color: var(--muted); }
  .row { display: grid; grid-template-columns: repeat(auto-fill, minmax(260px, 1fr)); gap: 12px; }
  article { display: flex; gap: 12px; align-items: center; padding: 10px; border-radius: 12px; background: rgba(255, 255, 255, 0.04);
    box-shadow: 0 0 0 1px rgba(255, 255, 255, 0.05); min-width: 0; }
  .poster { flex: none; width: 54px; aspect-ratio: 2 / 3; border-radius: 8px; overflow: hidden; background: var(--track); }
  .poster img { width: 100%; height: 100%; object-fit: cover; display: block; }
  .info { min-width: 0; }
  .t { font-weight: 600; font-size: 15px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .ep { font-size: 13px; color: var(--text-2); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .where { display: flex; align-items: center; gap: 6px; font-size: 13px; color: var(--muted); margin-top: 2px; }
</style>
