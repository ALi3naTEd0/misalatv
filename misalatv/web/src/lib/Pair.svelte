<script lang="ts">
  // What a phone or tablet not allowed in yet sees: a code to check on the
  // computer running MiSalaTV, until you allow it there.
  import { onMount } from 'svelte'
  import { api, type Pair } from './api'

  let pair = $state<Pair>()
  let error = $state('')
  let key = $state('')
  let wrong = $state('')

  async function ask() {
    error = ''
    try {
      pair = await api.askPair()
      if (pair.state === 'allowed') location.reload()
    } catch (e) { error = (e as Error).message }
  }

  async function useKey(e: SubmitEvent) {
    e.preventDefault()
    wrong = ''
    try {
      await api.pairKey(pair!.id!, key)
      await api.pairStatus(pair!.id!) // brings the cookie
      location.reload()
    } catch (x) { wrong = (x as Error).message }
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
  <h1>misala<span class="tv">.tv</span></h1>
  {#if error}
    <p class="tip">{error}</p>
    <button class="primary" onclick={ask}>Try again</button>
  {:else if !pair}
    <p class="tip">Asking to come in…</p>
  {:else if pair.state === 'waiting'}
    <p class="tip">Allow this device on the computer running misala.tv. It asks there, with this code:</p>
    <div class="code" aria-label="Code">{pair.code}</div>
    <p class="small">Waiting… This page opens by itself once it is allowed.</p>
    {#if pair.key}
      <form onsubmit={useKey}>
        <label for="key">First device, and no screen there (a NAS, Docker, Home Assistant)? Type the key from misala.tv's log:</label>
        <span class="row">
          <input id="key" bind:value={key} placeholder="ABCD-2345" maxlength="12" autocomplete="off" autocapitalize="characters" spellcheck="false" />
          <button class="primary" disabled={!key.trim()}>Open</button>
        </span>
        {#if wrong}<p class="small wrong" role="alert">{wrong}</p>{/if}
      </form>
    {:else}
      <p class="small">No screen there (a NAS, Docker)? Run <code>misalatv allow {pair.code}</code> on it; in Docker, <code>docker exec misalatv misalatv allow {pair.code}</code>.</p>
    {/if}
  {:else if pair.state === 'refused'}
    <p class="tip">It was not allowed in.</p>
    <button class="primary" onclick={ask}>Ask again</button>
  {:else}
    <p class="tip">The request expired.</p>
    <button class="primary" onclick={ask}>Ask again</button>
  {/if}
</div>

<style>
  .tv { color: var(--live); }
  .pair { min-height: 100vh; display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 14px; padding: 32px 24px; text-align: center; }
  h1 { margin: 0; font-size: 28px; font-family: var(--display); }
  .tip { margin: 0; max-width: 360px; color: var(--text-2); font-size: 15px; line-height: 1.5; }
  .small { margin: 0; color: var(--muted); font-size: 13px; }
  form { max-width: 360px; margin-top: 14px; display: flex; flex-direction: column; align-items: center; gap: 12px; color: var(--muted); font-size: 13px; line-height: 1.5; }
  .row { display: flex; gap: 8px; }
  .row input { width: 150px; text-align: center; text-transform: uppercase; letter-spacing: 0.08em; }
  .wrong { color: var(--text); }
  .code { font-family: var(--display); font-size: 64px; font-weight: 700; letter-spacing: 0.18em; padding: 10px 24px 10px 34px;
     font-variant-numeric: tabular-nums; }
</style>
