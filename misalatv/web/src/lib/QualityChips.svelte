<script lang="ts">
  import type { Quality } from './api'
  import { badges } from './quality'
  // The picture and the sound in one quiet line: 4K · UHD · HEVC · Dolby Digital+ 5.1 · 256 kbps.
  // small: one line of a list, without the sound
  let { q, small = false }: { q?: Quality; small?: boolean } = $props()
  const list = $derived(badges(q, !small))
  const rate = $derived(small ? '' : (q?.audio?.split(' · ')[1] ?? ''))
</script>

{#if list.length}
  <span class="q" title={q?.width ? `${q.width}×${q.height} as decoded by the device` : undefined}>
    {#each list as b, i (b.what)}{#if i}<i aria-hidden="true">{' · '}</i>{/if}<span title={b.what}>{b.text}</span>{/each}{#if rate}<i aria-hidden="true">{' · '}</i><span title="Audio bitrate">{rate}</span>{/if}
  </span>
{/if}

<style>
  i { font-style: normal; opacity: 0.5; }
  span span { white-space: nowrap; }
</style>
