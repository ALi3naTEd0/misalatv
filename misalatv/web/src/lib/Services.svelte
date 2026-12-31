<script lang="ts">
  import { onMount } from 'svelte'
  import { api, type ServiceRow, type Services } from './api'
  import { hrs, money } from './format'
  import Logo from './Logo.svelte'
  import { toast } from './store.svelte'

  const CURRENCIES = [['MXN', 'Mexican peso'], ['USD', 'US dollar'], ['EUR', 'Euro'], ['COP', 'Colombian peso'],
    ['ARS', 'Argentine peso'], ['CLP', 'Chilean peso'], ['BRL', 'Brazilian real'], ['GBP', 'Pound sterling'], ['CAD', 'Canadian dollar'],
    ['PEN', 'Peruvian sol'], ['AUD', 'Australian dollar'], ['INR', 'Indian rupee'], ['JPY', 'Japanese yen'], ['CHF', 'Swiss franc'],
    ['SEK', 'Swedish krona'], ['NOK', 'Norwegian krone'], ['DKK', 'Danish krone'], ['PLN', 'Polish złoty']]

  let data = $state<Services>()
  let drafts = $state<Record<string, { price: string; currency: string; period: string; open?: boolean }>>({})
  let adding = $state('')
  let profiles = $state<Record<string, string>>({})

  onMount(load)
  async function load() {
    try { apply(await api.services()) } catch (e) { toast((e as Error).message) }
  }
  function apply(d: Services) {
    data = d
    for (const s of d.services) {
      profiles[s.key] = s.profile ?? ''
      drafts[s.key] = { price: s.price ? String(s.price.amount) : drafts[s.key]?.price ?? '', currency: s.price?.currency ?? d.currency,
        period: s.price?.period ?? 'month', open: drafts[s.key]?.open }
    }
  }
  async function save(s: ServiceRow) {
    const d = drafts[s.key]
    const price = d.price.trim() === '' ? 0 : Number(d.price.replace(',', '.'))
    if (!Number.isFinite(price) || price < 0) { toast('Write the price as a number, like 299 or 9.99'); return }
    if ((s.price?.amount ?? 0) === price && (s.price?.currency ?? d.currency) === d.currency && (s.price?.period ?? 'month') === d.period) return
    try {
      apply(await api.setPrice(s.key, price, d.currency, d.period))
      toast(price ? `Saved: ${s.name} ${money(price, d.currency)} a ${d.period}` : `${s.name}: price removed`)
    } catch (e) { toast(`Not saved: ${(e as Error).message}`) }
  }
  async function setShared(s: ServiceRow, shared: boolean) {
    try {
      apply(await api.setShared(s.key, shared))
      if (!shared) drafts[s.key].open = true
      toast(shared ? `${s.name}: shared with you, no cost` : `${s.name}: set what you pay`)
    } catch (e) { toast(`Not saved: ${(e as Error).message}`) }
  }
  // a plan bought once (Plex Pass): yours, with nothing to pay any more
  async function setLifetime(s: ServiceRow, lifetime: boolean) {
    try {
      apply(await api.setLifetime(s.key, lifetime))
      drafts[s.key].open = !lifetime
      toast(lifetime ? `${s.plan}: yours for life, no monthly cost` : `${s.plan}: set what you pay`)
    } catch (e) { toast(`Not saved: ${(e as Error).message}`) }
  }
  async function saveProfile(s: ServiceRow) {
    const v = (profiles[s.key] ?? '').trim()
    if (v === (s.profile ?? '')) return
    try {
      await api.setProfile(s.key, v)
      toast(v ? `${s.name}: profile ${v}` : `${s.name}: profile cleared`)
      load()
    } catch (e) { toast(`Not saved: ${(e as Error).message}`) }
  }
  async function setCurrency(c: string) {
    if (!data) return
    try { await api.setCurrency(c); data.currency = c; for (const k in drafts) if (!data.services.find(s => s.key === k)?.price) drafts[k].currency = c }
    catch (e) { toast((e as Error).message) }
  }
  async function add() {
    const name = adding.trim()
    if (!name || !data) return
    try {
      const before = new Set(data.services.map(x => x.key))
      apply(await api.addService(name))
      const fresh = data!.services.find(x => !before.has(x.key))
      if (fresh) drafts[fresh.key].open = true
      toast(fresh ? `Added ${fresh.name}: set its price` : `${name} is already in the list`)
      adding = ''
    } catch (e) { toast(`Not added: ${(e as Error).message}`) }
  }
  async function remove(s: ServiceRow) {
    try { apply(await api.removeService(s.key)); toast(`Removed ${s.name}`) }
    catch (e) { toast(`Not removed: ${(e as Error).message}`) }
  }


  const paid = $derived(data?.services.filter(s => s.price) ?? [])
  const totals = $derived.by(() => {
    const by: Record<string, number> = {}
    for (const s of paid) by[s.price!.currency] = (by[s.price!.currency] ?? 0) + s.price!.monthly
    return Object.entries(by)
  })
  const avg = $derived.by(() => {
    if (totals.length !== 1) return undefined
    const h = paid.reduce((n, s) => n + s.hours, 0)
    return h > 0 ? money((totals[0][1] * 30 / 30.4) / h, totals[0][0]) : undefined
  })
  const barely = $derived([...paid].sort((a, b) => a.hours - b.hours)[0])
  // your own films and shows apart from what you stream
  const groups = $derived([
    { name: 'Streaming', rows: data?.services.filter(s => s.free !== 'library') ?? [] },
    { name: 'Your libraries', rows: data?.services.filter(s => s.free === 'library') ?? [] },
  ].filter((g, i) => !i || g.rows.length))
  const freeLabel = { library: 'No cost', free: 'Free', ads: 'Free with ads' } as Record<string, string>
