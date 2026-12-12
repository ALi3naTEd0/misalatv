<script lang="ts">
  // What a phone or tablet not allowed in yet sees: a code to check on the
  // computer running MiSalaTV, until you allow it there.
  import { onMount } from 'svelte'
  import { api, type Pair } from './api'

  let pair = $state<Pair>()
  let error = $state('')

  async function ask() {
    error = ''
    try {
      pair = await api.askPair()
      if (pair.state === 'allowed') location.reload()
    } catch (e) { error = (e as Error).message }
  }

  onMount(() => {
    ask()
    const t = setInterval(async () => {
      if (!pair?.id || pair.state !== 'waiting') return
      try {
        const s = await api.pairStatus(pair.id)
        if (s.state === 'allowed') location.reload()
        else if (s.state !== 'waiting') pair = { ...pair, state: s.state }
      } catch { /* the computer is restarting: keep waiting */ }
    }, 2000)
    return () => clearInterval(t)
  })
</script>

<div class="pair">
  <img src="favicon.svg" alt="" width="56" height="56" />
  <h1>MiSalaTV</h1>
  {#if error}
    <p class="tip">{error}</p>
    <button class="primary" onclick={ask}>Try again</button>
  {:else if !pair}
    <p class="tip">Asking to come in…</p>
  {:else if pair.state === 'waiting'}
    <p class="tip">Allow this device on the computer running MiSalaTV. It asks there, with this code:</p>
    <div class="code" aria-label="Code">{pair.code}</div>
    <p class="small">Waiting… This page opens by itself once it is allowed.</p>
    <p class="small">No screen there (a NAS, Docker)? Run <code>misalatv allow {pair.code}</code> on it; in Docker, <code>docker exec misalatv misalatv allow {pair.code}</code>.</p>
  {:else if pair.state === 'refused'}
    <p class="tip">It was not allowed in.</p>
    <button class="primary" onclick={ask}>Ask again</button>
  {:else}
    <p class="tip">The request expired.</p>
    <button class="primary" onclick={ask}>Ask again</button>
  {/if}
</div>

<style>
  .pair { min-height: 100vh; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 14px; padding: 32px 24px; text-align: center; }
  h1 { margin: 0; font-size: 28px; font-family: var(--display); }
  .tip { margin: 0; max-width: 360px; color: var(--text-2); font-size: 15px; line-height: 1.5; }
  .small { margin: 0; color: var(--muted); font-size: 13px; }
  .code { font-family: var(--display); font-size: 64px; font-weight: 700; letter-spacing: 0.18em; padding: 10px 24px 10px 34px;
    border-radius: 18px; background: var(--accent-soft); color: var(--accent); font-variant-numeric: tabular-nums; }
  .primary { min-height: 44px; padding: 0 20px; border-radius: 11px; border: 0; background: var(--accent); color: var(--surface-2); font-weight: 700; font-size: 15px; }
</style>
