<script lang="ts">
  import type { Snippet } from 'svelte'
  import { folded, toggleFold } from './fold.svelte'
  // A section heading that folds or opens what follows it. Its arrow shows
  // when you point at it, and always while the section is folded.
  let { id, controls, children }: { id: string; controls: string; children: Snippet } = $props()
  const open = $derived(!folded(id))
</script>

<button class="fold" type="button" aria-expanded={open} aria-controls={controls}
  title={open ? 'Hide' : 'Show'} onclick={() => toggleFold(id)}>
  {@render children()}
  <svg class:shut={!open} width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
    stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M6 9l6 6 6-6" /></svg>
</button>

<style>
  .fold { display: inline-flex; align-items: center; gap: 8px; padding: 0; border: 0; background: none;
    color: inherit; font: inherit; letter-spacing: inherit; cursor: pointer; text-align: left; }
  svg { flex: none; opacity: 0; transition: transform 0.15s, opacity 0.15s; }
  .fold:hover svg, .fold:focus-visible svg, svg.shut { opacity: 0.6; }
  svg.shut { transform: rotate(-90deg); }
</style>
