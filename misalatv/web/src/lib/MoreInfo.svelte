<script lang="ts">
  // "More info" on a title: who made it, who is in it and what it is. Asked
  // for only when opened.
  import { api, type Facts } from './api'
  import { howLong } from './format'
  import { country } from './queue.svelte'

  let { kind, tmdb, open = $bindable(false), facts = $bindable() }: { kind: 'movie' | 'show'; tmdb: number; open?: boolean; facts?: Facts } = $props()
  let failed = $state('')
  let asking = 0
  $effect(() => { void kind; void tmdb; asking++; open = false; facts = undefined; failed = '' })

  async function toggle() {
    open = !open
    if (!open || facts) return
    const my = ++asking
    failed = ''
    try {
      const f = await api.facts(kind, tmdb)
      if (my === asking) facts = f
    } catch (e) { if (my === asking) failed = (e as Error).message }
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

<button class="toggle" type="button" aria-expanded={open} onclick={toggle}>{open ? 'Less info' : 'More info'}</button>
{#if open}
  <div class="info">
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
      {#if !rows.length && !facts.cast?.length}<p>TMDB has no details of this one yet.</p>{/if}
    {/if}
  </div>
{/if}

<style>
  .toggle { align-self: flex-start; margin: 2px 0 0; padding: 4px 0; border: 0; background: none; color: var(--text); font-size: 13px; font-weight: 500; }
  .toggle:hover { text-decoration: underline; text-underline-offset: 3px; }
  .info { max-width: 900px; margin: 12px 0 8px; font-size: 14px; }
  p { margin: 0; color: var(--text-2); }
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
