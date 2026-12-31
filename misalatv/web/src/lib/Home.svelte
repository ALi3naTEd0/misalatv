<script lang="ts">
  import { onMount } from 'svelte'
  import { api, type ForYou as Pick, type ListItem, type Insights, type News as Fresh, type UpNext as Next } from './api'
  import { clock } from './clock.svelte'
  import { reviewLine } from './format'
  import NowPlaying from './NowPlaying.svelte'
  import Today from './Today.svelte'
  import UpNext from './UpNext.svelte'
  import QueueShelf from './QueueShelf.svelte'
  import { loadQueue } from './queue.svelte'
  import ForYou from './ForYou.svelte'
  import News from './News.svelte'
  import Watchlist from './Watchlist.svelte'
  import { app } from './store.svelte'

  let next = $state<Next[]>([])
  let month = $state<Insights>()
  let picks = $state<Pick[]>([])
  let fresh = $state<Fresh[]>([])
  let list = $state<ListItem[]>([])
  // what Up next already shows is not news
  const unseen = $derived(fresh.filter(f => !next.some(n => n.tmdb === f.tmdb && n.season === f.season && n.episode === f.episode)))

  // The box over Plex, as the Discord status does: newest open
  // session that is identified first, then any.
  const playing = $derived(app.now.find(s => s.items.length) ?? app.now[0])
  const todays = $derived.by(() => {
    const start = new Date(clock.now); start.setHours(0, 0, 0, 0)
    return app.history.filter(s => !s.hidden && Date.parse(s.started_at) >= start.getTime())
  })
  const used = $derived(month?.services.filter(s => s.hours > 0) ?? [])

  onMount(() => {
    const news = () => { api.news().then(n => { fresh = n }).catch(() => {}) }
    const load = () => {
      // apart, so one slow answer does not keep the other from showing
      api.upNext().then(n => { next = n }).catch(() => {})
      loadQueue()
      api.insights(30).then(m => { month = m }).catch(() => {})
    }
    // suggestions take a while the first time (TMDB, then cached for hours): not in load's way.
    // A shelf that failed or came back empty (Trakt or Simkl slow, the service just restarted)
    // is asked for again on the next round, so it shows up without reloading the page.
    const shelves = () => {
      if (!picks.length) api.forYou().then(p => { if (p.length) picks = p }).catch(() => {})
      if (!fresh.length) news()
      if (!list.length) api.watchlist().then(l => { if (l.length) list = l }).catch(() => {})
    }
    load()
    shelves()
    // the shows you watched before MiSalaTV (Trakt, Simkl) come a while after a start
    const t = setInterval(() => { load(); news() }, 5 * 60 * 1000)
    const s = setInterval(shelves, 60 * 1000)
    addEventListener('history-changed', load) // Up next and the month follow what was just identified
    return () => { clearInterval(t); clearInterval(s); removeEventListener('history-changed', load) }
  })
</script>

<NowPlaying session={playing} last={app.history.find(s => !s.open && !s.hidden && s.items.some(i => i.ids.tmdb && !i.peek) && Date.now() - Date.parse(s.started_at) < 2 * 86400_000)} />
<div class="home">
  {#if app.status && !app.status.devices.some(d => d.kind !== 'plex')}
    <section class="setup">
      <h2>Connect your first TV</h2>
      <p>misala.tv finds the TVs and boxes on your network; you accept on the TV and it starts recording.</p>
      <a class="primary" href="#/setup">Look for my TV</a>
    </section>
  {/if}
  <UpNext items={next} onhide={n => { next = next.filter(x => x.tmdb !== n.tmdb); api.hideUpNext(n).catch(() => api.upNext().then(x => { next = x })) }} />
  <QueueShelf />
  <Today sessions={todays} />
  <News items={unseen} />
  <Watchlist bind:items={list} />
  <ForYou bind:items={picks} onlist={() => api.watchlist().then(l => { list = l }).catch(() => {})} />
  {#if month && month.hours > 0}
    <section aria-labelledby="month-h">
      <div class="sh"><h2 id="month-h">Last 30 days</h2><a href="#/insights">Insights</a></div>
      <p class="sum"><b>{Math.round(month.hours)} hours</b>{#if used.length}, most of it on {used[0].name}{#if used[1]}&nbsp;and {used[1].name}{/if}{/if}.</p>
      {#each month.review ?? [] as r (r.key)}<p class="rv"><b>{r.name}</b> {reviewLine(r)}</p>{/each}
    </section>
  {/if}
</div>

<style>
  .home { display: grid; grid-template-columns: minmax(0, 1fr); gap: 72px; padding: 32px var(--side) 110px; }
  .setup h2 { margin: 0; font-size: 26px; }
  .setup p { margin: 8px 0 20px; color: var(--text-2); }
  .sum { margin: 0; font-size: 26px; letter-spacing: -0.02em; line-height: 1.3; color: var(--text-2); }
  .sum b { color: var(--text); font-weight: 600; }
  .rv { margin: 14px 0 0; color: var(--text-2); }
  .rv b { color: var(--text); font-weight: 600; margin-right: 6px; }
  @media (max-width: 760px) { .home { gap: 52px; padding-top: 24px; padding-bottom: 120px; } }
</style>
