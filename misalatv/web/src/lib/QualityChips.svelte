<script lang="ts">
  import type { Quality } from './api'
  import { badges } from './quality'
  // small: one line of a list, without the sound
  let { q, small = false }: { q?: Quality; small?: boolean } = $props()
  const list = $derived(badges(q, !small))
  const rate = $derived(small ? '' : (q?.audio?.split(' · ')[1] ?? ''))
</script>

{#if list.length}
  <div class="badges" class:small title={q?.width ? `${q.width}×${q.height} as decoded by the device` : undefined}>
    {#each list as b (b.what)}<span title={b.what}>{b.text}</span>{/each}
    {#if rate}<em title="Audio bitrate">{rate}</em>{/if}
  </div>
{/if}

<style>
  /* all alike, as the Share button: white text, a quiet grey outline */
  .badges { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
  span { display: inline-flex; align-items: center; height: 22px; padding: 0 7px; border-radius: 5px; border: 1px solid rgba(255, 255, 255, 0.18);
    background: rgba(255, 255, 255, 0.06); color: var(--text); font-size: 11px; font-weight: 600; line-height: 1; letter-spacing: 0.04em; white-space: nowrap; }
  em { margin-left: 2px; color: var(--muted); font-size: 12px; font-style: normal; }
  .small { gap: 4px; }
  .small span { height: 18px; padding: 0 5px; border-radius: 4px; font-size: 10px; }
</style>
