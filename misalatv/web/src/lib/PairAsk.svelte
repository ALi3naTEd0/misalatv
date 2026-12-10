<script lang="ts">
  // On every screen of a dashboard already allowed in: a phone or tablet
  // asking to come in (remote access), to allow or refuse right here.
  import { onMount } from 'svelte'
  import { api, type PairRequest } from './api'
  import { app, toast } from './store.svelte'

  let pending = $state<PairRequest[]>([])
  let on = false
  let busy = $state('')

  async function load() {
    try { const r = await api.remote(); pending = r.pending; on = r.on } catch { /* next time */ }
  }
  // while remote access is on, it checks every few seconds (a local call)
  $effect(() => { if (app.status?.remote_waiting) load() })
  onMount(() => {
    load()
    let n = 0
    const t = setInterval(() => { if (on || ++n % 10 === 0) load() }, 3000)
    return () => clearInterval(t)
  })

  async function answer(p: PairRequest, allow: boolean) {
    busy = p.id
    try {
      pending = (await api.answerPair(p.id, allow)).pending
      toast(allow ? (p.kind === 'browser' ? `${p.name} is linked: what it plays comes here now` : `${p.name} can open MiSalaTV now`) : `${p.name} was not let in`)
    } catch (e) { toast((e as Error).message) } finally { busy = '' }
  }
</script>

{#each pending as p (p.id)}
  <div class="ask" role="alert">
    {#if p.kind === 'tv'}
      <span class="what"><b>{p.name}</b> ({p.ip}) wants to send what plays on it, with MiSalaTV's TV app. It shows the code</span>
    {:else if p.kind === 'phone'}
      <span class="what"><b>{p.name}</b> ({p.ip}) wants to link MiSalaTV's phone app: what plays on it, Netflix and Prime, sending titles to the TV. It shows the code</span>
    {:else if p.kind === 'browser'}
      <span class="what"><b>{p.name}</b> ({p.ip}) wants to add what it plays to MiSalaTV, with the extension. Its screen shows the code</span>
    {:else}
      <span class="what"><b>{p.name}</b> ({p.ip}) wants to open MiSalaTV. Its screen shows the code</span>
    {/if}
    <span class="code">{p.code}</span>
    <span class="acts">
      <button class="primary" disabled={busy === p.id} onclick={() => answer(p, true)}>Allow</button>
      <button class="ghost" disabled={busy === p.id} onclick={() => answer(p, false)}>Refuse</button>
    </span>
  </div>
{/each}

<style>
  .ask { display: flex; flex-wrap: wrap; align-items: center; gap: 10px 14px; padding: 12px 40px; background: var(--accent-soft); font-size: 14px; }
  .what { flex: 1 1 260px; color: var(--text); }
  .code { font-family: var(--display); font-size: 22px; font-weight: 700; letter-spacing: 0.15em; color: var(--accent); font-variant-numeric: tabular-nums; }
  .acts { display: flex; gap: 8px; }
  .primary { min-height: 36px; padding: 0 16px; border-radius: 10px; border: 0; background: var(--accent); color: #0e0f12; font-weight: 700; font-size: 14px; }
  .ghost { min-height: 36px; padding: 0 14px; border-radius: 10px; border: 1px solid #2e323b; background: none; color: var(--text-2); font-weight: 600; font-size: 14px; }
  @media (max-width: 640px) { .ask { padding: 12px 16px; } }
</style>
