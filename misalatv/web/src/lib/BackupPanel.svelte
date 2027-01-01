<script lang="ts">
  // Settings: keep a daily encrypted copy in your account (off until you
  // choose it), save the whole history to a file, and bring either back.
  import { onMount } from 'svelte'
  import { api, type CloudCopy, type CopyState } from './api'
  import { dayLabel } from './format'
  import { toast } from './store.svelte'

  let { open = false }: { open?: boolean } = $props()

  let input: HTMLInputElement
  let busy = $state(false)
  let st = $state<CopyState>()
  let copies = $state<CloudCopy[]>()
  let listErr = $state('')
  let code = $state('') // on screen
  let choosing = $state(false) // seeing the code before turning it on
  let bringing = $state('') // the copy being restored
  let typed = $state('')
  let err = $state('')
  let failed = $state(0) // draws the choice again as it is, when changing it failed

  const say = (e: unknown) => { const t = (e as Error).message; return t.charAt(0).toUpperCase() + t.slice(1) }
  const when = (iso: string) => {
    const d = new Date(iso)
    return `${dayLabel(+d, Date.now()).replace(/ · .*/, '')}, ${d.toLocaleTimeString([], { hour: 'numeric', minute: '2-digit' })}`
  }
  const kb = (n: number) => (n < 1 << 20 ? `${Math.max(1, Math.round(n / 1024))} KB` : `${(n / (1 << 20)).toFixed(1)} MB`)

  async function load() {
    try { st = await api.copy() } catch { st = undefined; return }
    if (!st.linked) { copies = undefined; return }
    try { copies = (await api.copies()).copies; listErr = '' } catch (e) { listErr = say(e) }
  }
  onMount(() => {
    let was: CopyState | undefined
    const t = setInterval(async () => {
      // the first copy is on its way, or the account was linked just now
      if (document.hidden) return
      was = st
      const s = await api.copy().catch(() => undefined)
      if (s && JSON.stringify(s) !== JSON.stringify(was)) load()
    }, 3000)
    load()
    return () => clearInterval(t)
  })

  async function act(f: () => Promise<unknown>) {
    busy = true
    err = ''
    try { await f(); await load() } catch (e) { err = say(e); failed++ } finally { busy = false }
  }
  const choose = () => act(async () => { code = (await api.copyCode()).code; choosing = true })
  const turnOn = () => act(async () => { await api.setCopy(true); choosing = false; code = '' })
  const showCode = () => (code ? (code = '') : act(async () => { code = (await api.copyCode()).code }))
  const now = () => act(async () => { await api.copyNow(); toast('Copy kept in your account') })
  function turnOff() {
    choosing = false
    code = ''
    if (st?.on) act(() => api.setCopy(false))
  }
  function removeAll() {
    if (!confirm('Turn it off and delete this computer’s copies from your account? It cannot be undone, and your recovery code stops working.')) return
    code = ''
    act(() => api.deleteCopies())
  }
  function removeOne(c: CloudCopy) {
    if (confirm(`Delete the copy of ${c.name} from ${when(c.at)}? It cannot be undone.`)) act(() => api.deleteCopy(c.id))
  }
  async function copyCode() {
    try { await navigator.clipboard.writeText(code); toast('Code copied: keep it somewhere safe') } catch { toast('Select the code and copy it') }
  }

  function toAccount(e: Event) {
    const d = document.getElementById('cloud') as HTMLDetailsElement | null
    if (!d) return
    e.preventDefault()
    d.open = true
    d.scrollIntoView({ block: 'center' })
  }
  function restarting() {
    toast('History restored. misala.tv is starting again…')
    setTimeout(() => location.reload(), 4000)
  }
  async function bring(c: CloudCopy) {
    if (!confirm(`Replace the history on this computer with the copy of ${c.name} from ${when(c.at)}? What misala.tv recorded here since then is lost. Your sign-ins and linked devices stay.`)) return
    busy = true
    err = ''
    try { await api.restoreCopy(c.id, typed.trim()); restarting() } catch (e) { busy = false; err = say(e) }
  }
  // this computer has the code of its own copies; any other needs it typed
  function start(c: CloudCopy) {
    err = ''
    typed = ''
    if (c.here && st?.has_code) { bringing = ''; bring(c) }
    else bringing = bringing === c.id ? '' : c.id
  }

  async function restore() {
    const f = input.files?.[0]
    input.value = ''
    if (!f) return
    if (!confirm(`Replace your history with the one in ${f.name}? What misala.tv recorded since that backup is lost. Your sign-ins and linked devices stay.`)) return
    busy = true
    try { await api.restoreBackup(f); restarting() } catch (e) { busy = false; toast((e as Error).message) }
  }
</script>

