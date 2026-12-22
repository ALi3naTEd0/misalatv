<script lang="ts">
  import type { Snippet } from 'svelte'
  import type { Result } from './api'
  import { openTitle } from './store.svelte'
  // A poster with its name and one line; it opens the title: where to watch it, your rating, your list.
  let { t, line = '', note = '', hint, children }: { t: Result; line?: string; note?: string; hint?: string; children?: Snippet } = $props()
</script>

<article>
  <button class="open" type="button" title={hint ?? t.overview} onclick={() => openTitle(t)}>
    <span class="p">{#if t.poster}<img src={t.poster} alt="" loading="lazy" />{:else}<span>{t.title}</span>{/if}</span>
    <b>{t.title}</b>
    {#if line}<small>{line}</small>{/if}
    {#if note}<small class="note">{note}</small>{/if}
  </button>
  {#if children}<span class="tools">{@render children()}</span>{/if}
</article>

<style>
  article { position: relative; min-width: 0; }
  .open { display: block; width: 100%; padding: 0; border: 0; background: none; color: inherit; text-align: left; }
  .p { display: grid; place-items: center; aspect-ratio: 2 / 3; border-radius: 8px; overflow: hidden; background: #1a1a1c; color: var(--muted); transition: filter 0.2s; }
  .p img { width: 100%; height: 100%; min-height: 0; object-fit: cover; display: block; }
  .p span { padding: 14px; text-align: center; }
  article:hover .p { filter: brightness(1.12); }
  b { display: -webkit-box; margin-top: 12px; font-weight: 500; line-height: 1.35; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; overflow: hidden; }
  small { display: block; margin-top: 2px; color: var(--muted); font-size: 13px; line-height: 1.4; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .note { color: var(--text-2); }
  .tools { position: absolute; top: 8px; right: 8px; display: flex; gap: 6px; opacity: 0; transition: opacity 0.15s; }
  article:hover .tools, .tools:focus-within { opacity: 1; }
  @media (hover: none) { .tools { opacity: 0.9; } }
  .tools :global(button) { display: grid; place-items: center; width: 32px; height: 32px; padding: 0; border: 0; border-radius: 50%; background: rgba(10, 10, 11, 0.72); color: #fff; font-size: 18px; line-height: 1; }
  .tools :global(button:hover) { background: #0a0a0b; }
</style>