</script>

<div class="page">
  <header>
    <div>
      <h1>What you pay</h1>
      <p class="lead">So misala.tv can tell you what each hour really costs. It stays on this computer.</p>
    </div>
    {#if data}
      <label class="cur">New prices in
        <select value={data.currency} onchange={(e) => setCurrency(e.currentTarget.value)} aria-label="Currency for new prices">
          {#each CURRENCIES as [c, n] (c)}<option value={c}>{c} · {n}</option>{/each}
        </select>
      </label>
    {/if}
  </header>

  {#if data}
    <section class="sum" aria-label="Summary">
      <div class="k">
        <div class="kl">You pay a month</div>
        <div class="kv">{totals.length ? totals.map(([c, v]) => money(v, c)).join(' + ') : '—'}</div>
        <div class="ks">{paid.length} paid service{paid.length === 1 ? '' : 's'}</div>
      </div>
      <div class="k">
        <div class="kl">Per hour watched</div>
        <div class="kv">{avg ?? '—'}</div>
        <div class="ks">{totals.length > 1 ? 'prices in different currencies' : 'on paid services, last 30 days'}</div>
      </div>
      <div class="k">
        <div class="kl">Least used</div>
        <div class="kv">{barely?.name ?? '—'}</div>
        <div class="ks">{barely ? `${hrs(barely.hours)} in 30 days` : 'set your prices to see it'}</div>
      </div>
    </section>

    <section class="table" aria-label="Your services">
      {#each groups as g, i (g.name)}
      <h2 class="gh">{g.name}</h2>
      <div class="th">
        <span>{i ? 'App' : 'Service'}</span><span>Price</span><span>Currency</span><span>Every</span><span>Watched</span><span>Per hour</span>
      </div>
      {#each g.rows as s (s.key)}
        {@const d = drafts[s.key]}
        <div class="tr">
          <div class="svc">
            <Logo slug={s.key} size={30} fallback={s.name} />
            <div class="si">
              <div class="sn">{s.name}</div>
              <div class="sd">{s.devices.length ? `On ${s.devices.join(', ')}` : 'Added by you'}
                {#if s.added && !s.devices.length}· <button class="link rm" onclick={() => remove(s)}>Remove</button>{/if}
                {#if !s.free && !s.shared}· <button class="link" title="Someone else pays and you use it with your own profile" onclick={() => setShared(s, true)}>Shared with me</button>{/if}
                {#if s.plan && s.price}· {s.plan}{:else if s.plan && d?.open}· {s.plan}{#if s.free === 'library'}{' · '}<button class="link" onclick={() => setLifetime(s, true)}>Mine is for life</button>{/if} · <button class="link" onclick={() => (d.open = false)}>I don't pay for it</button>{/if}</div>
              <label class="prof" title={s.profile_from === 'netflix' ? 'Read from your Netflix connection. Type another name to change it.' : 'Which profile you use on this service'}>
                <svg width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" aria-hidden="true"><circle cx="12" cy="8" r="4"/><path d="M4 21a8 8 0 0 1 16 0"/></svg>
                <input aria-label="{s.name} profile" placeholder="Your profile" bind:value={profiles[s.key]}
                  onchange={() => saveProfile(s)} onkeydown={(e) => e.key === 'Enter' && e.currentTarget.blur()} />
                {#if s.profile_from === 'netflix' && profiles[s.key] === s.profile}<span class="auto">from Netflix</span>{/if}
              </label>
            </div>
          </div>
          {#if s.shared && !d?.open}
            <span class="free">Shared with you · no cost · <button class="link" onclick={() => setShared(s, false)}>I pay for it</button></span>
            <span></span><span></span>
          {:else if s.lifetime && s.plan && !d?.open}
            <span class="free"><b>{s.plan}</b> for life · no monthly cost · <button class="link" onclick={() => setLifetime(s, false)}>Change</button></span>
            <span></span><span></span>
          {:else if s.free && !s.price && !d?.open}
            <span class="free">{freeLabel[s.free]}{#if s.plan}{' · '}<button class="link" onclick={() => (d.open = true)}>I pay for {s.plan}</button>{/if}</span>
            <span></span><span></span>
          {:else if d}
            <input aria-label="{s.name} price" placeholder="0.00" inputmode="decimal" bind:value={d.price} onchange={() => save(s)} />
            <select aria-label="{s.name} currency" bind:value={d.currency} onchange={() => d.price && save(s)}>
              {#each CURRENCIES as [c] (c)}<option value={c}>{c}</option>{/each}
            </select>
            <select aria-label="{s.name} billing" bind:value={d.period} onchange={() => d.price && save(s)}>
              <option value="month">Month</option><option value="year">Year</option>
            </select>
          {/if}
          <span class="h">{hrs(s.hours)}</span>
          <span class="per" class:muted={s.per_hour === undefined}>
            {#if s.per_hour !== undefined && s.price}{money(s.per_hour, s.price.currency)}{:else if s.price}not watched{:else if (s.free || s.shared) && !d?.open}—{:else}set a price{/if}
          </span>
        </div>
      {/each}
      {#if !i}
      <div class="foot">
        <form onsubmit={(e) => { e.preventDefault(); add() }}>
          <input bind:value={adding} placeholder="Another service you pay for" aria-label="Service name" />
          <button type="submit" disabled={!adding.trim()}>+ Add</button>
        </form>
        <span>Services show up here by themselves when misala.tv sees them on your TV.</span>
      </div>
      {/if}
      {/each}
    </section>
  {:else}
    <!-- loading: the page's shape, so it does not jump -->
    <div class="skeleton" aria-busy="true" aria-label="Loading your services">
      <div class="sk-cards">{#each [1, 2, 3] as i (i)}<div class="sk"></div>{/each}</div>
      {#each [1, 2, 3, 4, 5] as i (i)}<div class="sk row"></div>{/each}
    </div>
  {/if}
</div>

<style>
  header { display: flex; flex-wrap: wrap; align-items: flex-end; justify-content: space-between; gap: 20px; }
  .cur { display: flex; align-items: center; gap: 12px; font-size: 14px; color: var(--text-2); }
  .sum { display: flex; flex-wrap: wrap; gap: 28px 80px; margin: 48px 0 44px; }
  .kl, .ks, .sd { font-size: 13px; color: var(--muted); }
  .kv { font-size: 30px; font-weight: 600; letter-spacing: -0.03em; }
  .table { container-type: inline-size; }
  .th, .tr { display: grid; grid-template-columns: minmax(0, 1.5fr) 120px 104px 112px 80px minmax(0, 0.7fr); gap: 14px; align-items: center; padding: 16px 0; border-bottom: 1px solid var(--line); }
  .th { padding: 0 0 10px; font-size: 13px; color: var(--muted); }
  .gh { margin: 44px 0 18px; font-size: 20px; }
  .th span:last-child, .per { text-align: right; }
  .tr input, .tr select { width: 100%; }
  .svc { display: flex; align-items: center; gap: 18px; min-width: 0; }
  .svc > :global(:first-child) { flex: 0 0 40px; }
  .si { min-width: 0; flex: 1; }
  .sn { font-weight: 600; }
  .prof { display: flex; align-items: center; gap: 6px; max-width: 240px; color: var(--muted); }
  .prof input { min-height: 30px; padding: 0 6px; border-radius: 6px; background: none; font-size: 13px; }
  .prof input:hover, .prof input:focus { background: rgba(255, 255, 255, 0.08); }
  .prof .auto { font-size: 13px; white-space: nowrap; }
  .free { font-size: 14px; color: var(--muted); white-space: nowrap; }
  .free b { color: var(--text); font-weight: 600; }
  .link { padding: 0; border: 0; background: none; color: var(--text-2); font-size: 13px; text-decoration: underline; text-decoration-color: var(--line-2); text-underline-offset: 3px; }
  .link:hover { color: var(--text); }
  .h { font-size: 14px; color: var(--text-2); font-variant-numeric: tabular-nums; }
  .per { font-weight: 600; font-variant-numeric: tabular-nums; }
  .per.muted { color: var(--muted); font-weight: 400; font-size: 14px; }
  .foot { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 14px; padding: 22px 0; }
  .foot form { display: flex; gap: 8px; flex: 0 1 420px; }
  .foot input { flex: 1; }
  .foot button { min-height: 42px; padding: 0 18px; border: 0; border-radius: 999px; background: rgba(255, 255, 255, 0.11); color: var(--text); font-weight: 600; font-size: 14px; white-space: nowrap; }
  .foot span { font-size: 13px; color: var(--muted); }
  @container (max-width: 760px) {
    .th { display: none; }
    .tr { grid-template-columns: 1fr 1fr 1fr; }
    .svc { grid-column: 1 / -1; }
    .h::before { content: 'Watched '; color: var(--muted); }
    .per { grid-column: 2 / -1; }
  }
  .skeleton { display: grid; gap: 10px; margin-top: 48px; }
  .sk-cards { display: grid; grid-template-columns: repeat(3, 1fr); gap: 14px; margin-bottom: 20px; }
  .sk { height: 72px; border-radius: 8px; background: #141416; }
</style>
