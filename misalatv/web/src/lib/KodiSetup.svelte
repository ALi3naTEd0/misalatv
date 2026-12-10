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

{#if kodis.length}
  <p class="ok">✓ Following {kodis.map(k => k.name).join(', ')}. Remove one from <b>Your devices</b>.</p>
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
</style>
