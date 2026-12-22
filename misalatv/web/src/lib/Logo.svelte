<script lang="ts">
  import { MARKS, WORDS } from './logos'
  // Marks take the text's color, all alike. color: the owner's own colors, on
  // its tile (TMDB's credit asks for its logo as it is).
  let { slug, size = 24, fallback = '', color = false }: { slug?: string; size?: number; fallback?: string; color?: boolean } = $props()
  const m = $derived(slug ? MARKS[slug] : undefined)
  const w = $derived(slug && !m ? WORDS[slug] : undefined)
  // marks are square (24×24) except wordmarks like Disney+'s, kept at their shape
  const vb = $derived((m?.vb ?? '0 0 24 24').split(' ').map(Number))
  const iw = $derived(Math.round(size * (color ? (m?.k ?? 1) : Math.min(1, (m?.k ?? 1) * 1.2))))
  const ih = $derived(Math.round(iw * vb[3] / vb[2]))
</script>

{#if m}
  <span class="mark" class:tile={color} role="img" aria-label={m.label} title={m.label} style:width="{size}px" style:height="{size}px"
    style:background={color ? m.tile : undefined}>
    <svg viewBox={m.vb ?? '0 0 24 24'} width={iw} height={ih} aria-hidden="true"><path d={m.d} fill={color ? m.fill : 'currentColor'} /></svg>
  </span>
{:else}
  {@const text = w?.text ?? fallback.slice(0, 1).toUpperCase()}
  <span class="mark word" class:plain={!w} role="img" aria-label={w?.label ?? fallback} title={w?.label ?? fallback}
    style:min-width="{size}px" style:height="{size}px" style:font-size="{Math.max(10, Math.round(size * (text.length > 2 ? 0.44 : 0.52)))}px">{text}</span>
{/if}

<style>
  .mark { display: inline-flex; align-items: center; justify-content: center; flex: none; }
  .tile { border-radius: 22%; }
  .word { font-weight: 700; letter-spacing: -0.03em; line-height: 1; }
  .plain { border: 1.5px solid currentColor; border-radius: 28%; }
</style>
