<script lang="ts">
  import { dateText } from './format'
  import { onMount } from 'svelte'
  import { api, type FoundDevice, type NetflixStatus, type PrimeStatus, type CloudState, type RemoteState, type SetupChange, type SetupState } from './api'
  import Logo from './Logo.svelte'
  import ImportPanel from './ImportPanel.svelte'
  import BackupPanel from './BackupPanel.svelte'
  import JellyfinSetup from './JellyfinSetup.svelte'
  import KodiSetup from './KodiSetup.svelte'
  import EmbySetup from './EmbySetup.svelte'
  import SignInDialog from './SignInDialog.svelte'
  import { app, go, loadHistory, loadStatus, toast } from './store.svelte'

  const KIND: Record<string, string> = { webos: 'LG webOS TV (no longer read)', androidtv: 'Android TV / Google TV', plex: 'Plex server', browser: 'Browser', jellyfin: 'Jellyfin server', kodi: 'Kodi' }

  let found = $state<FoundDevice[]>()
  let scanning = $state(false)
  let names = $state<Record<string, string>>({})
  let adding = $state<string>()
  let manual = $state({ kind: 'androidtv', host: '', name: '' })
  let showManual = $state(false)
  let netflix = $state<NetflixStatus>()
  let prime = $state<PrimeStatus>()
  let signingIn = $state<{ key: string; name: string }>()
  let remote = $state<RemoteState>()
  // codes typed for devices that show their own (typed requests)
  let pairCodes = $state<Record<string, string>>({})
  let cloud = $state<CloudState>()
  let cloudBusy = $state(false)
  let serverName = $state('')
  let nameEdited = $state(false)
  async function loadCloud() {
    try {
      const was = cloud?.state
      cloud = await api.cloud()
      if (!nameEdited) serverName = cloud.name ?? ''
      if (was === 'waiting' && cloud.state === 'linked') { toast(`Linked to ${cloud.account}`); loadStatus() }
    } catch { /* next time */ }
  }
  async function linkCloud() {
    cloudBusy = true
    try { cloud = await api.linkCloud() } catch (e) { toast((e as Error).message) } finally { cloudBusy = false }
  }
  async function renameServer(ev: Event) {
    ev.preventDefault()
    cloudBusy = true
    try {
      cloud = await api.renameCloud(serverName)
      serverName = cloud.name ?? ''
      nameEdited = false
      toast(`This computer is “${serverName}”`)
      loadStatus()
    } catch (e) { toast((e as Error).message) } finally { cloudBusy = false }
  }
  async function unlinkCloud() {
    if (!confirm(`Unlink this MiSalaTV from ${cloud?.account}? You can link it again any time.`)) return
    cloudBusy = true
    try { cloud = await api.unlinkCloud(); loadStatus() } catch (e) { toast((e as Error).message) } finally { cloudBusy = false }
  }
  let remoteBusy = $state(false)
  async function loadRemote() { try { remote = await api.remote() } catch { /* next time */ } }
  async function setRemote(on: boolean) {
    remoteBusy = true
    try {
      remote = await api.setRemote(on)
      toast(remote.error || (on ? 'MiSalaTV is open to your home network' : 'MiSalaTV is only on this computer again'))
    } catch (e) { toast((e as Error).message) } finally { remoteBusy = false }
  }
  async function forgetRemote(id: string, name: string) {
    if (!confirm(`Take ${name}'s access away? It has to be allowed again to open MiSalaTV.`)) return
    try { remote = await api.forgetRemote(id); toast(`${name} can no longer open MiSalaTV`) } catch (e) { toast((e as Error).message) }
  }
  onMount(() => { loadRemote(); loadCloud(); const t = setInterval(() => { loadRemote(); if (cloud?.state === 'waiting') loadCloud() }, 3000); return () => clearInterval(t) })
  const when = (iso?: string) => (iso ? dateText(new Date(iso), { day: 'numeric', month: 'short', year: 'numeric' }) : '')
  async function signedIn(name: string, ok: boolean) {
    signingIn = undefined
    if (!ok) return
    for (let i = 0; i < 30; i++) {
      try { setup = await api.setup(); break } catch { await new Promise(r => setTimeout(r, 500)) }
    }
    await loadStatus()
    toast(name === 'Plex' ? 'Connected to Plex: what you watch there is imported from now on' : `Connected to ${name}: identified titles go there from now on`)
  }
  async function signOut(key: string, name: string) {
    if (!confirm(`Sign MiSalaTV out of ${name}? It stops sending there until you connect again.`)) return
    saving = key
    try {
      await api.signOut(key)
      for (let i = 0; i < 30; i++) {
        await new Promise(r => setTimeout(r, 600))
        try { setup = await api.setup(); break } catch { /* restarting */ }
      }
      toast(`Signed out of ${name}`)
    } catch (e) { toast((e as Error).message) } finally { saving = undefined }
  }
  let autoScanned = false
  // a first run: look for TVs right away (once the status says there are none)
  $effect(() => { if (app.status && !autoScanned && !tvs.length) { autoScanned = true; scan() } })

  let busyTest = $state<number>()
  async function setTest(d: { id: number; name: string }, test: boolean) {
    busyTest = d.id
    try {
      await api.setDeviceTest(d.id, test)
      toast(test ? `${d.name} is in test mode: its sessions stay apart. MiSalaTV restarts…` : `${d.name} counts as yours from now on; what it played in test mode stays apart. MiSalaTV restarts…`)
      setTimeout(() => { loadStatus(); loadHistory() }, 2500)
    } catch (e) { toast((e as Error).message) } finally { busyTest = undefined }
  }
  // the name being typed for a browser, by its id
  let renaming = $state<{ id: number; name: string }>()
  async function renameBrowser(ev: Event) {
    ev.preventDefault()
    if (!renaming) return
    const { id, name } = renaming
    busyTest = id
    try {
      await api.renameBrowser(id, name)
      renaming = undefined
      await loadStatus()
      loadHistory()
      toast(`Saved: it shows as “${app.status?.devices.find(d => d.id === id)?.name ?? name}” now`)
    } catch (e) { toast((e as Error).message) } finally { busyTest = undefined }
  }
  async function removeBrowser(d: { id: number; name: string; kind: string }) {
    if (!confirm(`Remove ${d.name}? It stops sending what it plays; what it already played stays in your history.`)) return
    busyTest = d.id
    try {
      await (d.kind === 'kodi' ? api.removeKodi(d.id) : api.removeBrowser(d.id))
      toast(`${d.name} was removed. MiSalaTV restarts…`)
      setTimeout(() => { loadStatus() }, 2500)
    } catch (e) { toast((e as Error).message) } finally { busyTest = undefined }
  }
  async function unlinkApp(d: { id: number; name: string }) {
    if (!confirm(`Unlink the MiSalaTV app on ${d.name}? It stops reporting here until you link it again with a code.`)) return
    busyTest = d.id
    try {
      await api.unlinkApp(d.id)
      toast(`The app on ${d.name} was unlinked.`)
      loadStatus()
    } catch (e) { toast((e as Error).message) } finally { busyTest = undefined }
  }
  const tvs = $derived(app.status?.devices.filter(d => d.kind !== 'plex' && d.kind !== 'jellyfin' && d.kind !== 'emby' && d.kind !== 'kodi') ?? [])
  const waiting = $derived(tvs.filter(d => d.state?.state === 'waiting'))

  async function scan() {
    scanning = true
    try {
      found = await api.scan()
      for (const f of found) names[f.host] ??= f.name
    } catch (e) { toast(`Could not look: ${(e as Error).message}`) }
    finally { scanning = false }
  }
  async function add(kind: string, host: string, name: string) {
    adding = host
    try {
      await api.addDevice(kind, host, name)
      toast(`Added ${name || KIND[kind]}. Allow the connection on the TV.`)
      await loadStatus()
      if (found) found = found.map(f => (f.host === host ? { ...f, added_as: name } : f))
      showManual = false
      manual = { kind: 'androidtv', host: '', name: '' }
    } catch (e) { toast((e as Error).message) }
    finally { adding = undefined }
  }

  let nfTimer: ReturnType<typeof setTimeout>
  async function loadNetflix() {
    try { netflix = await api.netflix() } catch { /* offline banner */ }
    clearTimeout(nfTimer)
    if (netflix?.connecting) nfTimer = setTimeout(loadNetflix, 2000)
  }
  async function connect() {
    try { netflix = await api.connectNetflix(); loadNetflix() } catch (e) { toast((e as Error).message) }
  }

  let pvTimer: ReturnType<typeof setTimeout>
  async function loadPrime() {
    try { prime = await api.prime() } catch { /* offline banner */ }
    clearTimeout(pvTimer)
    if (prime?.connecting) pvTimer = setTimeout(loadPrime, 2000)
  }
  async function connectPrime(pick = false) {
    try { prime = await api.connectPrime(pick); loadPrime() } catch (e) { toast((e as Error).message) }
  }
  async function confirmPrime() {
    try { prime = await api.confirmPrime() } catch (e) { toast((e as Error).message) }
  }
  const pvProfile = $derived(prime?.reading || prime?.profile || '')
  const pvMany = $derived((prime?.profiles?.length ?? 0) > 1)

  // ---- the assistant's own settings (language, keys, Plex, Netflix, Trakt/Simkl)
  const LANGS: [string, string][] = [['es-MX', 'Español (México)'], ['es-ES', 'Español (España)'], ['en-US', 'English (US)'],
    ['en-GB', 'English (UK)'], ['pt-BR', 'Português (Brasil)'], ['fr-FR', 'Français'], ['de-DE', 'Deutsch'], ['it-IT', 'Italiano']]
  let setup = $state<SetupState>()
  let saving = $state<string>()
  let lang = $state('')
  let country = $state('')
  let tmdbKey = $state('')
  let plexUrl = $state('')
  let plexToken = $state('')
  // the side index: each section, by group; the one on screen is marked
  const INDEX: [string, [string, string][]][] = [
    ['General', [['s-lang', 'Language and country']]],
    ['Devices', [['s-devices', 'Your devices']]],
    ['Sources', [['s-plex', 'Plex'], ['s-jellyfin', 'Jellyfin'], ['s-emby', 'Emby'], ['s-kodi', 'Kodi'], ['s-netflix', 'Netflix'], ['s-prime', 'Prime Video']]],
    ['Sharing', [['s-sends', 'Where it sends']]],
    ['Access', [['cloud', 'misala.tv'], ['remote', 'Remote access']]],
    ['Data', [['s-pay', 'What you pay'], ['s-import', 'Import history'], ['s-backup', 'Backup']]],
  ]
  let here = $state('s-lang')
  function jump(e: Event, id: string) {
    e.preventDefault() // the route stays #/setup
    document.getElementById(id)?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    here = id
  }
  onMount(() => {
    const ids = INDEX.flatMap(([, items]) => items.map(([id]) => id))
    const seen = new IntersectionObserver((entries) => {
      for (const en of entries) if (en.isIntersecting) here = en.target.id
    }, { rootMargin: '-15% 0px -70% 0px' })
    const watch = () => ids.forEach(id => { const el = document.getElementById(id); if (el) seen.observe(el) })
    const t = setTimeout(watch, 300) // the sections appear once the settings load
    return () => { clearTimeout(t); seen.disconnect() }
  })
  let plexAsk = $state(false) // detection could not read the token: ask for it

  function browserLang() {
    const n = navigator.language || 'en-US'
    return LANGS.find(([k]) => k === n)?.[0] ?? LANGS.find(([k]) => k.startsWith(n.slice(0, 2) + '-'))?.[0] ?? 'en-US'
  }
  async function loadSetup() {
    try {
      setup = await api.setup()
      lang ||= setup.language || browserLang()
      country ||= setup.country
      plexUrl ||= setup.plex.url
    } catch { /* offline banner */ }
  }
  // Saving restarts MiSalaTV to use the change; wait until it answers again.
  async function save(step: string, ch: SetupChange, done?: string) {
    saving = step
    try {
      setup = await api.applySetup(ch)
      await new Promise(r => setTimeout(r, 900))
      for (let i = 0; i < 30; i++) {
        try { setup = await api.setup(); break } catch { await new Promise(r => setTimeout(r, 500)) }
      }
      await loadStatus()
      if (done) toast(done)
      return true
    } catch (e) { toast((e as Error).message); return false }
    finally { saving = undefined }
  }
  const langSaved = $derived(!!setup?.language)
  async function saveLang() { await save('lang', { language: lang, region: country.trim().toUpperCase() }, 'Saved') }
  async function saveKey() { if (await save('tmdb', { tmdb_key: tmdbKey.trim() }, 'TMDB key works')) tmdbKey = '' }
  async function connectPlex(detect: boolean) {
    const ok = await save('plex', { plex: { url: plexUrl.trim(), token: plexToken.trim(), detect } }, 'Plex connected')
    if (ok) { plexToken = ''; plexAsk = false } else if (detect) plexAsk = true
  }
  async function finish() { if (await save('done', { done: true })) go('home') }

  onMount(() => {
    loadSetup()
    loadNetflix()
    loadPrime()
    const t = setInterval(loadStatus, 3000) // see a new TV connect as soon as you accept it
    return () => { clearInterval(t); clearTimeout(nfTimer); clearTimeout(pvTimer) }
  })
