<script lang="ts">
  import { tick } from 'svelte'
  import { api, type Insights, type ServiceHours } from './api'
  import { hrs, money, reviewLine, shortDate, sinkName } from './format'
  import Logo from './Logo.svelte'
  import { slugFor } from './logos'
  import Still from './Still.svelte'
  import { app, openTitle, toast } from './store.svelte'

  let days = $state(30)
  let data = $state<Insights>()
  let error = $state('')

  $effect(() => {
    const d = days
    error = ''
    api.insights(d).then(r => { if (d === days) data = r }).catch(e => { if (d === days) error = (e as Error).message })
  })

  const periods: [number, string][] = [[7, 'Week'], [30, '30 days'], [365, 'Year']]
  const topWeek = $derived(data ? Math.max(...data.weeks.map(w => w.hours), 0.1) : 1)
  // each service by its share of the time; the small ones together
  const mix = $derived.by(() => {
    if (!data?.hours) return []
    const used = data.services.filter(s => s.hours > 0).sort((a, b) => b.hours - a.hours)
    const big = used.filter((s, i) => i < 6 && s.hours / data!.hours >= 0.03), rest = used.slice(big.length)
    const out = big.map(s => ({ key: s.key, name: s.name, hours: s.hours, of: '' }))
    if (rest.length) out.push({ key: '…', name: rest.length === 1 ? rest[0].name : 'Other', hours: rest.reduce((n, s) => n + s.hours, 0), of: rest.map(s => `${s.name} ${hrs(s.hours)}`).join(', ') })
    return out
  })
  const GREY = ['#f5f4f1', '#bdbcb8', '#8b8a85', '#605f5d', '#454447', '#333336', '#262629']
  const paid = $derived((data?.services.filter(s => s.price) ?? []).sort((a, b) => Number(a.free === 'library') - Number(b.free === 'library') || (a.per_hour ?? Infinity) - (b.per_hour ?? Infinity)))
  const topCost = $derived(Math.max(...paid.map(s => s.per_hour ?? 0), 0.01))
  const monthly = $derived.by(() => {
    const by: Record<string, number> = {}
    for (const s of paid) by[s.price!.currency] = (by[s.price!.currency] ?? 0) + s.price!.monthly
    return Object.entries(by).map(([c, v]) => money(v, c)).join(' + ')
  })
  const unpriced = $derived(data?.services.filter(s => !s.price && !s.free && !s.shared && s.hours > 0) ?? [])
  const span = $derived(days === 7 ? 'in the last week' : days === 30 ? 'in the last 30 days' : 'in the last year')
  const partialFirst = $derived(!!data?.first_seen && !!data.weeks.length && Date.parse(data.first_seen) > Date.parse(data.weeks[0].start))
  const count = (n: number, one: string, many = one + 's') => `${n} ${n === 1 ? one : many}`
  const review = $derived(Object.fromEntries((data?.review ?? []).map(r => [r.key, r])))

  // a price, changed where it shows
  let editing = $state('')
  let draft = $state('')
  let saving = false
  function edit(s: ServiceHours) { editing = s.key; draft = s.price ? String(s.price.amount) : '' }
  // once its value is in: what you type replaces it
  function focus(n: HTMLInputElement) { tick().then(() => { n.focus(); n.select() }) }
  async function save(s: ServiceHours) {
    if (editing !== s.key || saving) return
    const price = Number(draft.trim().replace(',', '.'))
    if (!draft.trim() || price === s.price?.amount) { editing = ''; return }
    if (!Number.isFinite(price) || price <= 0) { toast('Write the price as a number, like 299 or 9.99'); return }
    const currency = s.price?.currency ?? data!.currency, period = s.price?.period ?? 'month'
    saving = true
    try {
      await api.setPrice(s.key, price, currency, period)
      editing = ''
      const d = days, r = await api.insights(d)
      if (d === days) data = r
      toast(`Saved: ${s.name} ${money(price, currency)} a ${period}`)
    } catch (e) { toast(`Not saved: ${(e as Error).message}`) } finally { saving = false }
  }
  const VERDICT = { unused: 'Unused', little: 'Barely used', pricey: 'Costly' }
</script>

