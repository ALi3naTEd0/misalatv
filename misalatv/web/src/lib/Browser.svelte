<script lang="ts">
  // Linking the browser extension: the extension's helper on this page says
  // it is here (and which browser), the page asks MiSalaTV for a token and
  // hands it over. No code to copy.
  import { onMount } from 'svelte'
  import { api, type RemoteState } from './api'

  let browser = $state('') // the extension's browser, once it says hello
  let looked = $state(false)
  let phase = $state<'idle' | 'linking' | 'linked' | 'error'>('idle')
  let error = $state('')

  // another computer of the house: its extension reaches this one over
  // the network (remote access) and asks with a code
  let remote = $state<RemoteState | null>(null)

  onMount(() => {
    api.remote().then(r => { remote = r }, () => {})
    const hello = (e: MessageEvent) => {
      if (e.source !== window || e.data?.type !== 'misalatv:hello') return
      browser = String(e.data.browser || 'Browser')
    }
    const linked = (e: MessageEvent) => {
      if (e.source !== window) return
      if (e.data?.type === 'misalatv:linked') phase = 'linked'
      if (e.data?.type === 'misalatv:failed') { phase = 'error'; error = String(e.data.error || 'The extension could not keep the link') }
    }
    addEventListener('message', hello)
    addEventListener('message', linked)
    browser = document.documentElement.dataset.misalatvExtension ?? ''
    const t = setTimeout(() => { looked = true }, 800)
    return () => { removeEventListener('message', hello); removeEventListener('message', linked); clearTimeout(t) }
  })

  async function link() {
    phase = 'linking'; error = ''
    try {
      const { token } = await api.linkBrowser(browser)
      postMessage({ type: 'misalatv:token', token }, location.origin)
      setTimeout(() => { if (phase === 'linking') { phase = 'error'; error = 'The extension did not answer. Reload this page and try again.' } }, 3000)
    } catch (e) {
      phase = 'error'; error = e instanceof Error ? e.message : String(e)
    }
  }
</script>

<div class="page">
  <h1>Your browser</h1>
  <p class="lead">With the MiSalaTV extension, what you watch on Netflix, Prime Video, YouTube, HBO Max, Disney+ and other sites
    in this browser goes to your history like what you watch on TV. It reads only what plays on those sites.</p>

  <section class="card">
    {#if browser}
      {#if phase === 'linked'}
        <h2>{browser} is linked</h2>
        <p>Play something on a streaming site: it shows up in Now playing within seconds. {browser} is listed under Settings → Your devices, like a TV.</p>
      {:else}
        <h2>Link {browser}</h2>
        <p>The extension is installed. Link it to this MiSalaTV to start.</p>
        <button class="primary" onclick={link} disabled={phase === 'linking'}>{phase === 'linking' ? 'Linking…' : `Link ${browser}`}</button>
        {#if phase === 'error'}<p class="err" role="alert">{error}</p>{/if}
      {/if}
    {:else if looked}
      <h2>Install the extension</h2>
      <p>Open this page in Chrome, Edge or Brave with the MiSalaTV extension installed, then come back here.</p>
    {:else}
      <p>Looking for the extension…</p>
    {/if}
  </section>

  <section class="card">
    <h2>On another computer</h2>
    {#if remote?.on && remote.urls?.length}
      <p>Install the extension in that computer's browser, open its menu and, under <b>Another computer</b>, type this address:</p>
      {#each remote.urls as u (u)}<p class="url">{u.replace(/\/$/, '')}</p>{/each}
      <p>Its menu shows a 4-digit code; allow it on the notice that comes up here.{#if remote.browser_relay} Once linked, it keeps sending what it plays when it leaves the house, through misala.tv.{:else} It works while both computers are on the same network.{/if}</p>
    {:else if remote?.on}
      <p>This computer is not on a home network right now (no local address found).</p>
    {:else}
      <p>A laptop or work computer on the same Wi-Fi can send what it plays here too. First turn on <b>Remote access</b> in <a href="#/setup">Settings</a>, so the other computer can reach this one; then come back here for the address.</p>
    {/if}
    {#if remote?.browser_relay}
      <p>Already away from home? Type this address instead; it reaches this computer through misala.tv:</p>
      <p class="url small">{remote.browser_relay}</p>
    {/if}
  </section>
</div>

<style>
  .page { padding: 32px 40px 56px; max-width: 820px; width: 100%; margin: 0 auto; box-sizing: border-box; display: flex; flex-direction: column; gap: 20px; }
  h1 { margin: 0; font-size: 28px; }
  .lead { margin: 0; color: var(--text-2); font-size: 15px; line-height: 1.5; }
  .card { padding: 22px 24px; border-radius: 18px; background: var(--surface); border: 1px solid var(--line); display: flex; flex-direction: column; gap: 12px; align-items: flex-start; }
  h2 { margin: 0; font-size: 18px; }
  p { margin: 0; color: var(--text-2); line-height: 1.5; }
  .primary { min-height: 44px; padding: 0 20px; border-radius: 11px; border: 0; background: var(--accent); color: var(--surface-2); font-weight: 700; font-size: 15px; cursor: pointer; }
  .primary:disabled { opacity: .6; cursor: default; }
  .err { color: #ff8a80; }
  .url { font-family: var(--display); font-size: 18px; font-weight: 700; color: var(--accent); user-select: all; }
  .url.small { font-size: 14px; word-break: break-all; }
  a { color: var(--accent); }
  @media (max-width: 640px) { .page { padding: 24px 16px 40px; } }
</style>
