<script lang="ts">
  import type { Quality } from './api'
  import { badges, chips } from './quality'
  import { folded, toggleFold } from './fold.svelte'
  // The picture and the sound, each in its own thin outline: 4K, UHD, HDR, Dolby Digital+, 5.1.
  // The arrow opens the technical rest (codec, exact size, bitrate), each in its place:
  // the picture first, then the sound. It stays as it was left.
  // small: a quiet line in a list, 4K · UHD · HDR, without the sound
  let { q, small = false }: { q?: Quality; small?: boolean } = $props()
  const KEY = 'quality-open'
  const list = $derived(small ? badges(q, false) : [])
  const all = $derived(chips(q))
  const more = $derived([...all.picture, ...all.sound].some(c => c.more))
  const open = $derived(folded(KEY))
  const groups = $derived([all.picture, all.sound].map(g => g.filter(c => open || !c.more)).filter(g => g.length))
</script>

{#if small && list.length}
  <span class="small" title={q?.width ? `${q.width}×${q.height}${q.codec ? ` ${q.codec}` : ''}, as decoded by the device` : undefined}>
    {#each list as b, i (b.what)}{#if i}<i aria-hidden="true">{' · '}</i>{/if}<span title={b.what}>{b.text}</span>{/each}
  </span>
{:else if !small && (groups.length || more)}
  <div class="q" class:open>
    {#each groups as g, i (i)}<div>{#each g as c (c.what)}<span title={c.what}>{c.text}</span>{/each}</div>{/each}
    {#if more}
      <button aria-expanded={open} aria-label="Technical details" title={open ? 'Fewer details' : 'All the details'} onclick={() => toggleFold(KEY)}>
        <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M9 6l6 6-6 6" /></svg>
      </button>
    {/if}
  </div>
{/if}

<style>
  i { font-style: normal; opacity: 0.5; }
  span { white-space: nowrap; }
  .q, .q > div { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
  .q { color: var(--text-2); }
  .q.open { column-gap: 22px; }
  .q span { padding: 3px 10px; border: 1px solid rgba(255, 255, 255, 0.24); border-radius: 7px; font-size: 13px; font-weight: 500; line-height: 1.4; }
  button { display: grid; place-items: center; width: 32px; height: 32px; margin: -4px -4px -4px -6px; padding: 0; border: 0; border-radius: 50%; background: none; color: inherit; cursor: pointer; }
  button:hover { color: var(--text); background: rgba(255, 255, 255, 0.1); }
  button svg { transition: transform 0.15s; }
  .open button { margin-left: -20px; }
  .open svg { transform: rotate(180deg); }
</style>
