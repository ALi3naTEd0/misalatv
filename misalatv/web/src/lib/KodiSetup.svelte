<script lang="ts">
  import { api } from './api'
  import { app, loadStatus, toast } from './store.svelte'

  let host = $state('')
  let user = $state('kodi')
  let password = $state('')
  let name = $state('')
  let busy = $state(false)
  let err = $state('')
  const kodis = $derived(app.status?.devices.filter(d => d.kind === 'kodi') ?? [])

  async function remove(id: number, n: string) {
    if (!confirm(`Stop following ${n}? What it recorded stays in your history.`)) return
    busy = true; err = ''
    try { await api.removeKodi(id); toast('Kodi removed'); loadStatus() } catch (e) { err = e instanceof Error ? e.message : String(e) }
    busy = false
  }

  async function add() {
    busy = true; err = ''
    try {
      await api.addKodi({ host: host.trim(), user: user.trim(), password, name: name.trim() })
      toast('Kodi added'); host = ''; password = ''; name = ''
      loadStatus()
    } catch (e) { err = e instanceof Error ? e.message : String(e) }
    busy = false
  }
</script>

{#each kodis as k (k.id)}
  <div class="row kodi">
    <span class="ok grow">✓ {k.name}{#if k.state?.model}<small> · {k.state.model}</small>{/if}</span>
    <button class="ghost" disabled={busy} onclick={() => remove(k.id, k.name)}>Remove</button>
  </div>
{/each}
{#if kodis.length}
  <p class="tip">What Kodi plays on a TV or box MiSalaTV reads shows on that device, with Kodi's exact title. Add another Kodi below.</p>
{:else}
<p class="tip">Kodi tells MiSalaTV exactly what it plays: on a TV or box MiSalaTV reads, it shows there with Kodi's title; anywhere else, as Kodi.</p>
{/if}
<p class="tip">On that Kodi, turn on <b>Settings → Services → Control → Allow remote control via HTTP</b>, and give it a password there. Then type its address and that user and password.</p>
<form class="manual" onsubmit={(e) => { e.preventDefault(); add() }}>
  <input bind:value={host} placeholder="IP address, like 192.168.1.20 (port 8080)" aria-label="Kodi address" required />
  <input bind:value={user} placeholder="User (kodi)" aria-label="Kodi user" autocomplete="off" name="kodi-user" />
  <input bind:value={password} type="password" placeholder="Password" aria-label="Kodi password" autocomplete="new-password" name="kodi-password" />
  <input bind:value={name} placeholder="Name (Living room Kodi)" aria-label="Name" />
  <button class="primary" type="submit" disabled={busy || !host.trim()}>{busy ? 'Checking…' : 'Add Kodi'}</button>
</form>
{#if err}<p class="err" role="alert">{err}</p>{/if}

<style>
  .err { color: #ff8a80; }
  .kodi { display: flex; align-items: center; gap: 8px; margin-bottom: 6px; }
  .grow { flex: 1; }
</style>
