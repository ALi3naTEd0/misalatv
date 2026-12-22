<script lang="ts">
  // One sitting: when, on what, how it looked, where it was sent, and what can be done with it.
  import { autoBusy, autoIdentify, confirmGuess, identify, markFinished, notMine, setHidden } from './actions.svelte'
  import type { Session } from './api'
  import { current, deliveryWord, howLong, sinkName, time } from './format'
  import Menu from './Menu.svelte'
  import QualityChips from './QualityChips.svelte'
  import { app, linked, maybeFinished } from './store.svelte'

  let { s }: { s: Session } = $props()
  const it = $derived(current(s))
  const guess = $derived(s.items.find(i => i.guessed))
  const eps = $derived(s.items.filter(i => i.kind === 'episode'))
  const name = $derived(!it ? s.hint?.subtitle || s.hint?.title || 'Not identified'
    : it.kind === 'movie' ? it.title : eps.map(i => i.episode_title || `Episode ${i.episode}`).join(' · '))

  function note(): { text: string; warn?: boolean } | undefined {
    if (s.hidden === 'short') return { text: 'Hidden: shorter than this app counts' }
    if (s.hidden === 'ignored') return { text: 'Hidden by you' }
    if (guess?.kind === 'movie') return { text: `Several films are called that. ${guess.title}${guess.year ? ` (${guess.year})` : ''} is a guess: confirm it to send it.`, warn: true }
    if (guess) return { text: `Season ${guess.season}, episode ${guess.episode} is a guess from your progress: confirm it to send it.`, warn: true }
    if (s.not_in_profile) return { text: `Not in your ${s.not_in_profile} profile: probably someone else's.`, warn: true }
    if (!s.items.length && s.hint?.title) return { text: `The app said “${s.hint.title}”${s.hint.subtitle ? ` · ${s.hint.subtitle}` : ''}`, warn: true }
    if (!s.items.length) return { text: 'The app did not say what it was', warn: true }
    // why it was not sent, once per distinct reason ("Watched 46%…" is the same for Trakt and Simkl)
    const why = new Map<string, string[]>()
    for (const [k, d] of s.items.flatMap(i => Object.entries(i.deliveries))) {
      if (!d.error || d.status === 'added' || d.status === 'skipped') continue
      why.set(d.error, [...new Set([...(why.get(d.error) ?? []), sinkName(k)])])
    }
    if (why.size === 1) return { text: [...why.keys()][0] }
    if (why.size > 1) return { text: [...why].map(([e, ks]) => `${ks.join(', ')}: ${e}`).join(' · ') }
    if (eps.length > 1) return { text: `${eps.length} episodes in one sitting` }
  }
  const n = $derived(note())
  const sends = $derived(s.items.length ? (app.status?.sinks ?? []).map(k => {
    const all = s.items.map(i => i.deliveries[k]).filter(Boolean)
    const d = all.find(x => x.status !== 'added' && x.status !== 'skipped') ?? all[0]
    return { k, word: s.open ? '…' : d ? deliveryWord(d.status, d.error) : '—', bad: d?.status === 'error' || d?.status === 'not_found' }
  }) : [])
  const unfinished = $derived(!!it && !s.hidden && !s.open && Object.values(it.deliveries ?? {}).some(d => d.status === 'pending' && /^(Watched|Played) \d+/.test(d.error ?? '')))
  const maybe = $derived(maybeFinished([s]).length > 0)
</script>

<div class="line">
  <span class="e">{eps.map(i => `E${i.episode}`).join(', ')}</span>
  <div class="t">
    <span class="nm">{name}</span>
    <span class="m">{s.app.name}{s.device.name !== s.app.name ? ` on ${s.device.name}` : ''}{#if s.quality?.label}&ensp;<QualityChips q={s.quality} small />{/if}{#each sends as d (d.k)}&ensp;<span class:bad={d.bad}>{sinkName(d.k)} {d.word}</span>{/each}</span>
    {#if n}<span class="m" class:bad={n.warn}>{n.text}</span>{/if}
    {#if maybe}<span class="acts"><button class="ghost" onclick={() => markFinished(s)}>I finished it</button></span>{/if}
    {#if !s.hidden && !s.open && app.status?.identify}
      {#if guess}<span class="acts"><button class="ghost" onclick={() => confirmGuess(s)}>Yes, send it</button><button class="ghost" onclick={() => identify(s)}>Change</button></span>
      {:else if s.not_in_profile}<span class="acts"><button class="ghost" onclick={() => notMine(s)}>Not mine</button><button class="ghost" onclick={() => identify(s)}>It was me</button></span>
      {:else if !it}<span class="acts"><button class="ghost" onclick={() => identify(s)}>Identify</button><button class="ghost" disabled={autoBusy[s.id]} onclick={() => autoIdentify(s)}>{autoBusy[s.id] ? 'Asking…' : 'Try again'}</button></span>{/if}
    {/if}
  </div>
  <span class="w">{time(s.started_at)}<small>{s.open ? 'playing' : howLong(s.played_secs)}</small></span>
  <Menu label="More actions">
    {#if app.status?.identify}<button onclick={() => identify(s)}>{it ? 'Change what it was' : 'Identify'}</button>{/if}
    {#if app.status?.identify && !it}<button onclick={() => autoIdentify(s)}>Identify automatically</button>{/if}
    {#if unfinished}<button onclick={() => markFinished(s)}>I finished it</button>{/if}
    {#if s.hidden}<button onclick={() => setHidden(s, false)}>Show in history</button>
    {:else}<button onclick={() => setHidden(s, true)}>Hide</button><button onclick={() => notMine(s)}>Not mine (someone else watched)</button>{/if}
    {#if it && linked(it.links).length}<hr />{#each linked(it.links) as l (l.site)}<a href={l.url} target="_blank" rel="noopener noreferrer">Open on {l.name}</a>{/each}{/if}
  </Menu>
</div>

<style>
  .line { display: grid; grid-template-columns: 52px minmax(0, 1fr) auto 40px; gap: 6px 16px; align-items: start; padding: 9px 0; }
  .e { color: var(--muted); font-variant-numeric: tabular-nums; }
  .t { display: grid; gap: 2px; }
  .nm { color: var(--text-2); }
  .m, small { color: var(--muted); font-size: 13px; }
  .m span { white-space: nowrap; }
  .bad { color: var(--warn); }
  .w { text-align: right; color: var(--text-2); font-size: 14px; font-variant-numeric: tabular-nums; white-space: nowrap; }
  small { display: block; }
  .acts { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 8px; }
  .acts button { min-height: 36px; padding: 0 14px; font-size: 13px; }
  @media (max-width: 760px) { .line { grid-template-columns: 34px minmax(0, 1fr) auto 32px; column-gap: 10px; } }
</style>
