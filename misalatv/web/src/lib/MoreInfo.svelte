<script lang="ts">
  // What a title says of itself, that turns over to "More info": who made it,
  // who is in it and what it is. Asked for only when wanted.
  import { tick, type Snippet } from 'svelte'
  import { api, type Facts } from './api'
  import { howLong } from './format'
  import { country } from './queue.svelte'

  let { kind, tmdb, title, open = $bindable(false), children }: { kind: 'movie' | 'show'; tmdb: number; title: string; open?: boolean; children: Snippet } = $props()
  let facts = $state<Facts>()
  let failed = $state('')
  let side = $state<HTMLElement>()
  let button = $state<HTMLButtonElement>()
  let turning = false
  let asking = 0
  let wanted = ''
  $effect(() => { void kind; void tmdb; asking++; wanted = ''; open = false; facts = undefined; failed = '' })

  async function ask() {
    const key = `${kind}:${tmdb}`
    if (facts || (wanted === key && !failed)) return
    wanted = key
    const my = ++asking
    failed = ''
    try {
      const f = await api.facts(kind, tmdb)
      if (my === asking) facts = f
    } catch (e) { if (my === asking) failed = (e as Error).message }
  }

  // Half a turn until it is edge on, the other side goes in, and the rest of
  // the turn. What is under it stays where it is.
  async function turn() {
    if (turning) return
    turning = true
    const back = open ? -1 : 1
    if (!open) ask()
    const still = matchMedia('(prefers-reduced-motion: reduce)').matches
    const half = (from: number, to: number, easing: string) =>
      still ? undefined : side?.animate({ transform: [`rotateY(${from}deg)`, `rotateY(${to}deg)`], opacity: [from ? 0.3 : 1, to ? 0.3 : 1] }, { duration: 230, easing, fill: 'forwards' })
    const out = half(0, 90 * back, 'ease-in')
    await out?.finished.catch(() => {})
    open = !open
    if (open) ask()
    await tick()
    const rest = half(-90 * back, 0, 'cubic-bezier(.2, .7, .3, 1)')
    out?.cancel()
    button?.focus({ preventScroll: true })
    await rest?.finished.catch(() => {})
    rest?.cancel()
    turning = false
  }

  const langs = new Intl.DisplayNames(['en'], { type: 'language' })
  const language = (c: string) => { try { return langs.of(c) ?? c } catch { return c } }
  const day = (d: string) => new Date(`${d}T12:00:00`).toLocaleDateString('en', { year: 'numeric', month: 'long', day: 'numeric' })
  const many = (n: number, w: string) => `${n} ${w}${n === 1 ? '' : 's'}`
  const rows = $derived.by(() => {
    const f = facts
    if (!f) return []
    return ([
      ['Created by', f.creators?.join(', ')],
      ['Directed by', f.directors?.join(', ')],
      ['Written by', f.writers?.join(', ')],
      ['Genre', f.genres?.join(', ')],
      ['Length', f.runtime_min ? howLong(f.runtime_min * 60) : f.episodes ? `${many(f.seasons ?? 0, 'season')}, ${many(f.episodes, 'episode')}${f.ended ? ', ended' : ''}` : ''],
      [kind === 'movie' ? 'Released' : 'First aired', f.released ? day(f.released) : ''],
      ['Network', f.networks?.join(', ')],
      ['From', f.countries?.map(country).join(', ')],
      ['Language', f.language ? language(f.language) : ''],
      ['Original title', f.original_title],
      ['Age rating', f.rated],
      ['TMDB rating', f.rating ? `${f.rating.toFixed(1)} out of 10` : ''],
    ] as [string, string | undefined][]).filter(r => r[1])
  })
</script>

<div class="flip"><div class="side" bind:this={side}>
{#if !open}
  {@render children()}
{:else}
  <div class="info">
    <h2>{title}</h2>
    {#if facts?.overview}<p class="about">{facts.overview}</p>{/if}
    {#if failed}<p>Could not look it up: {failed}</p>
    {:else if !facts}<p>Looking it up…</p>
    {:else}
      {#if rows.length}
        <dl>{#each rows as [k, v] (k)}<div><dt>{k}</dt><dd>{v}</dd></div>{/each}</dl>
      {/if}
      {#if facts.cast?.length}
        <ul aria-label="Cast">
          {#each facts.cast as p, i (i)}
            <li>{#if p.photo}<img src={p.photo} alt="" loading="lazy" />{:else}<i aria-hidden="true">{p.name.slice(0, 1)}</i>{/if}
              <span><b>{p.name}</b>{#if p.role}<small>{p.role}</small>{/if}</span></li>
          {/each}
        </ul>
      {/if}
      {#if !rows.length && !facts.cast?.length}<p>TMDB has no details of this one yet.</p>
      {:else if !facts.cast?.length}<p class="none">TMDB does not list its cast yet.</p>{/if}
    {/if}
  </div>
{/if}
<button class="toggle" type="button" bind:this={button} onpointerenter={ask} onclick={turn}>{open ? 'Back' : 'More info'}</button>
</div></div>

<style>
  .flip { perspective: 2400px; }
  .side { width: min(900px, 100%); }
  .toggle { display: block; margin: 2px 0 0; padding: 4px 0; border: 0; background: none; color: var(--text); font-size: 13px; font-weight: 500; }
  .toggle:hover { text-decoration: underline; text-underline-offset: 3px; }
  .info { margin: 0 0 12px; font-size: 14px; }
  h2 { margin: 0 0 10px; font-size: clamp(22px, 2.4vw, 30px); text-wrap: balance; }
  p { margin: 0; color: var(--text-2); }
  .about { max-width: 78ch; margin: 0 0 22px; font-size: 15px; line-height: 1.55; text-wrap: pretty; }
  .none { margin-top: 18px; }
  dl { display: grid; grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); gap: 14px 28px; margin: 0; }
  dt { color: var(--text-2); font-size: 13px; }
  dd { margin: 1px 0 0; font-weight: 500; overflow-wrap: anywhere; }
  ul { display: grid; grid-template-columns: repeat(auto-fill, minmax(200px, 1fr)); gap: 14px 28px; margin: 22px 0 0; padding: 0; list-style: none; }
  li { display: flex; align-items: center; gap: 12px; min-width: 0; }
  li img, li i { flex: none; width: 44px; height: 44px; border-radius: 50%; object-fit: cover; object-position: center 20%; background: var(--track); }
  li i { display: grid; place-items: center; color: var(--text-2); font-style: normal; }
  li span { min-width: 0; display: grid; }
  li b { font-weight: 500; }
  li b, small { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  small { color: var(--text-2); font-size: 13px; }
  @media (max-width: 760px) { dl, ul { grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 14px 18px; } li { gap: 10px; } li img, li i { width: 36px; height: 36px; } li b, small { white-space: normal; } }
</style>
