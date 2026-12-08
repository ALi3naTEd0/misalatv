<script lang="ts">
  import type { Snippet } from 'svelte'
  import { folded, toggleFold } from './fold.svelte'
  // A section heading that folds or opens what follows it.
  let { id, controls, children }: { id: string; controls: string; children: Snippet } = $props()
  const open = $derived(!folded(id))
</script>

<button class="fold" type="button" aria-expanded={open} aria-controls={controls}
  title={open ? 'Hide' : 'Show'} onclick={() => toggleFold(id)}>
  {@render children()}
  <svg class:shut={!open} width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"
    stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6 9l6 6 6-6" /></svg>
</button>

<style>
  .fold { display: inline-flex; align-items: center; gap: 8px; padding: 0; border: 0; background: none;
    color: inherit; font: inherit; letter-spacing: inherit; text-transform: inherit; cursor: pointer; text-align: left; }
  .fold:hover svg, .fold:focus-visible svg { opacity: 1; }
  svg { flex: none; opacity: 0.55; transition: transform 0.15s, opacity 0.15s; }
  svg.shut { transform: rotate(-90deg); }
  @media (prefers-reduced-motion: reduce) { svg { transition: none; } }
</style>
