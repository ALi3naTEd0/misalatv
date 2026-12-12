<script lang="ts">
  import { onDestroy } from 'svelte'
  import { api, type SignIn } from './api'
  import { clock } from './clock.svelte'
  import Logo from './Logo.svelte'

  let { service, name, onclose }: { service: string; name: string; onclose: (connected: boolean) => void } = $props()

  let dialog: HTMLDialogElement
  let run = $state<SignIn>()
  let problem = $state('')
  let copied = $state(false)
  let timer: ReturnType<typeof setTimeout> | undefined
  let closed = false

  const left = $derived(run?.expires_at ? Math.max(0, Math.round((Date.parse(run.expires_at) - clock.now) / 1000)) : 0)
  const mmss = $derived(`${Math.floor(left / 60)}:${String(left % 60).padStart(2, '0')}`)

  async function start() {
    problem = ''
    try {
      run = await api.startSignIn(service)
      follow()
    } catch (e) { problem = (e as Error).message }
  }

  // Ask every 3 s. When the code is entered MiSalaTV saves the sign-in and
  // restarts: answers stop for a moment, then the setup says it is ours.
  async function follow() {
    if (closed) return
    try {
      const st = await api.signInStatus(service)
      if (st.state === 'connected') return done()
      if (st.state === 'idle') { // restarted since: did it sign in?
        const s = await api.setup()
        if (service === 'plex' ? s.plex.on : s[service as 'trakt' | 'simkl'].own) return done()
      } else run = st
      if (st.state === 'expired' || st.state === 'error') return
    } catch { /* restarting */ }
    timer = setTimeout(follow, 3000)
  }

  function done() { if (!closed) { closed = true; dialog?.close(); onclose(true) } }
  function cancel() { if (!closed) { closed = true; clearTimeout(timer); dialog?.close(); onclose(false) } }

  async function copy() {
    if (!run?.user_code) return
    try { await navigator.clipboard.writeText(run.user_code); copied = true; setTimeout(() => (copied = false), 1500) } catch { /* http */ }
  }

  $effect(() => { dialog.showModal(); start() })
  onDestroy(() => clearTimeout(timer))
</script>

<dialog bind:this={dialog} aria-label="Connect {name}" oncancel={(e) => { e.preventDefault(); cancel() }}>
  <div class="box">
    <h2><Logo slug={service} size={28} /> Connect {name}</h2>
    {#if problem}
      <p class="warn">{problem}</p>
      <div class="row"><button class="primary" onclick={start}>Try again</button><button class="ghost" onclick={cancel}>Close</button></div>
    {:else if !run}
      <p class="tip">Asking {name} for a code…</p>
    {:else if run.state === 'expired' || run.state === 'error'}
      <p class="warn">{run.state === 'expired' ? 'The code expired before it was entered.' : run.error}</p>
      <div class="row"><button class="primary" onclick={start}>New code</button><button class="ghost" onclick={cancel}>Close</button></div>
    {:else}
      <ol>
        <li>On your phone or computer, open <a href={run.url} target="_blank" rel="noopener noreferrer">{run.url?.replace(/^https?:\/\//, '').replace(/\/$/, '')}</a></li>
        <li>Type this code and allow MiSalaTV:</li>
      </ol>
      <div class="codes">
        <button class="code" onclick={copy} title="Copy">{run.user_code}</button>
        {#if run.qr}<img class="qr" src={run.qr} alt="QR code that opens {run.url}" width="120" height="120" />{/if}
      </div>
      <p class="tip small">{copied ? 'Copied ✓' : `Tap the code to copy it · valid for ${mmss}`}</p>
      <p class="wait"><span class="dot"></span> Waiting for you to enter it… Nothing else to do here: MiSalaTV notices by itself.</p>
      <div class="row">
        <a class="primary" href={run.direct || run.url} target="_blank" rel="noopener noreferrer">Open {name}{run.direct ? ' with the code' : ''}</a>
        <button class="ghost" onclick={cancel}>Cancel</button>
      </div>
    {/if}
  </div>
</dialog>

<style>
  dialog { padding: 0; border: 1px solid var(--line, var(--track)); border-radius: 18px; background: #16131b; color: var(--text);
    width: min(440px, calc(100vw - 32px)); box-shadow: 0 30px 80px rgba(0, 0, 0, 0.6); }
  dialog::backdrop { background: rgba(0, 0, 0, 0.6); }
  .box { padding: 22px; display: flex; flex-direction: column; gap: 14px; }
  h2 { margin: 0; display: flex; align-items: center; gap: 10px; font-size: 20px; }
  ol { margin: 0; padding-left: 20px; display: flex; flex-direction: column; gap: 6px; color: #e3d6ea; font-size: 14px; line-height: 1.45; }
  a { color: var(--accent); }
  .codes { display: flex; gap: 12px; align-items: center; }
  .codes .code { flex: 1; }
  .qr { border-radius: 10px; background: #000; padding: 6px; flex: none; } /* Plex draws it white on transparent */
  .code { align-self: stretch; padding: 16px; border-radius: 14px; border: 1px dashed rgba(255, 255, 255, 0.25);
    background: rgba(255, 255, 255, 0.05); color: var(--text); font: 700 34px/1 ui-monospace, monospace; letter-spacing: 0.18em;
    text-align: center; cursor: copy; }
  .tip { margin: 0; color: #a995b6; font-size: 13px; }
  .small { text-align: center; margin-top: -6px; }
  .warn { margin: 0; color: var(--accent); }
  .wait { margin: 0; display: flex; align-items: center; gap: 8px; font-size: 13px; color: #cdb9d8; }
  .dot { width: 8px; height: 8px; border-radius: 4px; background: var(--ok); animation: pulse 1.6s infinite; flex: none; }
  @keyframes pulse { 50% { opacity: 0.3; } }
  .row { display: flex; gap: 10px; flex-wrap: wrap; }
  .primary, .ghost { display: inline-flex; align-items: center; justify-content: center; min-height: 44px; padding: 0 18px;
    border-radius: 12px; font-weight: 700; font-size: 14px; text-decoration: none; }
  .primary { background: var(--text); color: #0b0c0f; border: 0; }
  .ghost { background: transparent; color: var(--text); border: 1px solid rgba(255, 255, 255, 0.2); }
</style>
