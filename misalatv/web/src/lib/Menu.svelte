<script lang="ts">
  import type { Snippet } from 'svelte'
  // A ··· button and what it opens. It closes on a choice, a click elsewhere or Escape.
  let { label = 'More', text = '', up = false, children }: { label?: string; text?: string; up?: boolean; children: Snippet } = $props()
  let root: HTMLElement
  let open = $state(false)
</script>

<svelte:window onclick={(e) => { if (open && !root.contains(e.target as Node)) open = false }} onkeydown={(e) => { if (open && e.key === 'Escape') open = false }} />

<span class="menu" bind:this={root}>
  <button type="button" class:ghost={!!text || up} class:quiet={!text && !up} aria-label={text ? undefined : label} title={text ? undefined : label} aria-expanded={open} onclick={() => (open = !open)}>
    {#if text}{text}{:else}<svg viewBox="0 0 24 24" width="18" height="18" fill="currentColor" aria-hidden="true"><circle cx="5" cy="12" r="1.8" /><circle cx="12" cy="12" r="1.8" /><circle cx="19" cy="12" r="1.8" /></svg>{/if}
  </button>
  <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
  {#if open}<span class="pop" class:up onclick={() => (open = false)}>{@render children()}</span>{/if}
</span>

<style>
  .menu { position: relative; display: inline-flex; }
  .quiet { display: grid; place-items: center; width: 40px; height: 40px; padding: 0; border: 0; border-radius: 50%; background: none; color: var(--muted); }
  .quiet:hover { background: rgba(255, 255, 255, 0.08); color: var(--text); }
  .up { top: auto; bottom: calc(100% + 8px); }
</style>
