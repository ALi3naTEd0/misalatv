<script lang="ts">
  import { onMount } from 'svelte'
  import { api, type ForYou as Pick, type ListItem, type Insights, type News as Fresh, type UpNext as Next } from './api'
  import { autoBusy, autoIdentify, confirmGuess, identify, notMine, setHidden } from './actions.svelte'
  import { clock } from './clock.svelte'
  import { serviceColor } from './colors'
  import { hrs, minutes, reviewLine, time, titleOf } from './format'
  import Logo from './Logo.svelte'
  import NowPlaying from './NowPlaying.svelte'
  import Today from './Today.svelte'
  import UpNext from './UpNext.svelte'
  import ForYou from './ForYou.svelte'
  import News from './News.svelte'
  import Watchlist from './Watchlist.svelte'
  import { app, go, guesses, sendProblems, toIdentify } from './store.svelte'

  let next = $state<Next[]>([])
  let month = $state<Insights>()
  let picks = $state<Pick[]>([])
  let fresh = $state<Fresh[]>([])
  let list = $state<ListItem[]>([])
  // what Up next already shows is not news
  const news = $derived(fresh.filter(f => !next.some(n => n.tmdb === f.tmdb && n.season === f.season && n.episode === f.episode)))

  // The box over Plex, as the Discord status does: newest open
  // session that is identified first, then any.
  const playing = $derived(app.now.find(s => s.items.length) ?? app.now[0])
  const todays = $derived.by(() => {
    const start = new Date(clock.now); start.setHours(0, 0, 0, 0)
    return app.history.filter(s => s.hidden !== 'ignored' && Date.parse(s.started_at) >= start.getTime())
  })
  const needs = $derived([...guesses(app.history), ...toIdentify(app.history), ...sendProblems(app.history)]
    .filter((s, i, all) => all.findIndex(x => x.id === s.id) === i).slice(0, 4))
  const top = $derived(month ? Math.max(...month.services.map(s => s.hours), 1) : 1)

  onMount(() => {
    const load = () => {
      // apart, so one slow answer does not keep the other from showing
      api.upNext().then(n => { next = n }).catch(() => {})
      api.insights(30).then(m => { month = m }).catch(() => {})
    }
    // suggestions take a while the first time (TMDB, then cached for hours): not in load's way.
    // A shelf that failed or came back empty (Trakt or Simkl slow, the service just restarted)
    // is asked for again on the next round, so it shows up without reloading the page.
    const shelves = () => {
      if (!picks.length) api.forYou().then(p => { if (p.length) picks = p }).catch(() => {})
      if (!fresh.length) api.news().then(n => { if (n.length) fresh = n }).catch(() => {})
      if (!list.length) api.watchlist().then(l => { if (l.length) list = l }).catch(() => {})
    }
    load()
    shelves()
    const t = setInterval(load, 5 * 60 * 1000)
    const s = setInterval(shelves, 60 * 1000)
    addEventListener('history-changed', load) // Up next and the month follow what was just identified
    return () => { clearInterval(t); clearInterval(s); removeEventListener('history-changed', load) }
  })
</script>