<div class="page">
  <h1>{data ? `${data.hours < 10 ? data.hours.toFixed(1) : Math.round(data.hours)} hours ${span}` : 'Insights'}</h1>
  {#if data}<p class="lead">{count(data.movies.n, 'film')} ({hrs(data.movies.hours)}) and {count(data.episodes.n, 'episode')} ({hrs(data.episodes.hours)}). {#if app.status?.sinks.length}{data.sent} sent to {app.status.sinks.map(sinkName).join(' and ')} by ID, nothing twice.{/if}</p>{/if}
  <div class="top">
    <div class="tabs" role="group" aria-label="Period">
      {#each periods as [d, label] (d)}<button aria-pressed={days === d} class:on={days === d} onclick={() => (days = d)}>{label}</button>{/each}
    </div>
    <a href="#/recap">Your {new Date().getFullYear()}</a>
  </div>

  {#if error}<p class="lead">{error}</p>{/if}
  {#if data}
    {#if mix.length}
      <div class="mix" aria-label="Hours by service">
        {#each mix as s, i (s.key)}<div style:flex-grow={s.hours} style:background={GREY[i]} style:color={i < 3 ? '#111' : 'var(--text)'} title={s.of || `${s.name}: ${hrs(s.hours)}`}><span>{s.name}</span><b>{hrs(s.hours)}</b></div>{/each}
      </div>
    {/if}

    <div class="two">
      <section aria-labelledby="cost-h">
        <h2 id="cost-h">What you pay</h2>
        {#if paid.length}
          <p class="sum"><b>{monthly}</b> a month for {count(paid.length, 'service')}</p>
        {:else}<p class="q">Add what you pay for each service to see what an hour of it costs you.</p>{/if}
        {#each [...paid, ...unpriced] as s (s.key)}
          {@const r = review[s.key]}
          <div class="cost">
            <span class="logo" aria-hidden="true"><Logo slug={slugFor(s.key, s.name)} size={36} fallback={s.name} /></span>
            <div class="who">
              <b>{s.plan ?? s.name}</b>{#if r}<span class="tag" title={reviewLine(r)}>{VERDICT[r.verdict]}</span>{/if}
              {#if editing === s.key}
                <form onsubmit={(e) => { e.preventDefault(); save(s) }}>
                  <input use:focus bind:value={draft} inputmode="decimal" placeholder="0.00" aria-label="{s.name}: price in {s.price?.currency ?? data.currency}"
                    onblur={() => save(s)} onkeydown={(e) => { if (e.key === 'Escape') editing = '' }} />
                  {s.price?.currency ?? data.currency} a {s.price?.period ?? 'month'}
                </form>
              {:else}
                <button class="price" onclick={() => edit(s)} aria-label={s.price ? `${s.name}: ${money(s.price.amount, s.price.currency)} a ${s.price.period}, change` : `${s.name}: set price`}>{s.price ? `${money(s.price.amount, s.price.currency)} a ${s.price.period}` : 'Set price'}</button>
              {/if}
            </div>
            <i style:width="{((s.per_hour ?? 0) / topCost) * 100}%"></i>
            <div class="r">{#if s.per_hour !== undefined}<b>{money(s.per_hour, s.price!.currency)}</b><span>an hour</span>{:else if s.price}<span class="none">Not watched</span>{:else}<span>{hrs(s.hours)}</span>{/if}</div>
          </div>
        {/each}
        <a class="ghost" href="#/services">All services</a>
      </section>

      <section aria-labelledby="wk-h">
        <h2 id="wk-h">Week by week</h2>
        <div class="weeks">
          {#each data.weeks.slice(-8) as w, i (w.start)}
            <div><span>{hrs(w.hours)}</span><i class:now={i === data.weeks.slice(-8).length - 1} style:height="{Math.max(3, (w.hours / topWeek) * 150)}px"></i><small>{shortDate(w.start)}</small></div>
          {/each}
        </div>
        {#if partialFirst}<p class="s">History starts {shortDate(data.first_seen!)}, so the first week is partial.</p>{/if}
      </section>
    </div>

    {#if data.top_shows.length}
      <section class="most" aria-labelledby="top-h">
        <div class="sh"><h2 id="top-h">Most watched</h2></div>
        <div class="five">
          {#each data.top_shows.slice(0, 5) as t (t.tmdb)}
            <button onclick={() => openTitle({ kind: 'tv', tmdb: t.tmdb, title: t.title, poster: t.poster })}>
              <Still kind="show" tmdb={t.tmdb} poster={t.poster} title={t.title} />
              <b>{t.title}</b><span>{hrs(t.hours)} · {count(t.episodes, 'episode')}</span>
            </button>
          {/each}
        </div>
      </section>
    {/if}
  {/if}
</div>

<style>
  h1 { text-wrap: balance; }
  .top { display: flex; align-items: center; justify-content: space-between; gap: 20px; margin-top: 18px; }
  .top a { color: var(--text-2); }
  .mix { display: flex; gap: 3px; height: 150px; margin-top: 34px; }
  .mix div { flex: 1 1 0; display: flex; flex-direction: column; justify-content: space-between; min-width: 104px; padding: 15px 12px; border-radius: 4px; overflow: hidden; font-size: 14px; white-space: nowrap; }
  .mix b { font-size: 22px; font-weight: 600; letter-spacing: -0.02em; }
  .two { display: grid; grid-template-columns: 1.15fr 1fr; gap: clamp(40px, 7vw, 110px); margin-top: 80px; }
  h2 { margin: 0; font-size: 20px; }
  .q { margin: 6px 0 0; color: var(--text-2); }
  .s, small { color: var(--muted); font-size: 13px; }
  .sum { margin: 10px 0 22px; color: var(--text-2); }
  .sum b { margin-right: 4px; color: var(--text); font-size: 34px; font-weight: 600; letter-spacing: -0.03em; font-variant-numeric: tabular-nums; }
  .cost { display: grid; grid-template-columns: 38px 168px minmax(0, 1fr) 92px; align-items: center; gap: 16px; min-height: 72px; border-top: 1px solid var(--line); }
  .q + .cost { margin-top: 22px; }
  .logo { display: flex; justify-content: center; }
  .who { min-width: 0; }
  .who b, .r b { font-weight: 600; }
  .tag { margin-left: 8px; padding: 1px 7px; border: 1px solid var(--line-2); border-radius: 5px; color: var(--warn); font-size: 12px; white-space: nowrap; }
  .price { display: block; margin: 0 -6px; padding: 2px 6px; border: 0; border-radius: 6px; background: none; color: var(--text-2); font-size: 14px; text-decoration: underline; text-decoration-color: var(--line-2); text-underline-offset: 4px; }
  .price:hover { background: rgba(255, 255, 255, 0.09); color: var(--text); }
  form { display: flex; align-items: center; gap: 6px; margin-left: -6px; color: var(--text-2); font-size: 14px; white-space: nowrap; }
  form input { width: 70px; min-width: 0; min-height: 0; padding: 2px 6px; font-size: 14px; }
  .cost i { height: 3px; border-radius: 3px; background: var(--text); }
  .r { text-align: right; font-variant-numeric: tabular-nums; }
  .r span { display: block; color: var(--muted); font-size: 13px; }
  .r .none { color: var(--warn); }
  .ghost { margin-top: 22px; }
  .weeks { display: flex; align-items: flex-end; gap: 12px; height: 212px; margin-top: 28px; }
  .weeks div { flex: 1; min-width: 0; text-align: center; white-space: nowrap; font-variant-numeric: tabular-nums; }
  .weeks span { font-size: 14px; }
  .weeks i { display: block; margin: 8px 0; border-radius: 4px 4px 0 0; background: #3b3b3f; }
  .weeks i.now { background: var(--live); }
  .most { margin-top: 80px; }
  .five { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); gap: 20px; }
  .five button { padding: 0; border: 0; background: none; color: inherit; text-align: left; }
  .five b { display: block; margin-top: 12px; font-weight: 600; }
  .five span { color: var(--text-2); font-size: 14px; }
  @media (max-width: 900px) {
    .mix { flex-direction: column; height: auto; }
    .mix div { flex: none; flex-direction: row; align-items: center; padding: 11px 16px; }
    .mix b { font-size: 16px; }
  }
  @media (max-width: 760px) {
    .two { grid-template-columns: minmax(0, 1fr); gap: 56px; margin-top: 56px; }
    .cost { grid-template-columns: 38px minmax(0, 1fr) auto; gap: 14px; }
    .cost i { display: none; }
    .price { padding: 6px; }
    form input { font-size: 16px; }
    .most { margin-top: 56px; }
    .five { display: flex; overflow-x: auto; margin-right: calc(-1 * var(--side)); }
    .five button { flex: 0 0 220px; }
    .weeks { gap: 6px; }
  }
</style>
