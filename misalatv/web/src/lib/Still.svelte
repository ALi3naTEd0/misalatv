<script lang="ts">
  import { artOf, sized } from './art'
  // A title's wide picture; its poster while there is none, its first letter without either.
  let { kind, tmdb, poster, title, size = 'w780', fill = false }:
    { kind?: 'movie' | 'show'; tmdb?: number; poster?: string; title: string; size?: string; fill?: boolean } = $props()
  let box: HTMLElement
  let near = $state(false) // asked for when it comes close to the screen
  let wide = $state<string>()
  $effect(() => {
    const o = new IntersectionObserver(e => { if (e.some(x => x.isIntersecting)) { near = true; o.disconnect() } }, { rootMargin: '400px' })
    o.observe(box)
    return () => o.disconnect()
  })
  let done = $state(false)
  $effect(() => {
    if (!near) return
    if (!kind || !tmdb) { wide = undefined; done = true; return }
    let gone = false
    artOf(kind, tmdb).then(a => { if (!gone) { wide = a?.backdrop; done = true } })
    return () => { gone = true }
  })
  const src = $derived(wide ? sized(wide, size) : done ? poster : undefined)
</script>

<span class="still" class:fill bind:this={box}>
  {#if src}<img {src} alt="" decoding="async" />{:else if done}<b aria-hidden="true">{title.replace(/^(The|A|El|La) /, '').slice(0, 1)}</b>{/if}
</span>

<style>
  .still { display: grid; place-items: center; overflow: hidden; aspect-ratio: 16 / 9; border-radius: 6px; background: #1a1a1c; color: var(--muted); }
  .still.fill { position: absolute; inset: 0 2px 4px 0; aspect-ratio: auto; border-radius: 0; }
  img { width: 100%; height: 100%; min-height: 0; object-fit: cover; display: block; }
  b { font-size: 20px; font-weight: 600; }
</style>
