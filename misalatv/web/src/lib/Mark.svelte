<script lang="ts">
  import { markLight, SCREEN, SOFA, type MarkState } from './mark.svelte'

  let { state, size = 30 }: { state: MarkState; size?: number } = $props()
  const light = $derived(markLight(state))
</script>

<svg viewBox="0 0 64 64" width={size} height={size} aria-hidden="true">
  <rect x={SCREEN.x + 1.5} y={SCREEN.y + 1.5} width={SCREEN.w - 3} height={SCREEN.h - 3} rx="1.8"
    style:fill={light || 'transparent'} style:stroke={light || 'currentColor'} stroke-width="3" />
  <path d={SOFA} fill="currentColor" />
</svg>

<style>
  svg { flex: none; }
  rect { transition: fill 0.5s, stroke 0.5s; }
  @media (prefers-reduced-motion: reduce) { rect { transition: none; } }
</style>
