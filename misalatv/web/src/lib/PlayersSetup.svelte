<script lang="ts">
  import { onMount } from 'svelte'
  import { api, type PlayersState } from './api'
  import { loadStatus, toast } from './store.svelte'

  let st = $state<PlayersState>()
  let password = $state('')
  let busy = $state(false)
  let err = $state('')
  const mac = $derived(st?.os === 'darwin')

  onMount(() => { api.players().then(s => (st = s), () => {}) })

  async function run(what: () => Promise<PlayersState>, said: string) {
    busy = true; err = ''
    try { st = await what(); password = ''; toast(said); loadStatus() } catch (e) { err = e instanceof Error ? e.message : String(e) }
    busy = false
  }
  function off() {
    if (!confirm('Stop following the players on this computer? What they recorded stays in your history.')) return
    run(() => api.setPlayers(false), 'Players off')
  }
</script>

<p class="tip">The films and episodes you open in {st?.desktop ? 'VLC, mpv, Celluloid, Haruna, SMPlayer and other video players' : 'VLC and mpv'} on the computer misala.tv runs on, known by the file's name. Music and home videos are never recorded.</p>
{#if st}
  {#if st.on}
    <div class="row"><span class="ok grow">✓ On</span><button class="ghost" disabled={busy} onclick={off}>Turn off</button></div>
  {:else}
    <div class="row"><button class="primary" disabled={busy} onclick={() => run(() => api.setPlayers(true), 'Players on')}>{busy ? 'Turning on…' : 'Turn on'}</button></div>
  {/if}
  {#if st.mpv}
    <p class="tip">{st.on ? 'mpv: a small script of misala.tv’s is in its scripts folder. If mpv was open, open it again.' : 'For mpv, this adds a small script to its scripts folder; turning it off removes it.'}</p>
  {/if}
  {#if st.on && !st.desktop}
    {#if st.vlc === 'linked'}
      <p class="ok">✓ VLC linked</p>
    {:else}
      <p class="tip">VLC here needs its web interface once: {#if mac}<b>VLC → Settings → Interface → Enable HTTP web interface</b>, with a password{:else}<b>Tools → Preferences → Show settings: All → Interface → Main interfaces → Web</b>, and a password in <b>Main interfaces → Lua → Lua HTTP</b>{/if}. Open VLC again, then type that password here.</p>
      <form class="manual" onsubmit={(e) => { e.preventDefault(); run(() => api.linkVLC(password), 'VLC linked') }}>
        <input bind:value={password} type="password" placeholder="VLC's web password" aria-label="VLC's web password" autocomplete="new-password" name="vlc-password" />
        <button class="primary" type="submit" disabled={busy || !password.trim()}>{busy ? 'Checking…' : 'Link VLC'}</button>
      </form>
    {/if}
  {/if}
{/if}
{#if err}<p class="err" role="alert">{err}</p>{/if}

<style>
  .grow { flex: 1; }
</style>
