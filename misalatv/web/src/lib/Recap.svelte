<script lang="ts">
  import { api, type Recap } from './api'
  import { serviceColor } from './colors'
  import { hrs } from './format'
  import Logo from './Logo.svelte'
  import Share from './Share.svelte'
  import { recapText } from './share'

  const thisYear = new Date().getFullYear()
  let year = $state(thisYear)
  let data = $state<Recap>()
  let error = $state('')

  $effect(() => {
    const y = year
    error = ''
    api.recap(y).then(r => { if (y === year) data = r }).catch(e => (error = (e as Error).message))
  })

  const top = $derived(data ? Math.max(...data.services.map(s => s.hours), 0.1) : 1)
  const longDate = (d: string) => new Date(d + 'T12:00:00').toLocaleDateString(undefined, { weekday: 'long', month: 'long', day: 'numeric' })
  const monthName = (m: number) => new Date(2000, m - 1, 1).toLocaleDateString(undefined, { month: 'long' })
  const hourName = (h: number) => new Date(2000, 0, 1, h).toLocaleTimeString(undefined, { hour: 'numeric' })
  const partial = $derived(!!data?.from && new Date(data.from) > new Date(year, 0, 8))
  const post = $derived(data ? recapText(year, data.hours, data.movies.n, data.episodes.n, data.top_shows[0]?.title ?? data.top_movies[0]?.title) : '')
</script>