<NowPlaying session={playing} />
<div class="content">
  {#if app.status && !app.status.devices.some(d => d.kind !== 'plex')}
    <a class="setup" href="#/setup">
      <b>Connect your first TV</b>
      <span>MiSalaTV finds the TVs and boxes on your network; you accept on the TV and it starts recording.</span>
    </a>
  {/if}
  <News items={news} />
  <UpNext items={next} onhide={n => { next = next.filter(x => x.tmdb !== n.tmdb); api.hideUpNext(n).catch(() => api.upNext().then(x => { next = x })) }} />
  <Watchlist bind:items={list} />
  <ForYou bind:items={picks} onlist={() => api.watchlist().then(l => { list = l }).catch(() => {})} />
  <div class="cols">
    <div class="main"><Today sessions={todays} /></div>
    <aside>
      {#if needs.length}
        <section class="needs" aria-labelledby="needs-h">
          <h2 id="needs-h">Needs a look</h2>
          {#each needs as s (s.id)}
            <div class="q">
              <div class="qt">{titleOf(s)}</div>
              <div class="why">
                {#if s.items.some(i => i.guessed)}
                  {@const g = s.items.find(i => i.guessed)!}
                  {#if g.kind === 'movie'}
                    {s.app.name} only said the name, and several films have it: {g.year || 'the newest'} is a guess
                  {:else}
                    {s.app.name} didn't say which episode: S{g.season} · E{g.episode} is a guess from your progress
                  {/if}
                {:else if s.not_in_profile}
                  {time(s.started_at)} · {minutes(s.played_secs)} · not in your {s.not_in_profile} profile: probably someone else's
                {:else if !s.items.length}
                  {s.app.name} · {time(s.started_at)} · {minutes(s.played_secs)} · not identified
                {:else}
                  Could not be sent: {Object.entries(s.items[0].deliveries).filter(([, d]) => d.status === 'error' || d.status === 'not_found').map(([k, d]) => `${k} ${d.status === 'not_found' ? 'does not list it yet' : 'failed'}`).join(', ')}
                {/if}
              </div>
              <div class="btns">
                {#if s.items.some(i => i.guessed)}
                  <button class="yes" onclick={() => confirmGuess(s)}>Yes, send it</button>
                  <button class="no" onclick={() => identify(s)}>Change</button>
                {:else if s.not_in_profile}
                  <button class="yes" onclick={() => notMine(s)}>Not mine</button>
                  <button class="no" onclick={() => identify(s)}>It was me</button>
                {:else}
                  <button class="yes" onclick={() => identify(s)}>{s.items.length ? 'Change' : 'Identify'}</button>
                  {#if !s.items.length}<button class="no" title="Look it up again now: Netflix activity, Prime Video history or TMDB" disabled={autoBusy[s.id]} onclick={() => autoIdentify(s)}>{autoBusy[s.id] ? 'Asking…' : 'Auto'}</button>{/if}
                {/if}
                {#if !s.items.some(i => i.guessed) && !s.not_in_profile}<button class="no" onclick={() => setHidden(s, true)}>Hide</button>{/if}
              </div>
            </div>
          {/each}
        </section>
      {/if}
      {#if month?.review?.length}
        <section class="needs" aria-labelledby="worth-h">
          <div class="ch">
            <h2 id="worth-h">Worth what you pay?</h2>
            <a href="#/insights" onclick={(e) => { e.preventDefault(); go('insights') }}>Insights →</a>
          </div>
          {#each month.review as r (r.key)}
            <div class="rv"><Logo slug={r.key} size={24} fallback={r.name} /><div><b>{r.name}</b><div class="rl">{reviewLine(r)}</div></div></div>
          {/each}
        </section>
      {/if}
      {#if month}
        <section class="card" aria-labelledby="month-h">
          <div class="ch">
            <h2 id="month-h">Last 30 days</h2>
            <a href="#/insights" onclick={(e) => { e.preventDefault(); go('insights') }}>Insights →</a>
          </div>
          <div class="big">{hrs(month.hours)}</div>
          {#each month.services.filter(s => s.hours > 0).slice(0, 5) as s (s.key)}
            <div class="svc">
              <Logo slug={s.key} size={24} fallback={s.name} />
              <div class="sb">
                <div class="sl"><span>{s.name}</span><span class="m">{hrs(s.hours)}</span></div>
                <div class="track"><div style:width="{(s.hours / top) * 100}%" style:background={serviceColor(s.key)}></div></div>
              </div>
            </div>
          {/each}
        </section>
      {/if}
    </aside>
  </div>
</div>

<style>
  .rv { display: flex; gap: 10px; align-items: flex-start; font-size: 14px; }
  .rl { color: var(--text-2); font-size: 13px; margin-top: 2px; }
  .content { padding: 36px 40px 56px; max-width: 1200px; width: 100%; margin: 0 auto; box-sizing: border-box; display: flex; flex-direction: column; gap: 36px; }
  .setup { display: flex; flex-direction: column; gap: 4px; padding: 20px 22px; border-radius: 16px; background: #0d1b19;
    border: 1px solid #17403a; text-decoration: none; color: #cdeae5; font-size: 14px; }
  .setup b { color: var(--accent); font-size: 18px; font-family: var(--display); }
  .cols { display: flex; flex-wrap: wrap; gap: 28px; }
  .main { flex: 999 1 460px; min-width: 0; }
  aside { flex: 1 1 300px; min-width: 0; display: flex; flex-direction: column; gap: 24px; }
  h2 { margin: 0; font-size: 18px; }
  .needs { padding: 20px; border-radius: 18px; background: #0c1a18; border: 1px solid #17403a; display: flex; flex-direction: column; gap: 12px; }
  .needs h2 { color: var(--accent); }
  .q { display: flex; flex-direction: column; gap: 6px; padding-top: 10px; border-top: 1px solid #2e2715; }
  .qt { font-size: 14px; font-weight: 600; }
  .why { font-size: 13px; color: #b9ae93; }
  .btns { display: flex; gap: 8px; margin-top: 2px; }
  .btns button { min-height: 36px; padding: 0 12px; border-radius: 9px; font-size: 13px; }
  .yes { border: 0; background: var(--accent); color: var(--surface-2); font-weight: 700; }
  .no { border: 1px solid #17403a; background: transparent; color: #cdeae5; font-weight: 600; }
  .card { padding: 20px; border-radius: 18px; background: var(--panel); border: 1px solid var(--panel-line); display: flex; flex-direction: column; gap: 14px; }
  .ch { display: flex; align-items: baseline; justify-content: space-between; }
  .ch a { font-size: 13px; font-weight: 600; text-decoration: none; }
  .big { font-family: var(--display); font-size: 44px; font-weight: 700; letter-spacing: -0.02em; }
  .svc { display: flex; align-items: center; gap: 10px; }
  .sb { flex: 1; display: flex; flex-direction: column; gap: 5px; }
  .sl { display: flex; justify-content: space-between; font-size: 13px; color: var(--text-2); }
  .m { color: var(--muted); }
  .track { height: 5px; border-radius: 3px; background: var(--line); }
  .track div { height: 100%; border-radius: 3px; }
  @media (max-width: 640px) { .content { padding: 24px 16px 40px; } }
</style>
