<script lang="ts">
  import type { Quality } from './api'
  import { badges } from './quality'
  // The picture and the sound, each in its own thin outline: 4K, UHD, HDR10, Dolby Digital+ 5.1, 256 kbps.
  // small: a quiet line in a list, 4K · UHD · HDR10, without the sound
  let { q, small = false }: { q?: Quality; small?: boolean } = $props()
  const list = $derived(badges(q, !small))
  const rate = $derived(small ? '' : (q?.audio?.split(' · ')[1] ?? ''))
</script>

{#if list.length}
  <span class="q" class:small title={q?.width ? `${q.width}×${q.height}${q.codec ? ` ${q.codec}` : ''}, as decoded by the device` : undefined}>
    {#each list as b, i (b.what)}{#if small && i}<i aria-hidden="true">{' · '}</i>{/if}<span title={b.what}>{b.text}</span>{/each}{#if rate}<span title="Audio bitrate">{rate}</span>{/if}
  </span>
{/if}

<style>
  i { font-style: normal; opacity: 0.5; }
  span span { white-space: nowrap; }
  .q:not(.small) { color: var(--text-2); display: flex; flex-wrap: wrap; gap: 8px; }
  .q:not(.small) > span { padding: 3px 10px; border: 1px solid rgba(255, 255, 255, 0.24); border-radius: 7px; font-size: 13px; font-weight: 500; line-height: 1.4; }
</style>