</script>

<div class="page" class:first={setup?.needed}>
  <header>
    {#if setup?.needed}
      <h1>Welcome to MiSalaTV</h1>
      <p>A few steps, each optional and each saved as you go. MiSalaTV starts recording as soon as one TV is connected.</p>
    {:else}
      <h1>Settings</h1>
      <p>Change anything here at any time. MiSalaTV restarts by itself to use it.</p>
    {/if}
  </header>

  {#if setup && !setup.needed}
  <nav class="index" aria-label="Settings sections">
    {#each INDEX as [group, items] (group)}
      <p>{group}</p>
      {#each items as [id, label] (id)}<a href="#/setup" onclick={(e) => jump(e, id)} class:here={here === id}>{label}</a>{/each}
    {/each}
  </nav>
  {/if}
  <div class="content">

  {#if setup}
  <h3 class="group">General</h3>
  <section class="step" id="s-lang">
    <div class="num" aria-hidden="true"></div>
    <div class="body">
      <h2>Language and country {#if langSaved}<span class="pill on">Saved</span>{/if}</h2>
      <p class="tip">Titles, episode names and posters come in this language. The country decides which catalog each app has, so MiSalaTV can recognize a title from the app it plays on.</p>
      <form class="manual" onsubmit={(e) => { e.preventDefault(); saveLang() }}>
        <select bind:value={lang} aria-label="Language">
          {#each LANGS as [k, name] (k)}<option value={k}>{name}</option>{/each}
        </select>
        <input class="short" bind:value={country} maxlength="2" placeholder="MX" aria-label="Country (two letters)" />
        <button class="primary" type="submit" disabled={saving === 'lang'}>{saving === 'lang' ? 'Saving…' : 'Save'}</button>
      </form>
      <label class="live vpn" title="With a VPN you can watch your services' catalogs in other countries">
        <input type="checkbox" role="switch" checked={setup.vpn} disabled={saving === 'vpn'}
          onchange={(e) => save('vpn', { vpn: e.currentTarget.checked }, e.currentTarget.checked ? 'Other countries count: with your VPN' : 'Only your country counts')} />
        <span>I use a VPN <small>· your list and Where to watch also count your services in other countries</small></span>
      </label>
    </div>
  </section>

  <!-- Looking titles up uses MiSalaTV's own TMDB key: the step shows only
       in a copy built without one, until a key is given. -->
  {#if !setup.tmdb.built_in && !setup.tmdb.set}
  <section class="step">
    <div class="num" aria-hidden="true"></div>
    <div class="body">
      <h2>TMDB key</h2>
        <p class="tip">MiSalaTV looks titles up on <a href="https://www.themoviedb.org" target="_blank" rel="noreferrer">TMDB</a>. Without a key it still records, but cannot recognize anything. A key is free:
          sign in at TMDB, open <a href="https://www.themoviedb.org/settings/api" target="_blank" rel="noreferrer">Settings → API</a>, and copy the <b>API Key</b>.</p>
        <form class="manual" onsubmit={(e) => { e.preventDefault(); saveKey() }}>
          <input bind:value={tmdbKey} placeholder="Paste your TMDB API key" aria-label="TMDB API key" autocomplete="off" required />
          <button class="primary" type="submit" disabled={!tmdbKey.trim() || saving === 'tmdb'}>{saving === 'tmdb' ? 'Checking…' : 'Check and save'}</button>
        </form>
    </div>
  </section>
  {/if}
  {/if}

  <h3 class="group">Devices</h3>
  <section class="step" id="s-devices">
    <div class="num" aria-hidden="true"></div>
    <div class="body">
      <h2>Your devices {#if tvs.length}<span class="pill">{tvs.length} {tvs.length === 1 ? 'device' : 'devices'}</span>{/if}</h2>
      <p class="tip">MiSalaTV listens to Android TV / Google TV boxes and TVs on your network (Sony, TCL, Hisense, Philips and others run Google TV). Nothing to install on them.</p>

      {#if tvs.length}
        <ul class="devs">
          {#each tvs as d (d.id)}
            <li>
              <span class="dot {d.state?.state ?? ''}"></span>
              {#if renaming?.id === d.id}
              <form class="rename" onsubmit={renameBrowser}>
                <!-- svelte-ignore a11y_autofocus -->
                <input bind:value={renaming.name} maxlength="40" placeholder={d.linked ?? d.name} aria-label="Name of this browser" autofocus
                  onkeydown={(e) => { if (e.key === 'Escape') renaming = undefined }} />
                <button class="primary" disabled={busyTest === d.id}>Save</button>
                <button class="ghost" type="button" onclick={() => (renaming = undefined)}>Cancel</button>
                <small>Work, Laptop, Home… Empty = {d.linked ?? d.name}</small>
              </form>
              {:else}
              <div class="dn"><b>{d.name}</b><span>{KIND[d.kind] ?? d.kind}{d.state?.model ? ` · ${d.state.model}` : ''}</span></div>
              <span class="ds">
                {#if !d.state}—
                {:else if d.state.state === 'waiting'}Waiting for you to accept on the TV
                {:else if d.state.state === 'off' && d.kind === 'phoneapp'}Linked · nothing playing (a phone reports only while a video plays)
                {:else if d.state.state === 'off'}Off or unreachable
                {:else if d.state.state === 'playing' || d.state.state === 'paused'}Connected · {d.state.app ?? d.state.state}
                {:else}Connected{/if}
              </span>
              {#if app.status?.test_mode}<!-- test_mode = true in config.toml, or a device in test mode -->
              <label class="testsw" title="Keep what it plays apart from your history: nothing goes to Trakt, Simkl or Discord. You see it in History → Test devices">
                <input type="checkbox" checked={!!d.test} disabled={busyTest === d.id} onchange={e => setTest(d, (e.currentTarget as HTMLInputElement).checked)} />
                Test mode
              </label>
              {/if}
              {#if d.kind === 'browser'}
                <button class="ghost" disabled={busyTest === d.id} onclick={() => (renaming = { id: d.id, name: d.name })}>Rename</button>
              {/if}
              {#if d.kind === 'browser' || d.kind === 'kodi'}
                <button class="ghost" disabled={busyTest === d.id} onclick={() => removeBrowser(d)}>Remove</button>
              {:else if d.state?.app_linked}
                <button class="ghost" disabled={busyTest === d.id} onclick={() => unlinkApp(d)} title="Its MiSalaTV app stops reporting here until you link it again with a code">Unlink app</button>
              {/if}
              {/if}
            </li>
          {/each}
        </ul>
      {/if}

      {#if waiting.length}
        <div class="note">
          {#each waiting as d (d.id)}
            <p><b>{d.name}:</b>
              the TV asks <b>“Allow network debugging?”</b>. Tick <b>Always allow from this computer</b> and choose <b>Allow</b>.
            </p>
          {/each}
        </div>
      {/if}

      <div class="row">
        <button class="primary" onclick={scan} disabled={scanning}>{scanning ? 'Looking on your network…' : found ? 'Look again' : 'Look for devices'}</button>
        <button class="ghost" onclick={() => (showManual = !showManual)}>Add by IP address</button>
      </div>

      {#if found}
        {#if found.length}
          <ul class="found">
            {#each found as f (f.host)}
              <li>
                <div class="fl">
                  <Logo slug={undefined} size={34} fallback="A" />
                  <div class="dn"><b>{f.name}</b><span>{KIND[f.kind]} · {f.host}{f.model ? ` · ${f.model}` : ''}</span></div>
                </div>
                {#if f.added_as}
                  <span class="added">✓ Added as {f.added_as}</span>
                {:else if f.kind === 'androidtv' && !f.adb}
                  <span class="warn">Network debugging is off on this TV: see below</span>
                {:else}
                  <div class="fa">
                    <input aria-label="Name for {f.host}" bind:value={names[f.host]} />
                    <button class="primary" disabled={adding === f.host} onclick={() => add(f.kind, f.host, names[f.host])}>{adding === f.host ? 'Adding…' : 'Add'}</button>
                  </div>
                {/if}
              </li>
            {/each}
          </ul>
        {:else}
          <p class="tip">No devices answered. Make sure they are on and on the same network as this computer, or add one by its IP address.</p>
        {/if}
        {#if found.some(f => f.kind === 'androidtv' && !f.adb)}
          <div class="note">
            <p><b>Turning on network debugging on Android TV / Google TV:</b> Settings → System → About → select <b>Android TV OS build</b> seven times.
              Then Settings → System → Developer options → turn on <b>USB debugging</b> (and <b>Network debugging</b> if the TV lists it). Look again afterwards.</p>
          </div>
        {/if}
      {/if}

      {#if showManual}
        <form class="manual" onsubmit={(e) => { e.preventDefault(); add(manual.kind, manual.host, manual.name) }}>
          <input bind:value={manual.host} placeholder="IP address, like 192.168.1.20" aria-label="IP address" required />
          <input bind:value={manual.name} placeholder="Name (Living room TV)" aria-label="Name" />
          <button class="primary" type="submit" disabled={!manual.host.trim() || !!adding}>Add</button>
        </form>
      {/if}
    </div>
  </section>

  {#if setup}
  <h3 class="group">Sources</h3>
  <section class="step" id="s-plex">
    <div class="num" aria-hidden="true"></div>
    <div class="body">
      <h2><Logo slug="plex" size={26} /> Plex {#if setup.plex.on || setup.plex.account}<span class="pill on">Connected</span>{/if}</h2>
      {#if setup.plex.on}
        <p class="ok">✓ Your Plex server is linked: exact titles, and what you watch on any device.</p>
        <p class="tip">Plex on your TV box is matched exactly too, on your server and on any server shared with you.</p>
        <details class="more"><summary>How it works</summary>
          <p class="tip">No webhook and no Plex Pass: MiSalaTV asks Plex itself, with your Plex token. Every few seconds it reads what is playing
          (the <b>Now playing</b> card and your Discord status), and every 5 minutes it brings in what Plex recorded as watched, from Plex's own
          database on this computer. Those go to Trakt and Simkl as they are, because Plex already marked them as watched.</p></details>
        <div class="row"><button class="ghost" disabled={saving === 'plex'} onclick={() => save('plex', { plex: { off: true } }, 'Plex disconnected')}>Disconnect</button></div>
      {:else if setup.plex.account}
        <p class="ok">✓ Your Plex account is connected: what you play in Plex on your TV box gets its exact title, from the server it plays from (yours or one shared with you, even far away).</p>
        <p class="tip">The Plex app on the box only says a name ("Hope"); Plex notes what your account played and when, so MiSalaTV picks the right one.
          {setup.plex.found ? 'A Plex server also answers on this computer: if it is yours, Connect again links it too, for what you watch on other devices.' : ''}</p>
        <div class="row">
          {#if setup.plex.found}<button class="primary" onclick={() => (signingIn = { key: 'plex', name: 'Plex' })}>Connect again</button>{/if}
          <button class="ghost" disabled={saving === 'plex'} onclick={() => save('plex', { plex: { off: true } }, 'Plex disconnected')}>Disconnect</button>
        </div>
      {:else}
        <p class="tip"><b>Connect Plex</b> to get the exact title every time, from the server you play from, yours or one shared with you, here or far away.
          You sign in with a code on plex.tv/link, like a Plex app on a TV: no password, no token to look for.</p>
        <details class="more"><summary>Why connect it</summary>
          <p class="tip">Plex on your TV box is already read like any other app, with nothing to set up. But the box only says a name: when two titles share it
          ("Hope", 2013 and 2026), MiSalaTV guesses the newest and waits for you to confirm. If you have your own server on this computer it is linked too:
          you also get what you watch on devices MiSalaTV cannot read (your phone, the web, other TVs). No webhook or Plex Pass.</p></details>
        <div class="row">
          <button class="primary" onclick={() => (signingIn = { key: 'plex', name: 'Plex' })}>Connect Plex</button>
          {#if !plexAsk}<button class="ghost" onclick={() => (plexAsk = true)}>Use a token instead</button>{/if}
        </div>
        {#if plexAsk}
          <form class="manual" onsubmit={(e) => { e.preventDefault(); connectPlex(false) }}>
            <input bind:value={plexUrl} placeholder="http://127.0.0.1:32400" aria-label="Plex address" />
            <input bind:value={plexToken} placeholder="Plex token" aria-label="Plex token" autocomplete="off" required />
            <button class="primary" type="submit" disabled={!plexToken.trim() || saving === 'plex'}>{saving === 'plex' ? 'Checking…' : 'Connect'}</button>
          </form>
          <p class="tip small">Your token: open Plex Web, pick any movie, ⋯ → Get Info → View XML. It is the <code>X-Plex-Token</code> at the end of the address that opens.</p>
        {/if}
      {/if}
    </div>
  </section>

  <section class="step" id="s-jellyfin">
    <div class="num" aria-hidden="true"></div>
    <div class="body">
      <h2><Logo slug="jellyfin" size={26} fallback="Jellyfin" /> Jellyfin</h2>
      <JellyfinSetup />
    </div>
  </section>

  <section class="step" id="s-emby">
    <div class="num" aria-hidden="true"></div>
    <div class="body">
      <h2><Logo slug="emby" size={26} fallback="Emby" /> Emby</h2>
      <EmbySetup />
    </div>
  </section>

  <section class="step" id="s-kodi">
    <div class="num" aria-hidden="true"></div>
    <div class="body">
      <h2><Logo slug="kodi" size={26} fallback="Kodi" /> Kodi</h2>
      <KodiSetup />
    </div>
  </section>

  <section class="step" id="s-netflix">
    <div class="num" aria-hidden="true"></div>
    <div class="body">
      <h2><Logo slug="netflix" size={26} /> Netflix {#if netflix?.profile}<span class="pill on">Connected</span>{:else if !setup.netflix}<span class="pill">Off</span>{/if}</h2>
      <p class="tip">Netflix on a TV does not say what is playing. MiSalaTV reads your account's viewing activity instead, with a window it opens to sign in. Your password never reaches MiSalaTV.</p>
      {#if !setup.netflix}
        <div class="row"><button class="primary" disabled={saving === 'netflix'} onclick={async () => { if (await save('netflix', { netflix: true })) loadNetflix() }}>{saving === 'netflix' ? 'Turning on…' : 'Use Netflix'}</button></div>
      {:else if netflix}
        {#if netflix.profile && !netflix.connecting}
          <p class="ok">✓ Connected as <b>{netflix.profile}</b></p>
        {:else if netflix.connecting}
          <p class="tip">{netflix.message || 'Opening Netflix…'} Sign in in the window that opened; it closes by itself.</p>
        {:else if netflix.error}
          <p class="warn">{netflix.error}</p>
        {/if}
        <div class="row">
          <button class="primary" onclick={connect} disabled={netflix.connecting}>{netflix.profile ? 'Connect again' : 'Connect Netflix'}</button>
          <button class="ghost" disabled={saving === 'netflix'} onclick={() => save('netflix', { netflix: false }, 'Netflix turned off')}>Turn off</button>
        </div>
      {/if}
    </div>
  </section>

  <section class="step" id="s-prime">
    <div class="num" aria-hidden="true"></div>
    <div class="body">
      <h2><Logo slug="prime" size={26} /> Prime Video {#if prime?.works}<span class="pill on">Connected</span>{:else if prime?.error}<span class="pill warn">{prime.error.includes('refusing') ? 'Waiting for Amazon' : 'Needs you'}</span>{/if}</h2>
      <p class="tip">Prime Video on a TV does not say what is playing either. MiSalaTV reads your account's watch history instead, with a window it opens to sign in. Your password never reaches MiSalaTV.</p>
      {#if prime}
        {#if prime.connecting}
          <p class="tip">{prime.message || 'Opening Prime Video…'}</p>
        {:else if prime.saved}
          {#if prime.works}<p class="ok">✓ Connected{#if pvProfile} · reads the history of <b>{pvProfile}</b>{/if}</p>
          {:else if prime.error}<p class="warn">{prime.error}</p>{/if}
          {#if pvMany && pvProfile && !prime.confirmed}
            <div class="ask">
              <p><b>Which Prime profile is used on the TV?</b> Each profile has its own history, and MiSalaTV reads one: now <b>{pvProfile}</b>. If the TV uses another, what you watch there is never found.</p>
              <div class="row">
                <button class="primary" onclick={confirmPrime}>Yes, the TV uses {pvProfile}</button>
                <button class="ghost" onclick={() => connectPrime(true)}>Choose another profile</button>
              </div>
            </div>
          {/if}
          {#if prime.unmatched > 0 && pvProfile}
            <p class="warn">{prime.unmatched === 1 ? 'A Prime viewing' : `${prime.unmatched} Prime viewings`} on the TV {prime.unmatched === 1 ? 'is' : 'are'} not in <b>{pvProfile}</b>'s history. If the TV uses another profile, choose it.</p>
          {/if}
          {#if pvMany}<p class="tip">Profiles on this account: {prime.profiles?.join(', ')}.</p>{/if}
        {:else if prime.error}
          <p class="warn">{prime.error}</p>
          {#if /signed|no longer works/i.test(prime.error)}<p class="tip">Amazon often signs sessions out when the TV's VPN changes country (US one moment, Canada the next): keep one country for Prime, and switch only with Prime closed.</p>{/if}
        {/if}
        <div class="row">
          {#if !prime.saved}
            <button class="primary" onclick={() => connectPrime()} disabled={prime.connecting}>Connect Prime Video</button>
          {:else}
            {#if pvMany && (prime.confirmed || prime.unmatched > 0)}<button class="ghost" onclick={() => connectPrime(true)} disabled={prime.connecting}>Choose another profile</button>{/if}
            <button class="ghost" onclick={() => connectPrime()} disabled={prime.connecting}>Connect again</button>
          {/if}
        </div>
      {/if}
    </div>
  </section>

  <h3 class="group">Sharing</h3>
  <section class="step" id="s-sends">
    <div class="num" aria-hidden="true"></div>
    <div class="body">
      <h2>Where it sends</h2>
      <p class="tip">Identified titles go to Trakt and Simkl by ID, once you watched most of them. MiSalaTV keeps your own history either way.</p>
      {#each [['trakt', 'Trakt', setup.trakt], ['simkl', 'Simkl', setup.simkl]] as const as [key, name, sk] (key)}
        <div class="sink">
          <Logo slug={key} size={30} />
          <div class="dn"><b>{name}</b>
            <span class:warn={sk.reconnect}>{sk.reconnect ? `Signed in${sk.account ? ` as ${sk.account}` : ''}, but read only: connect again to send` : sk.own ? `${sk.on ? 'On' : 'Off'} · signed in${sk.account ? ` as ${sk.account}` : ''}`
              : sk.on && sk.available ? `On${sk.via ? ` · signed in through ${sk.via}` : ''}` : sk.available ? `Ready · signed in through ${sk.via}` : sk.can_sign_in ? 'Not connected' : (sk.note || 'Sign-in from MiSalaTV is coming')}</span>
          </div>
          {#if sk.can_sign_in && (!sk.own || sk.reconnect)}
            <button class="primary" onclick={() => (signingIn = { key, name })}>{sk.reconnect ? 'Connect again' : 'Connect'}</button>
          {/if}
          {#if sk.on}
            <button class="ghost" disabled={saving === key} onclick={() => save(key, { [key]: false }, `${name} turned off`)}>Turn off</button>
          {:else if sk.available}
            <button class={sk.can_sign_in && !sk.own ? 'ghost' : 'primary'} disabled={saving === key} onclick={() => save(key, { [key]: true }, `Sending to ${name}`)}>{saving === key ? 'Turning on…' : 'Send here'}</button>
          {/if}
          {#if sk.own}
            <button class="ghost" disabled={saving === key} onclick={() => signOut(key, name)}>Sign out</button>
          {/if}
          {#if sk.on}
            <label class="live" title={sk.live ? `${name} shows what you watch while it plays` : `Each title goes to ${name} when you finish it`}>
              <input type="checkbox" role="switch" checked={sk.live} disabled={saving === `live-${key}`}
                onchange={(e) => save(`live-${key}`, { [`live_${key}`]: e.currentTarget.checked }, e.currentTarget.checked ? `${name}: live, shows "watching now"` : `${name}: sent when you finish`)} />
              <span>Live</span>
            </label>
          {/if}
        </div>
      {/each}
      <div class="sink">
        <Logo slug="discord" size={30} />
        <div class="dn"><b>Discord</b>
          <span>{setup.discord.on ? (setup.discord.connected ? 'On · your status shows what you watch' : 'On · open Discord on this computer to show it') : 'Off · what you watch is not shown'}</span>
        </div>
        <label class="live" title="What you watch as your Discord status, with the poster and time">
          <input type="checkbox" role="switch" checked={setup.discord.on} disabled={saving === 'discord'}
            onchange={(e) => save('discord', { discord: e.currentTarget.checked }, e.currentTarget.checked ? 'Discord status on' : 'Discord status off')} />
          <span>Status</span>
        </label>
      </div>
      <details class="more"><summary>What Live means</summary>
        <p class="tip"><b>Live</b> shows what you watch on your profile while it plays ("watching now"), from the box and Plex once the title is identified.
        Off, each title goes when you finish it. Either way it reaches your history once, only when you watched enough of it.</p></details>
      <p class="label">Counts as watched at</p>
      <div class="pct" role="radiogroup" aria-label="Counts as watched at">
        {#each [80, 85, 90] as p (p)}
          <button role="radio" aria-checked={setup.watched_percent === p} class:on={setup.watched_percent === p} disabled={saving === 'pct'}
            onclick={() => save('pct', { watched_percent: p }, `Counts as watched at ${p} %`)}>{p} %{p === 80 ? ' · Trakt & Simkl' : p === 90 ? ' · Plex' : ''}</button>
        {/each}
      </div>
    </div>
  </section>

  <h3 class="group">Access</h3>
  <section class="step" id="cloud">
    <div class="num" aria-hidden="true"></div>
    <div class="body">
      <h2>misala.tv {#if cloud?.state === 'linked'}<span class="pill on">Linked</span>{:else if cloud?.state === 'waiting'}<span class="pill warn">Waiting for the code</span>{/if}</h2>
      <p class="tip">Link this MiSalaTV to your account on misala.tv, to open it from there. What you watch stays on this computer: the account only knows this MiSalaTV is yours.</p>
      {#if cloud}
        <form class="row" onsubmit={renameServer}>
          <input bind:value={serverName} oninput={() => (nameEdited = true)} maxlength="40" placeholder="Living room PC" aria-label="Name of this computer" />
          <button class="ghost" disabled={cloudBusy || !nameEdited}>Save name</button>
        </form>
        <p class="small">The name your account shows for this computer, to tell your homes apart. Empty = the computer's own name.</p>
      {/if}
      {#if cloud?.state === 'linked'}
        <div class="sink">
          <div class="dn"><b>Linked to {cloud.account}</b><span>As “{cloud.name}” · {cloud.relay ? 'open from misala.tv, anywhere' : 'connecting to misala.tv…'}</span></div>
          <button class="ghost" disabled={cloudBusy} onclick={unlinkCloud}>Unlink</button>
        </div>
        <p class="small">On your phone, open <a href={cloud.site} target="_blank" rel="noopener">{cloud.site.replace(/^https:\/\//, '')}</a>, sign in and choose Open: it works on mobile data too. On Android, MiSalaTV's phone app is the app: it opens this dashboard inside it at home, and misala.tv away. On iPhone, Share → Add to Home Screen keeps it as an app.</p>
      {:else if cloud?.state === 'waiting'}
        <div class="note">
          <p>On <a href={cloud.site} target="_blank" rel="noopener">{cloud.site.replace(/^https:\/\//, '')}</a>, signed in, type this code:</p>
          <p class="ccode">{cloud.code}</p>
          <p class="small">Waiting… This changes by itself once it is typed there. The code works for 10 minutes.</p>
        </div>
      {:else if cloud}
        <button class="primary" disabled={cloudBusy} onclick={linkCloud}>{cloudBusy ? 'Asking misala.tv…' : 'Connect to misala.tv'}</button>
      {/if}
    </div>
  </section>

  <section class="step" id="remote">
    <div class="num" aria-hidden="true"></div>
    <div class="body">
      <h2>Remote access {#if remote?.on}<span class="pill on">On</span>{:else if remote}<span class="pill">Off</span>{/if}</h2>
      <p class="tip">Open MiSalaTV from your phone, tablet or another computer on the same Wi-Fi, with nothing to install. Each new device is allowed once from here: it shows a code, and you allow it.</p>
      {#if remote}
        <div class="sink">
          <div class="dn"><b>Open to my home network</b>
            <span>{remote.fixed ? 'On: config.toml serves MiSalaTV on the network (listen)' : remote.on ? 'On · devices you allow can open it' : remote.here ? 'Off · only this computer' : 'Off · turn it on from the computer MiSalaTV runs on'}</span>
          </div>
          <label class="live">
            <input type="checkbox" role="switch" checked={remote.on} disabled={remoteBusy || remote.fixed || (!remote.here && !remote.on)}
              onchange={(e) => setRemote(e.currentTarget.checked)} />
            <span>{remote.on ? 'On' : 'Off'}</span>
          </label>
        </div>
        {#if remote.on}
          {#if remote.urls?.length}
            <div class="note">
              <p>On your phone, connected to the same Wi-Fi, open:</p>
              {#each remote.urls as u (u)}<p class="url"><a href={u}>{u.replace(/^http:\/\//, '').replace(/\/$/, '')}</a></p>{/each}
              <p class="small">It asks to come in with a code; allow it here. On Android, MiSalaTV's phone app opens this dashboard inside it, with no code of its own: you need nothing else. On iPhone, Share → Add to Home Screen keeps it as an app.</p>
            </div>
          {:else}
            <p class="warn">This computer is not on a home network right now (no local address found).</p>
          {/if}
          {#each remote.pending as p (p.id)}
            <div class="sink">
              <div class="dn"><b>{p.kind === 'browser' ? `${p.name} wants to add what it plays (extension)` : `${p.name} wants to come in`}</b><span>{p.ip} · {#if p.typed}type the code its screen shows{:else}its screen shows <b class="pcode">{p.code}</b>{/if}</span></div>
              {#if p.typed}<input class="pcode-in" inputmode="numeric" maxlength="7" placeholder="000000" aria-label="The code it shows" bind:value={pairCodes[p.id]} />{/if}
              <button class="primary" disabled={p.typed && (pairCodes[p.id] ?? '').replace(/\s/g, '').length !== 6} onclick={async () => { try { remote = await api.answerPair(p.id, true, p.typed ? pairCodes[p.id] : undefined); toast(p.kind === 'browser' ? `${p.name} is linked` : `${p.name} can open MiSalaTV now`) } catch (e) { toast((e as Error).message) } }}>Allow</button>
              <button class="ghost" onclick={async () => { remote = await api.answerPair(p.id, false) }}>Refuse</button>
            </div>
          {/each}
        {/if}
        {#if remote.devices.length}
          <ul class="devs">
            {#each remote.devices as d (d.id)}
              <li>
                <div class="dn"><b>{d.name}</b><span>Allowed {when(d.added)}{d.seen ? ` · last opened ${when(d.seen)}` : ''}</span></div>
                <button class="ghost" onclick={() => forgetRemote(d.id, d.name)}>Remove</button>
              </li>
            {/each}
          </ul>
        {/if}
      {/if}
    </div>
  </section>

  <h3 class="group">Data</h3>
  <section class="step" id="s-pay">
    <div class="num" aria-hidden="true"></div>
    <div class="body">
      <h2>What you pay</h2>
      <p class="tip">Add each subscription's price to see what every hour you watch really costs. Services show up by themselves as MiSalaTV sees them.</p>
      <div class="row"><button class="ghost" onclick={() => go('services')}>Set prices →</button></div>
    </div>
  </section>

  <div id="s-import"><ImportPanel /></div>
  <div id="s-backup"><BackupPanel /></div>

  {#if signingIn}
    <SignInDialog service={signingIn.key} name={signingIn.name} onclose={(ok) => signedIn(signingIn?.name ?? '', ok)} />
  {/if}

  {#if setup.needed}
    <div class="finish">
      <p>You can come back to any of this from <b>Settings</b> in the menu.</p>
      <button class="primary" disabled={saving === 'done'} onclick={finish}>Done, show my history</button>
    </div>
  {/if}
  {/if}
</div>
</div>

<style>
  .page { counter-reset: step; padding: 32px 40px 72px; max-width: 1120px; width: 100%; margin: 0 auto; box-sizing: border-box;
    display: grid; grid-template-columns: 190px minmax(0, 1fr); column-gap: 40px; align-items: start; }
  .page.first { max-width: 900px; grid-template-columns: minmax(0, 1fr); }
  header { grid-column: 1 / -1; margin-bottom: 26px; }
  .content { grid-column: 2; display: flex; flex-direction: column; gap: 14px; min-width: 0; }
  .page.first .content { grid-column: 1; }
  .finish { margin-top: 18px; }
  h1 { margin: 0; font-size: 34px; }
  header p { margin: 6px 0 0; color: var(--muted); font-size: 14px; }
  /* the side index */
  .index { position: sticky; top: 24px; display: flex; flex-direction: column; gap: 2px; padding-top: 4px; }
  .index p { margin: 14px 0 4px 10px; font-size: 11px; font-weight: 700; letter-spacing: 0.08em; text-transform: uppercase; color: var(--muted); }
  .index p:first-child { margin-top: 0; }
  .index a { padding: 7px 10px; border-radius: 9px; font-size: 13.5px; color: var(--text-2); text-decoration: none; transition: background 0.15s, color 0.15s; }
  .index a:hover { background: var(--surface-3); color: var(--text); }
  .index a.here { background: var(--nav-active); color: var(--text); font-weight: 600; box-shadow: inset 2px 0 0 var(--accent); }
  .group { margin: 22px 0 0; font-family: var(--font); font-size: 12px; font-weight: 700; letter-spacing: 0.08em; text-transform: uppercase; color: var(--muted); }
  .group:first-child { margin-top: 0; }
  .step { display: flex; gap: 18px; padding: 22px 24px; border-radius: var(--radius); background: var(--surface); border: 1px solid var(--line);
    box-shadow: var(--shadow); scroll-margin-top: 24px; }
  #s-import, #s-backup { scroll-margin-top: 24px; }
  /* numbered steps only on the first run */
  .num { display: none; }
  .page.first .num { flex: 0 0 34px; height: 34px; border-radius: 17px; background: var(--accent-soft); color: var(--accent);
    font-family: var(--display); font-weight: 700; display: flex; align-items: center; justify-content: center; }
  .page.first .num::before { counter-increment: step; content: counter(step); }
  .page.first .group { display: none; }
  h2 .pill { margin-left: auto; }
  .more { margin: -2px 0 0; }
  .more summary { cursor: pointer; width: fit-content; font-size: 13px; font-weight: 600; color: var(--muted); list-style: none; }
  .more summary::-webkit-details-marker { display: none; }
  .more summary::after { content: ' ›'; display: inline-block; transition: transform 0.15s; }
  .more[open] summary::after { transform: rotate(90deg); }
  .more summary:hover { color: var(--text-2); }
  .more p { margin-top: 8px; }
  .label { margin: 2px 0 -4px; font-size: 13px; font-weight: 600; color: var(--text-2); }
  .small { font-size: 13px; }
  .tip a { color: var(--text); }
  .short { width: 70px; flex: 0 0 70px !important; text-transform: uppercase; }
  .sink { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; padding: 12px 14px; border-radius: 12px; background: var(--surface-2); border: 1px solid var(--line); }
  .finish { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 12px; padding: 18px 24px; border-radius: 18px; background: var(--accent-soft); }
  .finish p { margin: 0; font-size: 14px; color: var(--text-2); }
  .body { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 12px; }
  h2 { margin: 4px 0 0; font-size: 20px; display: flex; align-items: center; gap: 10px; }
  .tip { margin: 0; color: var(--text-2); font-size: 14px; line-height: 1.5; }
  .ok { margin: 0; color: var(--ok); font-size: 15px; }
  .warn { margin: 0; color: var(--accent); font-size: 14px; }
  .note { padding: 14px 16px; border-radius: 12px; background: #0d1b19; border: 1px solid #17403a; font-size: 14px; color: #cdeae5; line-height: 1.5; }
  .note p { margin: 0; } .note p + p { margin-top: 8px; }
  .ask { display: flex; flex-direction: column; gap: 12px; padding: 14px 16px; border-radius: 12px; background: #0d1b19; border: 1px solid #17403a; }
  .ask p { margin: 0; font-size: 14px; color: #cdeae5; line-height: 1.5; }
  .row { display: flex; flex-wrap: wrap; gap: 10px; }
  .primary { min-height: 42px; padding: 0 18px; border-radius: 11px; border: 0; background: var(--accent); color: var(--surface-2); font-weight: 700; font-size: 14px; }
  .primary:disabled { opacity: 0.55; cursor: default; }
  .ghost { min-height: 42px; padding: 0 16px; border-radius: 11px; border: 1px solid var(--line-2); background: none; color: var(--text-2); font-weight: 600; font-size: 14px; }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: 8px; }
  .devs li, .found li { display: flex; flex-wrap: wrap; align-items: center; gap: 12px; padding: 12px 14px; border-radius: 12px; background: var(--surface-2); border: 1px solid var(--line); }
  .devs li .ds { margin-left: auto; text-align: right; }
  .devs li > button { flex: none; }
  .rename { flex: 1; display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
  .rename input { flex: 1 1 180px; min-width: 0; }
  .rename small { flex-basis: 100%; color: var(--muted); }
  .dot { width: 10px; height: 10px; border-radius: 5px; background: #4b505a; flex: 0 0 auto; }
  .dot.playing, .dot.paused { background: var(--ok); } .dot.idle { background: #6ea8fe; } .dot.waiting { background: var(--accent); }
  .live { display: inline-flex; align-items: center; gap: 8px; font-size: 13px; font-weight: 600; cursor: pointer; }
  .live input { appearance: none; flex: none; width: 38px; height: 22px; min-width: 0; min-height: 0; padding: 0; border: 0;
    border-radius: 11px; background: var(--track); position: relative; cursor: pointer; transition: background 0.15s; margin: 0; }
  .live input::after { content: ''; position: absolute; top: 3px; left: 3px; width: 16px; height: 16px; border-radius: 8px; background: #cdd;
    transition: transform 0.15s; }
  .live input:checked { background: var(--ok); }
  .live input:checked::after { transform: translateX(16px); background: #fff; }
  .pct { display: flex; flex-wrap: wrap; gap: 6px; }
  .pct button { min-height: 36px; padding: 0 12px; border-radius: 10px; border: 1px solid var(--track); background: transparent; color: var(--text);
    font-size: 13px; font-weight: 600; }
  .pct button.on { background: var(--text); color: #0b0c0f; border-color: var(--text); }
  .dn { flex: 1; min-width: 160px; display: flex; flex-direction: column; }
  .dn span { font-size: 12px; color: var(--muted); }
  .ds { font-size: 13px; color: var(--text-2); }
  .ccode { font-family: var(--display); font-size: 34px; font-weight: 700; letter-spacing: 0.2em; color: var(--accent); margin: 6px 0; }
  .testsw { display: flex; align-items: center; gap: 6px; font-size: 13px; color: var(--text-2); cursor: pointer; }
  .fl { display: flex; align-items: center; gap: 12px; flex: 1; min-width: 220px; }
  .fa { display: flex; gap: 8px; }
  .added { font-size: 13px; color: var(--sent-fg); }
  input, select { min-height: 42px; padding: 0 12px; border-radius: 10px; background: var(--surface-2); border: 1px solid var(--line-2); color: var(--text); font: inherit; font-size: 14px; min-width: 0; }
  .fa input { width: 180px; }
  .vpn { margin-top: 12px; }
  .vpn small { font-weight: 400; color: var(--muted); }
  .manual { display: flex; flex-wrap: wrap; gap: 8px; }
  .manual input { flex: 1 1 180px; }
  code { font-size: 13px; color: var(--text); }
  .url { font-size: 18px; font-weight: 700; } .url a { color: var(--text); }
  .pcode { color: var(--accent); letter-spacing: 0.12em; }
  @media (max-width: 1100px) { .page { grid-template-columns: minmax(0, 1fr); } .index { display: none; } .content { grid-column: 1; } }
  @media (max-width: 640px) { .page { padding: 24px 16px 40px; } .step { padding: 18px 16px; gap: 12px; } .devs li .ds { margin-left: 22px; text-align: left; flex-basis: 100%; } }
  .pcode-in { width: 7.5em; min-height: 36px; padding: 0 10px; border-radius: 10px; border: 1px solid var(--line-2); background: transparent; color: var(--text); font-size: 18px; font-weight: 700; letter-spacing: 0.15em; font-variant-numeric: tabular-nums; }
</style>
