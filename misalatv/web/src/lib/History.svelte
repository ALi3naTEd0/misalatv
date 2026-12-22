<script lang="ts">
  import { onMount } from 'svelte'
  import type { Session } from './api'
  import { clock } from './clock.svelte'
  import { dateText, howLong, titleOf } from './format'
  import { byTitle } from './group'
  import Menu from './Menu.svelte'
  import TitleRow from './TitleRow.svelte'
  import { app, guesses, toIdentify } from './store.svelte'

  type Tab = 'all' | 'identify' | 'unsent' | 'sent' | 'hidden' | 'test'
  let tab = $state<Tab>((sessionStorage.getItem('history-tab') as Tab) || 'all')
  let q = $state('')

  onMount(() => {
    sessionStorage.removeItem('history-tab')
    const pick = () => { tab = (sessionStorage.getItem('history-tab') as Tab) || tab; sessionStorage.removeItem('history-tab') }
    addEventListener('history-tab', pick)
    return () => removeEventListener('history-tab', pick)
  })

  const sent = (s: Session) => s.items.length > 0 && s.items.every(it => {
    const d = Object.values(it.deliveries)
    return d.length > 0 && d.every(x => x.status === 'added' || x.status === 'skipped')
  })
  const groups: Record<Tab, (s: Session) => boolean> = {
    all: s => !s.hidden,
    identify: s => toIdentify([s]).length > 0 || guesses([s]).length > 0,
    unsent: s => !s.hidden && !s.open && s.items.length > 0 && !sent(s),
    sent: s => !s.hidden && sent(s),
    hidden: s => !!s.hidden,
    test: s => !s.hidden,
  }
  // devices in test mode: their sessions only here, apart from yours
  const testing = $derived(app.status?.devices.some(d => d.test) ?? false)
  const labels = $derived<[Tab, string][]>([['all', 'Everything'], ['identify', 'To identify'], 
    // nothing to send to: nothing sent or left to send
    ...(app.status?.sinks.length ? [['unsent', 'Not sent'], ['sent', 'Sent']] as [Tab, string][] : []), ['hidden', 'Hidden'],
    ...(testing || app.testHistory.length ? [['test', 'Test devices'] as [Tab, string]] : [])])
  const from = (t: Tab) => (t === 'test' ? app.testHistory : app.history)
  const counts = $derived(Object.fromEntries(labels.map(([t]) => [t, from(t).filter(groups[t]).length])) as Record<Tab, number>)

  const shown = $derived.by(() => {
    const needle = q.trim().toLowerCase()
    return from(tab).filter(groups[tab]).filter(s => !needle ||
      [titleOf(s), s.app.name, s.hint?.title, s.hint?.subtitle, ...s.items.map(i => i.episode_title)]
        .some(x => x?.toLowerCase().includes(needle)))
  })
  const dayKey = (d: Date) => d.toDateString()
  const days = $derived.by(() => {
    const now = new Date(clock.now), today = dayKey(now), yesterday = dayKey(new Date(now.getFullYear(), now.getMonth(), now.getDate() - 1))
    const by = new Map<string, Session[]>()
    for (const s of shown) { const k = dayKey(new Date(s.started_at)); by.set(k, [...(by.get(k) ?? []), s]) }
    return [...by].map(([k, rows]) => {
      const d = new Date(k), secs = rows.reduce((n, s) => n + s.played_secs, 0)
      return { k, name: k === today ? 'Today' : k === yesterday ? 'Yesterday' : dateText(d, { weekday: 'long' }),
        sub: `${dateText(d, { month: 'long', day: 'numeric' })} · ${howLong(secs)}`, titles: byTitle(rows) }
    })
  })
</script>

<div class="page">
  <h1>History</h1>
  <div class="bar">
    <div class="tabs" role="group" aria-label="Show">
      {#each labels as [t, label] (t)}
        {#if t === 'all' || t === tab || counts[t]}<button aria-pressed={tab === t} class:on={tab === t} onclick={() => (tab = t)}>{label}{#if t !== 'all'} <span>{counts[t]}</span>{/if}</button>{/if}
      {/each}
    </div>
    <div class="tools">
      <input type="search" bind:value={q} placeholder="Find in your history" aria-label="Find in your history" />
      <Menu text="Export">
        <a href="api/v1/export/letterboxd.csv" download><span>Movies for Letterboxd<small>CSV to import at letterboxd.com/import</small></span></a>
        <a href="api/v1/export/history.csv" download><span>Everything<small>Every session, with IDs and send status</small></span></a>
      </Menu>
    </div>
  </div>
  {#if tab === 'test'}
    <p class="lead">What plays on devices in test mode stays here: it is not sent to Trakt or Simkl, not shown on Discord and not counted in your stats. Settings → Your devices takes a device out of test mode.</p>
  {/if}

  {#each days as day (day.k)}
    <section>
      <div class="d"><h2>{day.name}</h2><span>{day.sub}</span></div>
      <div>{#each day.titles as t (t.key)}<TitleRow {t} />{/each}</div>
    </section>
  {:else}
    <p class="lead">{q ? 'Nothing matches.' : 'Nothing here.'}</p>
  {/each}
</div>

<style>
  .bar { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px 40px; margin-top: 26px; }
  .tools { display: flex; align-items: center; gap: 10px; }
  small { display: block; color: var(--muted); font-size: 13px; }
  .tools a { padding-top: 8px; padding-bottom: 8px; }
  section { display: grid; grid-template-columns: 200px minmax(0, 1fr); gap: 32px; margin-top: 60px; }
  .bar + section { margin-top: 40px; }
  .d { position: sticky; top: calc(var(--head) + 18px); align-self: start; }
  h2 { margin: 0; font-size: 30px; letter-spacing: -0.03em; line-height: 1.2; }
  .d span { color: var(--text-2); }
  @media (max-width: 860px) { section { grid-template-columns: minmax(0, 1fr); gap: 16px; margin-top: 44px; } .d { position: static; } }
  @media (max-width: 760px) { .tools { width: 100%; } .tools input { flex: 1; } }
</style>
