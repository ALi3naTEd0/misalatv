<script lang="ts">
  import { MARKS, NAMES, slugFor } from './logos'
  import Logo from './Logo.svelte'
  // An app by its logo, in the text's color: alone when it says the name
  // (HBO Max), beside the name when it is a symbol (YouTube's). Without one, the name.
  let { app }: { app: { id: string; name: string } } = $props()
  const slug = $derived(slugFor(app.id, app.name))
  const n = $derived(slug ? NAMES[slug] : undefined)
  const m = $derived(slug ? MARKS[slug] : undefined)
</script>

{#if n && m}
  <svg viewBox={n.vb} height={n.h} role="img" aria-label={app.name} fill="currentColor"><title>{app.name}</title>{#if n.before}<path d={n.before} />{/if}<path d={n.d ?? m.d} transform={n.at ? `translate(${n.at})` : undefined} /></svg>
{:else if m}
  <span class="with"><span aria-hidden="true"><Logo {slug} size={18} /></span>{app.name}</span>
{:else}{app.name}{/if}

<style>
  svg { display: block; flex: none; }
  .with, .with > span { display: inline-flex; align-items: center; gap: 7px; }
</style>
