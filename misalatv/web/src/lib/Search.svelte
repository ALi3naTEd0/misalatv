<script lang="ts">
  // One search for everything: any movie or show, whether it is on your list
  // or you watched it, and where to watch it once you pick it.
  import { api, type ListItem, type Result } from './api'
  import { shortDate } from './format'
  import { app, asResult, openTitle } from './store.svelte'

  let { onclose }: { onclose: () => void } = $props()
  let dialog: HTMLDialogElement
  $effect(() => { dialog.showModal() })

  let q = $state('')
  let found = $state<Result[]>([])
  let busy = $state(false)
  let error = $state('')
  let list = $state<ListItem[]>([])
  api.watchlist().then(l => { list = l }).catch(() => {})

  let seq = 0
  $effect(() => {
    const text = q.trim(), my = ++seq
    error = ''
    if (text.length < 2) { found = []; busy = false; return }
    busy = true
    const t = setTimeout(async () => {
      try { const r = await api.search(text); if (my === seq) found = r.slice(0, 8) }
      catch (e) { if (my === seq) { found = []; error = (e as Error).message } }
      if (my === seq) busy = false
    }, 250)
    return () => clearTimeout(t)
  })
  // nothing typed yet: what waits on your list, on services you have
  const mine = $derived<Result[]>(list.filter(l => l.services.length || l.plex).slice(0, 5)
    .map(asResult))
  const rows = $derived(q.trim().length < 2 ? mine : found)
  let at = $state(0)
  $effect(() => { rows; at = 0 })

  function note(r: Result) {
    const kind = r.kind === 'tv' ? 'show' : 'movie'
    const seen = app.history.find(s => !s.hidden && s.items.some(i => i.ids.tmdb === r.tmdb && (i.kind === 'movie' ? 'movie' : 'show') === kind))
    const l = list.find(x => x.kind === kind && x.tmdb === r.tmdb)
    const where = l?.plex ? 'Your Plex' : l?.services[0]?.name
    return [seen ? `Watched ${shortDate(seen.started_at)}` : l ? 'On your list' : '', where].filter(Boolean).join(' · ')
  }
  function open(r: Result) { dialog.close(); openTitle(r) }
  function key(e: KeyboardEvent) {
    if (e.key === 'ArrowDown') { e.preventDefault(); at = Math.min(rows.length - 1, at + 1) }
    if (e.key === 'ArrowUp') { e.preventDefault(); at = Math.max(0, at - 1) }
    if (e.key === 'Enter' && rows[at] && !busy) { e.preventDefault(); open(rows[at]) }
  }
</script>

<dialog bind:this={dialog} aria-label="Search" {onclose} onclick={(e) => e.target === dialog && dialog.close()}>
  <!-- svelte-ignore a11y_autofocus -->
  <input bind:value={q} onkeydown={key} placeholder="A title, or where to watch it" aria-label="A movie or show, an IMDb id or a TMDB link" autocomplete="off" autofocus />
  {#if rows.length || error || q.trim().length >= 2}
    <div class="res">
      {#if q.trim().length < 2}<p>On your list, ready to watch</p>{/if}
      {#each rows as r, i (r.kind + r.tmdb)}
        <button class:at={i === at} onmousemove={() => (at = i)} onclick={() => open(r)}>
          {#if r.poster}<img src={r.poster} alt="" />{:else}<span class="ph"></span>{/if}
          <span class="t"><b>{r.title}</b><small>{r.kind === 'tv' ? 'Series' : 'Movie'}{r.year ? ` · ${r.year}` : ''}</small></span>
          <small>{note(r)}</small>
        </button>
      {:else}
        <p>{#if /tmdb key/i.test(error)}Searching needs a TMDB key: add one in <a href="#/setup" onclick={() => dialog.close()}>Settings</a> (it is free).{:else if error}Could not search: {error}{:else if busy}Searching…{:else}Nothing with that name.{/if}</p>
      {/each}
    </div>
  {/if}
</dialog>

<style>
  dialog { width: min(680px, calc(100vw - 32px)); max-width: none; max-height: 78dvh; margin: 11vh auto auto; padding: 0; border: 0; border-radius: 18px;
    background: var(--surface); color: var(--text); overflow: hidden; box-shadow: 0 30px 90px rgba(0, 0, 0, 0.6); }
  dialog[open] { display: flex; flex-direction: column; }
  dialog::backdrop { background: rgba(0, 0, 0, 0.62); }
  input { flex: none; width: 100%; height: 74px; padding: 0 26px; border: 0; outline: 0; background: none; color: inherit; font: 500 21px var(--font); letter-spacing: -0.015em; }
  input::placeholder { color: var(--muted); }
  .res { padding: 10px; border-top: 1px solid var(--line); overflow-y: auto; }
  p { margin: 0; padding: 12px 16px; color: var(--muted); font-size: 14px; }
  button { display: grid; grid-template-columns: 42px minmax(0, 1fr) auto; align-items: center; gap: 16px; width: 100%; padding: 8px 16px; border: 0; border-radius: 10px; background: none; color: inherit; text-align: left; }
  button.at { background: rgba(255, 255, 255, 0.07); }
  img, .ph { width: 42px; aspect-ratio: 2 / 3; border-radius: 4px; object-fit: cover; background: var(--track); }
  .t { display: grid; }
  b { font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  small { color: var(--muted); font-size: 13px; }
  @media (max-width: 760px) { dialog { margin-top: 12px; max-height: calc(100dvh - 24px); } button { grid-template-columns: 42px minmax(0, 1fr); } button > small { grid-column: 2; margin-top: -12px; } button > small:empty { display: none; } input { padding: 0 20px; font-size: 18px; } }
</style>
