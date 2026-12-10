<script lang="ts">
  import { onDestroy, onMount } from 'svelte'
  import { api, type JellyfinState } from './api'
  import { loadStatus, toast } from './store.svelte'

  let st = $state<JellyfinState>({ state: 'off' })
  let addr = $state('')
  let busy = $state(false)
  let err = $state('')
  let timer: ReturnType<typeof setInterval> | undefined

  const load = () => api.jellyfin().then(s => {
    const was = st.state
    st = s
    if (was === 'waiting' && s.state === 'linked') { toast('Jellyfin linked'); loadStatus() }
  }, () => {})
  onMount(() => { load(); timer = setInterval(() => { if (st.state === 'waiting') load() }, 2000) })
  onDestroy(() => clearInterval(timer))

  async function link() {
    busy = true; err = ''
    try { st = await api.linkJellyfin(addr.trim()) } catch (e) { err = e instanceof Error ? e.message : String(e) }
    busy = false
  }
  async function unlink() {
    if (!confirm('Stop following Jellyfin? What it recorded stays in your history.')) return
    busy = true
    try { st = await api.unlinkJellyfin(); toast('Jellyfin removed') } catch (e) { err = e instanceof Error ? e.message : String(e) }
    busy = false
  }
</script>

{#if st.state === 'linked'}
  <p class="ok">✓ Linked to Jellyfin at {st.url}{st.user ? ` as ${st.user}` : ''}: what you play on any Jellyfin app (TV, phone, browser) comes in with its exact title.</p>
  <div class="row"><button class="ghost" disabled={busy} onclick={unlink}>Remove</button></div>
{:else if st.state === 'waiting'}
  <p>In Jellyfin, open your profile → <b>Quick Connect</b> and type this code:</p>
  <p class="code">{st.code}</p>
  <p class="tip">At {st.url}. This page notices by itself when you allow it.</p>
  <div class="row"><button class="ghost" disabled={busy} onclick={link}>New code</button></div>
{:else}
  <p class="tip">Follow what you play on a Jellyfin server, on any of its apps, with the exact title. You allow MiSalaTV with a Quick Connect code: no password or key to copy.</p>
  <form class="manual" onsubmit={(e) => { e.preventDefault(); link() }}>
    <input bind:value={addr} placeholder="127.0.0.1:8096 (this computer)" aria-label="Jellyfin address" />
    <button class="primary" type="submit" disabled={busy}>{busy ? 'Asking…' : 'Link Jellyfin'}</button>
  </form>
  {#if st.state === 'error'}<p class="err" role="alert">{st.error}</p>{/if}
{/if}
{#if err}<p class="err" role="alert">{err}</p>{/if}

<style>
  .code { font-family: var(--display); font-size: 34px; font-weight: 700; letter-spacing: .12em; color: var(--accent); margin: 4px 0; user-select: all; }
  .err { color: #ff8a80; }
</style>