<details class="step" id="backup" {@attach (d) => { d.open = open }}>
  <summary><h2>Backup {#if st?.on}{#if st.error}<span class="pill warn">The last copy failed</span>{:else}<span class="pill on">Every day</span>{/if}{/if}</h2></summary>
  <div class="body">
    <p class="tip">Your history lives on this computer (or TV). Keep a copy, to bring it back if you move to another computer or something goes wrong.
      It has your history, lists, ratings and settings, and <b>no passwords or sign-ins</b>.</p>

    {#if st}
      {#key failed}
      <fieldset disabled={busy}>
        <legend>Where the copy goes</legend>
        <label><input type="radio" name="copy" checked={!st.on && !choosing} onchange={turnOff} />
          <span><b>Only this computer</b><small>Nothing leaves it. You save a file when you want.</small></span></label>
        <label class:no={!st.linked || (st.away && !st.on)}><input type="radio" name="copy" checked={st.on || choosing} disabled={!st.linked || (st.away && !st.on)} onchange={choose} />
          <span><b>My account too, encrypted, every day</b><small>{#if !st.linked}Connect <a href="#/setup" onclick={toAccount}>your account</a> first.{:else if st.away && !st.on}You are in through misala.tv, and your recovery code never goes through the internet. On the computer it runs on, turn it on at <a href="{st.home}/#/setup" target="_blank" rel="noopener">{st.home?.replace('http://', '')}</a>.{:else}Locked on this computer before it leaves: misala.tv cannot read it.{/if}</small></span></label>
      </fieldset>
      {/key}
    {/if}

    {#if choosing}
      <div class="note">
        <p><b>Write down your recovery code</b></p>
        <p class="code">{code}</p>
        <p class="small">It is the only way to open your copies on another computer. If you lose the code and this computer, nobody can open them: not even us.</p>
        <div class="row">
          <button class="primary" disabled={busy} onclick={turnOn}>I saved it, turn it on</button>
          <button class="ghost" onclick={copyCode}>Copy the code</button>
          <button class="ghost" onclick={turnOff}>Cancel</button>
        </div>
      </div>
    {:else if st?.on}
      <div class="note">
        <p>{#if st.working || (!st.last && !st.error)}Making a copy…{:else if st.last}Last copy: <b>{when(st.last)}</b>{:else}No copy yet{/if}</p>
        {#if st.error}<p class="err">{say(new Error(st.error))}. It is tried again every hour.</p>{/if}
        {#if code}<p class="code">{code}</p>{/if}
        <div class="row">
          <button class="ghost" disabled={busy || st.working} onclick={now}>Copy now</button>
          {#if !st.away}<button class="ghost" disabled={busy} onclick={showCode}>{code ? 'Hide my code' : 'Show my code'}</button>{/if}
          <button class="ghost" disabled={busy} onclick={removeAll}>Turn off and delete</button>
        </div>
      </div>
    {/if}
    {#if err && !bringing}<p class="err" role="alert">{err}</p>{/if}
    {#if listErr && st?.on}<p class="small">Your copies cannot be listed now: {listErr}</p>{/if}

    {#if copies?.length}
      <h3>Copies in your account</h3>
      <ul>
        {#each copies as c (c.id)}
          <li>
            <div class="dn"><b>{when(c.at)}</b><span>{c.name}{c.here ? ' (this computer)' : ''} · {kb(c.size)}</span></div>
            {#if !st?.away}<button class="ghost" disabled={busy} onclick={() => start(c)}>Restore</button>{/if}
            <button class="ghost" disabled={busy} onclick={() => removeOne(c)}>Delete</button>
            {#if bringing === c.id}
              <form onsubmit={(e) => { e.preventDefault(); bring(c) }}>
                <input bind:value={typed} placeholder="Your recovery code" aria-label="Your recovery code" autocomplete="off" autocapitalize="characters" spellcheck="false" />
                <button class="primary" disabled={busy || !typed.trim()}>{busy ? 'Restoring…' : 'Open and restore'}</button>
                {#if err}<p class="err" role="alert">{err}</p>{/if}
              </form>
            {/if}
          </li>
        {/each}
      </ul>
    {/if}

    <h3>In a file</h3>
    <div class="row">
      <a class="primary" href="api/v1/backup" download>Download a backup</a>
      <input bind:this={input} type="file" accept=".db,application/vnd.sqlite3,application/x-sqlite3,application/octet-stream" hidden onchange={restore} />
      <button class="ghost" disabled={busy} onclick={() => input.click()}>{busy && !bringing ? 'One moment…' : 'Restore from a file'}</button>
    </div>
  </div>
</details>

<style>
  fieldset { display: grid; gap: 12px; margin: 0; padding: 0; border: 0; }
  legend, h3 { margin: 0; padding: 0; font-size: 14px; font-weight: 600; letter-spacing: 0; }
  legend { margin-bottom: 10px; }
  h3 { margin-top: 10px; }
  label { display: flex; gap: 12px; align-items: flex-start; cursor: pointer; }
  label.no { cursor: default; }
  label.no b { color: var(--muted); }
  label input { width: 17px; height: 17px; margin: 2px 0 0; flex: none; accent-color: var(--text); }
  label b { display: block; font-weight: 500; font-size: 15px; }
  small, .small { color: var(--muted); font-size: 13px; }
  .note { display: grid; gap: 12px; }
  .note p { margin: 0; }
  .code { font-size: clamp(17px, 4.6vw, 24px); font-weight: 600; letter-spacing: 0.06em; font-variant-numeric: tabular-nums; user-select: all; overflow-wrap: anywhere; }
  ul { list-style: none; margin: 0; padding: 0; }
  li { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; padding: 12px 0; border-top: 1px solid var(--line); }
  li:first-child { border-top: 0; }
  li .dn { flex: 1 1 200px; }
  li button { min-height: 36px; padding: 0 14px; font-size: 13px; }
  form { flex-basis: 100%; display: flex; flex-wrap: wrap; gap: 8px; }
  form input { flex: 1 1 260px; text-transform: uppercase; }
  form input::placeholder { text-transform: none; }
  form .err { flex-basis: 100%; }
  @media (max-width: 640px) { li .dn { flex-basis: 100%; } }
</style>
