<script lang="ts">
  import { onMount } from 'svelte'
  import { api, type JellyfinState } from './api'
  import { loadStatus, toast } from './store.svelte'

  let st = $state<JellyfinState>({ state: 'off' })
  let url = $state('')
  let user = $state('')
  let password = $state('')
  let busy = $state(false)
  let err = $state('')
  onMount(() => { api.emby().then(s => { st = s }, () => {}) })

  async function link() {
    busy = true; err = ''
    try { st = await api.linkEmby({ url: url.trim(), user: user.trim(), password }); password = ''; toast('Emby linked'); loadStatus() }
    catch (e) { err = e instanceof Error ? e.message : String(e) }
    busy = false
  }
  async function unlink() {
    if (!confirm('Stop following Emby? What it recorded stays in your history.')) return
    busy = true
    try { st = await api.unlinkEmby(); toast('Emby removed') } catch (e) { err = e instanceof Error ? e.message : String(e) }
    busy = false
  }
</script>

{#if st.state === 'linked'}
  <p class="ok">✓ Linked to Emby at {st.url}{st.user ? ` as ${st.user}` : ''}: what you play on any Emby app comes in with its exact title.</p>
  <div class="row"><button class="ghost" disabled={busy} onclick={unlink}>Remove</button></div>
{:else}
  <p class="tip">Follow what you play on an Emby server, on any of its apps, with the exact title. Sign in with your Emby user: the password goes to Emby once, and only the sign-in it gives back is kept.</p>
  <form class="manual" onsubmit={(e) => { e.preventDefault(); link() }}>
    <input bind:value={url} placeholder="Address, like 127.0.0.1:8096" aria-label="Emby address" />
    <input bind:value={user} placeholder="Emby user" aria-label="Emby user" autocomplete="off" name="emby-user" required />
    <input bind:value={password} type="password" placeholder="Password" aria-label="Emby password" autocomplete="new-password" name="emby-password" />
    <button class="primary" type="submit" disabled={busy || !user.trim()}>{busy ? 'Signing in…' : 'Link Emby'}</button>
  </form>
{/if}
{#if err}<p class="err" role="alert">{err}</p>{/if}

<style>
  .err { color: #ff8a80; }
</style>
