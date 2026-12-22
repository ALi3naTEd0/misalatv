<script lang="ts">
  // A title and what was watched of it: one line, that opens to each sitting.
  import { howLong, sinkName } from './format'
  import { sentOf, whatOf, type Title } from './group'
  import SessionLine from './SessionLine.svelte'
  import Stars from './Stars.svelte'
  import Still from './Still.svelte'
  import { app, needsYou } from './store.svelte'

  let { t }: { t: Title } = $props()
  let open = $state(false)
  const live = $derived(t.sessions.some(s => s.open))
  const look = $derived(needsYou(t.sessions).length > 0)
  // where it went, in sight without opening it
  const sends = $derived((app.status?.sinks ?? []).flatMap(k => { const d = sentOf(t, k); return d ? [{ k, ...d }] : [] }))
  const sure = $derived(!!t.kind && !!t.tmdb && !live && !t.sessions.some(s => s.items.some(i => i.guessed)))
</script>

<details bind:open>
  <summary>
    <Still kind={t.kind} tmdb={t.tmdb} poster={t.poster} title={t.title} size="w300" />
    <span class="x"><b>{t.title}</b><span class="w">{whatOf(t)}</span>
      {#if sends.length}<span class="s">{#each sends as d (d.k)}<span class:bad={d.bad}>{sinkName(d.k)} {d.word}</span>{/each}</span>{/if}</span>
    <span class="r">{howLong(t.secs)}{#if live}<small class="live">Now</small>{:else if look}<small class="look">To review</small>{/if}</span>
  </summary>
  {#if open}
    <div class="in">
      {#each t.sessions as s (s.id)}<SessionLine {s} />{/each}
      {#if sure}<div class="rate"><span>Your rating</span><Stars kind={t.kind!} tmdb={t.tmdb!} title={t.title} year={t.year} size={18} /></div>{/if}
    </div>
  {/if}
</details>

<style>
  details { border-top: 1px solid var(--line); }
  summary { display: grid; grid-template-columns: 112px minmax(0, 1fr) auto; align-items: center; gap: 22px; padding: 14px 0; list-style: none; cursor: pointer; }
  summary::-webkit-details-marker { display: none; }
  .x { display: grid; }
  b { font-size: 16px; font-weight: 600; }
  summary:hover b { text-decoration: underline; text-decoration-thickness: 1px; text-underline-offset: 4px; }
  .w, .r { color: var(--text-2); }
  .s { display: flex; flex-wrap: wrap; gap: 0 16px; margin-top: 3px; color: var(--muted); font-size: 13px; }
  .bad { color: var(--warn); }
  .r { text-align: right; font-variant-numeric: tabular-nums; }
  small { display: block; font-size: 13px; }
  .live { color: var(--live); }
  .look { color: var(--warn); }
  .in { padding: 2px 0 18px 134px; }
  .rate { display: flex; align-items: center; gap: 14px; padding: 10px 0 0 68px; color: var(--muted); font-size: 13px; }
  @media (max-width: 760px) { summary { grid-template-columns: 84px minmax(0, 1fr) auto; gap: 14px; } .in { padding-left: 0; } .rate { padding-left: 44px; } }
</style>