<div class="page">
  <header>
    <div>
      <h1>Your {year}</h1>
      <div class="sub">
        Everything you watched on TV this year, in a few numbers.
        {#if partial && data?.from}Counted since {new Date(data.from).toLocaleDateString(undefined, { month: 'long', day: 'numeric' })}, when MiSalaTV started recording.{/if}
      </div>
    </div>
    <div class="tools">
      <div class="seg" role="group" aria-label="Year">
        <button onclick={() => year--} aria-label="Previous year">‹</button>
        <span class="y">{year}</span>
        <button onclick={() => year++} disabled={year >= thisYear} aria-label="Next year">›</button>
      </div>
      {#if data?.hours}<Share {post} label="Share your year" />{/if}
    </div>
  </header>

  {#if error}<p class="err">{error}</p>{/if}
  {#if data && !data.hours}
    <p class="empty">Nothing recorded in {year}.</p>
  {:else if data}
    <section class="big" aria-label="Totals">
      <div><b>{hrs(data.hours)}</b><span>watched</span></div>
      <div><b>{data.days}</b><span>days with something on</span></div>
      <div><b>{data.movies.n}</b><span>movies · {hrs(data.movies.hours)}</span></div>
      <div><b>{data.episodes.n}</b><span>episodes of {data.shows} shows · {hrs(data.episodes.hours)}</span></div>
    </section>

    <section class="facts" aria-label="Highlights">
      {#if data.busiest_day}
        <div><span>Biggest night</span><b>{longDate(data.busiest_day.date)}</b><em>{hrs(data.busiest_day.hours)} · {data.busiest_day.titles} title{data.busiest_day.titles === 1 ? '' : 's'}</em></div>
      {/if}
      {#if data.busiest_month}
        <div><span>Busiest month</span><b>{monthName(data.busiest_month.month)}</b><em>{hrs(data.busiest_month.hours)}</em></div>
      {/if}
      {#if data.streak > 1}
        <div><span>Longest streak</span><b>{data.streak} days in a row</b><em>with something on every night</em></div>
      {/if}
      {#if data.peak_hour !== undefined && data.peak_hour !== null}
        <div><span>You press play at</span><b>{hourName(data.peak_hour)}</b><em>more than any other hour</em></div>
      {/if}
    </section>

    {#if data.top_shows.length}
      <section aria-labelledby="shows-h">
        <h2 id="shows-h">Your shows</h2>
        <div class="posters">
          {#each data.top_shows as s, i (s.tmdb)}
            <article>
              <div class="poster">{#if s.poster}<img src={s.poster} alt="" loading="lazy" />{/if}<span class="rank">{i + 1}</span></div>
              <div class="t">{s.title}</div>
              <div class="m">{s.episodes} episode{s.episodes === 1 ? '' : 's'} · {hrs(s.hours)}</div>
            </article>
          {/each}
        </div>
      </section>
    {/if}

    {#if data.top_movies.length}
      <section aria-labelledby="movies-h">
        <h2 id="movies-h">Your movies</h2>
        <div class="posters">
          {#each data.top_movies as m, i (m.tmdb + m.title)}
            <article>
              <div class="poster">{#if m.poster}<img src={m.poster} alt="" loading="lazy" />{/if}<span class="rank">{i + 1}</span></div>
              <div class="t">{m.title}</div>
              <div class="m">{m.year ?? ''}{m.year ? ' · ' : ''}{hrs(m.hours)}</div>
            </article>
          {/each}
        </div>
      </section>
    {/if}

    {#if data.services.length}
      <section aria-labelledby="svc-h" class="card">
        <h2 id="svc-h">Where you watched</h2>
        {#each data.services as s (s.key)}
          <div class="svc">
            <div class="sn"><Logo slug={s.key} size={24} fallback={s.name} />{s.name}</div>
            <div class="track"><div style:width="{(s.hours / top) * 100}%" style:background={serviceColor(s.key)}></div></div>
            <div class="sh">{hrs(s.hours)}</div>
          </div>
        {/each}
      </section>
    {/if}
  {/if}
</div>

<style>
  .page { display: grid; gap: 28px; padding: 28px 32px 48px; max-width: 1100px; }
  header { display: flex; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: 16px; }
  h1 { margin: 0; font-size: 34px; }
  h2 { margin: 0 0 14px; font-size: 22px; }
  .sub { color: var(--muted); font-size: 14px; max-width: 60ch; }
  .tools { display: flex; align-items: center; gap: 10px; }
  .seg { display: flex; align-items: center; gap: 4px; padding: 4px; border-radius: 10px; background: rgba(255, 255, 255, 0.05); }
  .seg button { border: 0; background: none; color: inherit; font-size: 18px; width: 32px; height: 30px; border-radius: 8px; cursor: pointer; }
  .seg button:hover:not(:disabled) { background: rgba(255, 255, 255, 0.08); }
  .seg button:disabled { opacity: 0.3; cursor: default; }
  .y { font-variant-numeric: tabular-nums; font-weight: 600; padding: 0 6px; }
  .err { color: #ff8a80; }
  .empty { color: var(--muted); }
  .big { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 14px; }
  .big div { padding: 18px; border-radius: 14px; background: rgba(255, 255, 255, 0.04); box-shadow: 0 0 0 1px rgba(255, 255, 255, 0.05); display: grid; gap: 4px; }
  .big b { font-family: var(--display); font-size: 38px; line-height: 1.05; font-variant-numeric: tabular-nums; }
  .big span { color: var(--muted); font-size: 13px; }
  .facts { display: grid; grid-template-columns: repeat(auto-fit, minmax(220px, 1fr)); gap: 14px; }
  .facts div { padding: 14px 16px; border-left: 3px solid var(--accent, #7c9cff); display: grid; gap: 2px; }
  .facts span { font-size: 12px; text-transform: uppercase; letter-spacing: 0.06em; color: var(--muted); }
  .facts b { font-size: 18px; }
  .facts em { font-style: normal; color: var(--text-2); font-size: 13px; }
  .posters { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); gap: 16px; }
  .poster { position: relative; aspect-ratio: 2 / 3; border-radius: 12px; overflow: hidden; background: var(--track); box-shadow: 0 12px 30px rgba(0, 0, 0, 0.4); }
  .poster img { width: 100%; height: 100%; object-fit: cover; display: block; }
  .rank { position: absolute; left: 8px; bottom: 6px; font-family: var(--display); font-weight: 700; font-size: 34px; color: #fff; text-shadow: 0 2px 10px rgba(0, 0, 0, 0.8); }
  .t { margin-top: 8px; font-weight: 600; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .m { font-size: 13px; color: var(--muted); }
  .card { padding: 18px; border-radius: 14px; background: rgba(255, 255, 255, 0.03); }
  .svc { display: grid; grid-template-columns: 160px 1fr 60px; align-items: center; gap: 12px; padding: 6px 0; }
  .sn { display: flex; align-items: center; gap: 8px; min-width: 0; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .track { height: 10px; border-radius: 5px; background: rgba(255, 255, 255, 0.06); overflow: hidden; }
  .track div { height: 100%; border-radius: 5px; }
  .sh { text-align: right; font-variant-numeric: tabular-nums; color: var(--text-2); }
  @media (max-width: 760px) {
    .page { padding: 20px 16px 40px; }
    .big { grid-template-columns: repeat(2, minmax(0, 1fr)); }
    .posters { grid-template-columns: repeat(3, minmax(0, 1fr)); }
    .svc { grid-template-columns: 110px 1fr 50px; }
  }
</style>
