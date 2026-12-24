<script lang="ts">
  import { markLight, SCREEN, SOFA, type MarkState } from './mark.svelte'

  let { state, height = 24 }: { state: MarkState; height?: number } = $props()
  const light = $derived(markLight(state))
</script>

<!-- cut to the drawing: the sofa stands on its bottom edge, level with the name beside it -->
<svg viewBox="2 7 60 50" width={height * 1.2} {height} aria-hidden="true">
  <rect x={SCREEN.x + 1.5} y={SCREEN.y + 1.5} width={SCREEN.w - 3} height={SCREEN.h - 3} rx="1.8"
    style:fill={light || 'transparent'} style:stroke={light || 'currentColor'} stroke-width="3" />
  <path d={SOFA} fill="currentColor" />
</svg>

<style>
  svg { flex: none; }
  rect { transition: fill 0.5s, stroke 0.5s; }
  @media (prefers-reduced-motion: reduce) { rect { transition: none; } }
</style>
