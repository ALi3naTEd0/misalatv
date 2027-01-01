<script lang="ts">
  import { dateText, versionText } from './format'
  import { onMount } from 'svelte'
  import { api, type FoundDevice, type NetflixStatus, type PrimeStatus, type CloudState, type RemoteState, type SetupChange, type SetupState } from './api'
  import Logo from './Logo.svelte'
  import ImportPanel from './ImportPanel.svelte'
  import BackupPanel from './BackupPanel.svelte'
  import JellyfinSetup from './JellyfinSetup.svelte'
  import KodiSetup from './KodiSetup.svelte'
  import PlayersSetup from './PlayersSetup.svelte'
  import EmbySetup from './EmbySetup.svelte'
  import SignInDialog from './SignInDialog.svelte'
  import { app, go, loadHistory, loadStatus, toast } from './store.svelte'

  const KIND: Record<string, string> = { androidtv: 'Android TV / Google TV', plex: 'Plex server', browser: 'Browser', phoneapp: 'Phone', jellyfin: 'Jellyfin server', kodi: 'Kodi', player: 'Video players' }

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
    if (!confirm(`Unlink this computer from ${cloud?.account}? You can link it again any time.`)) return
    cloudBusy = true
    try { cloud = await api.unlinkCloud(); loadStatus() } catch (e) { toast((e as Error).message) } finally { cloudBusy = false }
  }
  let remoteBusy = $state(false)
  async function loadRemote() { try { remote = await api.remote() } catch { /* next time */ } }
  async function setRemote(on: boolean) {
    remoteBusy = true
    try {
      remote = await api.setRemote(on)
      toast(remote.error || (on ? 'misala.tv is open to your home network' : 'misala.tv is only on this computer again'))
      return remote.on === on
    } catch (e) { toast((e as Error).message); return false } finally { remoteBusy = false }
  }
  async function forgetRemote(id: string, name: string) {
    if (!confirm(`Take ${name}'s access away? It has to be allowed again to open misala.tv.`)) return
    try { remote = await api.forgetRemote(id); toast(`${name} can no longer open misala.tv`) } catch (e) { toast((e as Error).message) }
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
    if (!confirm(`Sign misala.tv out of ${name}? It stops sending there until you connect again.`)) return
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
      toast(test ? `${d.name} is in test mode: its sessions stay apart. misala.tv restarts…` : `${d.name} counts as yours from now on; what it played in test mode stays apart. misala.tv restarts…`)
      setTimeout(() => { loadStatus(); loadHistory() }, 2500)
      return true
    } catch (e) { toast((e as Error).message); return false } finally { busyTest = undefined }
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
      toast(`${d.name} was removed. misala.tv restarts…`)
      setTimeout(() => { loadStatus() }, 2500)
    } catch (e) { toast((e as Error).message) } finally { busyTest = undefined }
  }
  async function unlinkApp(d: { id: number; name: string }) {
    if (!confirm(`Unlink the misala.tv app on ${d.name}? It stops reporting here until you link it again with a code.`)) return
    busyTest = d.id
    try {
      await api.unlinkApp(d.id)
      toast(`The app on ${d.name} was unlinked.`)
      loadStatus()
    } catch (e) { toast((e as Error).message) } finally { busyTest = undefined }
  }
  const tvs = $derived(app.status?.devices.filter(d => d.kind !== 'plex' && d.kind !== 'jellyfin' && d.kind !== 'emby' && d.kind !== 'kodi') ?? [])
  const has = (kind: string) => app.status?.devices.some(d => d.kind === kind)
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
  const sending = $derived(setup ? [setup.trakt.on && setup.trakt.available && 'Trakt', setup.simkl.on && setup.simkl.available && 'Simkl', setup.discord.on && 'Discord'].filter(Boolean) : [])
  let lang = $state('')
  let country = $state('')
  let tmdbKey = $state('')
  let plexUrl = $state('')
  let plexToken = $state('')
  // the first run shows every step open; after that each is a row with its state
  const first = $derived(!!setup?.needed)
  // Your devices opens by itself when there is something to do in it, once; after that it stays as
  // you leave it (the status comes again every 3 seconds, and must not close it on you)
  const devicesAsk = $derived(first || waiting.length > 0 || (!!app.status && !tvs.length))
  // Sections start open in the first setup. Not open={first}: that is set
  // again whenever something on the page changes, and closes what you opened
  const unfolded = (d: HTMLDetailsElement) => { d.open = first }
  let devicesOpen = $state(false)
  $effect(() => { if (devicesAsk) devicesOpen = true })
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
  /** A switch: f gets its new side, and it goes back when f says false. */
  const flip = (f: (on: boolean) => Promise<boolean | undefined>) => async (e: Event) => {
    const box = e.currentTarget as HTMLInputElement, on = box.checked
    if (await f(on) === false) box.checked = !on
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

<div class="page read" class:first>
  <header>
    {#if setup?.needed}
      <h1>Welcome to misala.tv</h1>
      <p class="lead">A few steps, each optional and each saved as you go. misala.tv starts recording as soon as one TV is connected.</p>
    {:else}
      <h1>Settings</h1>
      <p class="lead">Change anything at any time: misala.tv restarts by itself to use it.</p>
    {/if}
  </header>

  <div class="content">

  {#if setup}
  <h3 class="group">General</h3>
  <details class="step" id="s-lang" {@attach unfolded}>
    <summary><h2>Language and country {#if langSaved}<span class="pill plain">{LANGS.find(([k]) => k === setup?.language)?.[1] ?? setup.language}</span>{/if}</h2></summary>
    <div class="body">
      <p class="tip">Titles, episode names and posters come in this language. The country decides which catalog each app has, so misala.tv can recognize a title from the app it plays on.</p>
      <form class="manual" onsubmit={(e) => { e.preventDefault(); saveLang() }}>
        <select bind:value={lang} aria-label="Language">
          {#each LANGS as [k, name] (k)}<option value={k}>{name}</option>{/each}
        </select>
        <input class="short" bind:value={country} maxlength="2" placeholder="MX" aria-label="Country (two letters)" />
        <button class="primary" type="submit" disabled={saving === 'lang'}>{saving === 'lang' ? 'Saving…' : 'Save'}</button>
      </form>
    </div>
  </details>

  {#if !first}
  <details class="step" id="s-vpn">
    <summary><h2>Watching with a VPN {#if setup.vpn}<span class="pill on">On</span>{:else}<span class="pill">Off</span>{/if}</h2></summary>
    <div class="body">
      <p class="tip">Netflix, Prime Video and the rest have a different catalog in each country. If you use a VPN to watch what other countries have, turn this on: your List and Where to watch will also show what your services have there, and in which country.</p>
      <label class="live">
        <input type="checkbox" role="switch" checked={setup.vpn} disabled={saving === 'vpn'}
          onchange={flip((on) => save('vpn', { vpn: on }, on ? 'Other countries count: with your VPN' : 'Only your country counts'))} />
        <span>I use a VPN to watch</span>
      </label>
      <p class="tip small">It only changes what misala.tv shows you: it has no VPN of its own and does not touch your connection.</p>
    </div>
  </details>
  {/if}

  <!-- Looking titles up uses MiSalaTV's own TMDB key: the step shows only
       in a copy built without one, until a key is given. -->
  {#if !setup.tmdb.built_in && !setup.tmdb.set}
  <details class="step" {@attach unfolded}>
    <summary><h2>TMDB key</h2></summary>
    <div class="body">
        <p class="tip">misala.tv looks titles up on <a href="https://www.themoviedb.org" target="_blank" rel="noreferrer">TMDB</a>. Without a key it still records, but cannot recognize anything. A key is free:
          sign in at TMDB, open <a href="https://www.themoviedb.org/settings/api" target="_blank" rel="noreferrer">Settings → API</a>, and copy the <b>API Key</b>.</p>
        <form class="manual" onsubmit={(e) => { e.preventDefault(); saveKey() }}>
          <input bind:value={tmdbKey} placeholder="Paste your TMDB API key" aria-label="TMDB API key" autocomplete="off" required />
          <button class="primary" type="submit" disabled={!tmdbKey.trim() || saving === 'tmdb'}>{saving === 'tmdb' ? 'Checking…' : 'Check and save'}</button>
        </form>
    </div>
  </details>
  {/if}
  {/if}

  <h3 class="group">Devices</h3>
  <details class="step" id="s-devices" bind:open={devicesOpen}>
    <summary><h2>Your devices {#if tvs.length}<span class="pill" class:plain={!waiting.length} class:warn={waiting.length}>{waiting.length ? 'Accept it on the TV' : `${tvs.length} device${tvs.length === 1 ? '' : 's'}`}</span>{/if}</h2></summary>
    <div class="body">
      <p class="tip">misala.tv listens to Android TV / Google TV boxes and TVs on your network (Sony, TCL, Hisense, Philips and others run Google TV). Nothing to install on them.</p>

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
                {:else if d.kind === 'player' && d.state.state !== 'playing' && d.state.state !== 'paused'}On · nothing playing
                {:else if d.state.state === 'off'}Off or unreachable
                {:else if d.state.state === 'playing' || d.state.state === 'paused'}Connected · {d.state.app ?? d.state.state}
                {:else}Connected{/if}
              </span>
              {#if app.status?.test_mode}<!-- test_mode = true in config.toml, or a device in test mode -->
              <label class="testsw" title="Keep what it plays apart from your history: nothing goes to Trakt, Simkl or Discord. You see it in History → Test devices">
                <input type="checkbox" checked={!!d.test} disabled={busyTest === d.id} onchange={flip((on) => setTest(d, on))} />
                Test mode
              </label>
              {/if}
              {#if d.kind === 'browser'}
                <button class="ghost" disabled={busyTest === d.id} onclick={() => (renaming = { id: d.id, name: d.name })}>Rename</button>
              {/if}
              {#if d.kind === 'browser' || d.kind === 'kodi'}
                <button class="ghost" disabled={busyTest === d.id} onclick={() => removeBrowser(d)}>Remove</button>
              {:else if d.kind !== 'player' && d.state?.app_linked}
                <button class="ghost" disabled={busyTest === d.id} onclick={() => unlinkApp(d)} title="Its misala.tv app stops reporting here until you link it again with a code">Unlink app</button>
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
  </details>

  {#if setup}
  <h3 class="group">Streaming</h3>
  <details class="step" id="s-netflix" {@attach unfolded}>
    <summary><h2><Logo slug="netflix" size={22} /> Netflix {#if netflix?.profile}<span class="pill on">Connected</span>{:else if !setup.netflix}<span class="pill">Off</span>{/if}</h2></summary>
    <div class="body">
      <p class="tip">Netflix on a TV does not say what is playing. misala.tv reads your account's viewing activity instead, with a window it opens to sign in. Your password never reaches misala.tv.</p>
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
  </details>

  <details class="step" id="s-prime" {@attach unfolded}>
    <summary><h2><Logo slug="prime" size={22} /> Prime Video {#if prime?.works || prime?.resting}<span class="pill on">Connected</span>{:else if prime?.error}<span class="pill warn">{prime.error.includes('refusing') ? 'Waiting for Amazon' : 'Needs you'}</span>{/if}</h2></summary>
    <div class="body">
      <p class="tip">Prime Video on a TV does not say what is playing either. misala.tv reads your account's watch history instead, with a window it opens to sign in. Your password never reaches misala.tv.</p>
      {#if prime}
        {#if prime.connecting}
          <p class="tip">{prime.message || 'Opening Prime Video…'}</p>
        {:else if prime.saved}
          {#if prime.works}<p class="ok">✓ Connected{#if pvProfile} · reads the history of <b>{pvProfile}</b>{/if}</p>
          {:else if prime.resting}<p class="ok">✓ Connected{#if pvProfile} · reads the history of <b>{pvProfile}</b>{/if}</p>
            <p class="tip">Amazon closes the session after a while. misala.tv opens it again by itself when something you watch needs its title: a window shows on this computer for a few seconds.</p>
          {:else if prime.error}<p class="warn">{prime.error}</p>{/if}
          {#if pvMany && pvProfile && !prime.confirmed}
            <div class="ask">
              <p><b>Which Prime profile is used on the TV?</b> Each profile has its own history, and misala.tv reads one: now <b>{pvProfile}</b>. If the TV uses another, what you watch there is never found.</p>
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
  </details>

  <h3 class="group">Your libraries</h3>
  <details class="step" id="s-plex" {@attach unfolded}>
    <summary><h2><Logo slug="plex" size={22} /> Plex {#if setup.plex.on || setup.plex.account}<span class="pill on">Connected</span>{/if}</h2></summary>
    <div class="body">
      {#if setup.plex.on}
        <p class="ok">✓ Your Plex server is linked: exact titles, and what you watch on any device.</p>
        <p class="tip">Plex on your TV box is matched exactly too, on your server and on any server shared with you.</p>
        <details class="more"><summary>How it works</summary>
          <p class="tip">No webhook and no Plex Pass: misala.tv asks Plex itself, with your Plex token. Every few seconds it reads what is playing
          (the <b>Now playing</b> card and your Discord status), and every 5 minutes it brings in what Plex recorded as watched, from Plex's own
          database on this computer. Those go to Trakt and Simkl as they are, because Plex already marked them as watched.</p></details>
        <div class="row"><button class="ghost" disabled={saving === 'plex'} onclick={() => save('plex', { plex: { off: true } }, 'Plex disconnected')}>Disconnect</button></div>
      {:else if setup.plex.account}
        <p class="ok">✓ Your Plex account is connected: what you play in Plex on your TV box gets its exact title, from the server it plays from (yours or one shared with you, even far away).</p>
        <p class="tip">The Plex app on the box only says a name ("Hope"); Plex notes what your account played and when, so misala.tv picks the right one.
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
          ("Hope", 2013 and 2026), misala.tv guesses the newest and waits for you to confirm. If you have your own server on this computer it is linked too:
          you also get what you watch on devices misala.tv cannot read (your phone, the web, other TVs). No webhook or Plex Pass.</p></details>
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
  </details>

  <details class="step" id="s-jellyfin" {@attach unfolded}>
    <summary><h2><Logo slug="jellyfin" size={22} fallback="Jellyfin" /> Jellyfin {#if has('jellyfin')}<span class="pill on">Connected</span>{/if}</h2></summary>
    <div class="body">
      <JellyfinSetup />
    </div>
  </details>

  <details class="step" id="s-emby" {@attach unfolded}>
    <summary><h2><Logo slug="emby" size={22} fallback="Emby" /> Emby {#if has('emby')}<span class="pill on">Connected</span>{/if}</h2></summary>
    <div class="body">
      <EmbySetup />
    </div>
  </details>

  <details class="step" id="s-kodi" {@attach unfolded}>
    <summary><h2><Logo slug="kodi" size={22} fallback="Kodi" /> Kodi {#if has('kodi')}<span class="pill on">Connected</span>{/if}</h2></summary>
    <div class="body">
      <KodiSetup />
    </div>
  </details>

  <details class="step" id="s-players" {@attach unfolded}>
    <summary><h2><svg class="pc" viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="2.5" y="4" width="19" height="13" rx="2" /><path d="M8.5 20.5h7M12 17v3.5" /><path d="M10.3 7.9v5.2l4.3-2.6z" fill="currentColor" stroke-width="1.2" /></svg> Players on this computer {#if has('player')}<span class="pill on">On</span>{/if}</h2></summary>
    <div class="body">
      <PlayersSetup />
    </div>
  </details>

  <h3 class="group">Sharing</h3>
  <details class="step" id="s-sends" {@attach unfolded}>
    <summary><h2>Trakt, Simkl and Discord {#if sending.length}<span class="pill on">{sending.join(', ')}</span>{:else}<span class="pill">Off</span>{/if}</h2></summary>
    <div class="body">
      <p class="tip">Identified titles go to Trakt and Simkl by ID, once you watched most of them. misala.tv keeps your own history either way.</p>
      {#each [['trakt', 'Trakt', setup.trakt], ['simkl', 'Simkl', setup.simkl]] as const as [key, name, sk] (key)}
        <div class="sink">
          <Logo slug={key} size={30} />
          <div class="dn"><b>{name}</b>
            <span class:warn={sk.reconnect}>{sk.reconnect ? `Signed in${sk.account ? ` as ${sk.account}` : ''}, but read only: connect again to send` : sk.own ? `${sk.on ? 'On' : 'Off'} · signed in${sk.account ? ` as ${sk.account}` : ''}`
              : sk.on && sk.available ? `On${sk.via ? ` · signed in through ${sk.via}` : ''}` : sk.available ? `Ready · signed in through ${sk.via}` : sk.can_sign_in ? 'Not connected' : (sk.note || 'Sign-in from misala.tv is coming')}</span>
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
                onchange={flip((on) => save(`live-${key}`, { [`live_${key}`]: on }, on ? `${name}: live, shows "watching now"` : `${name}: sent when you finish`))} />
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
            onchange={flip((on) => save('discord', { discord: on }, on ? 'Discord status on' : 'Discord status off'))} />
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
  </details>

  <h3 class="group">Access</h3>
  <details class="step" id="cloud" {@attach unfolded}>
    <summary><h2>Your account {#if cloud?.state === 'linked'}<span class="pill on">Linked</span>{:else if cloud?.state === 'waiting'}<span class="pill warn">Waiting for the code</span>{/if}</h2></summary>
    <div class="body">
      <p class="tip">Link this computer to your free misala.tv account, to open your dashboard from anywhere. What you watch stays on this computer: the account only knows this one is yours. If you like, it can also keep an encrypted copy (Backup, below).</p>
      {#if cloud}
        <form class="row" onsubmit={renameServer}>
          <input bind:value={serverName} oninput={() => (nameEdited = true)} maxlength="40" placeholder="Living room PC" aria-label="Name of this computer" />
          <button class="ghost" disabled={cloudBusy || !nameEdited}>Save name</button>
        </form>
        <p class="small">The name your account shows for this computer, to tell your homes apart. Empty = the computer's own name.</p>
      {/if}
      {#if cloud?.state === 'linked'}
        <div class="sink">
          <div class="dn"><b>Linked to {cloud.account}</b><span>As “{cloud.name}” · {cloud.relay ? 'opens from anywhere' : 'connecting…'}</span></div>
          <button class="ghost" disabled={cloudBusy} onclick={unlinkCloud}>Unlink</button>
        </div>
        <p class="small">On your phone, open <a href={cloud.site} target="_blank" rel="noopener">{cloud.site.replace(/^https:\/\//, '')}</a>, sign in and choose Open: it works on mobile data too. On Android, use the misala.tv phone app: it opens this dashboard inside it at home, and your account away. On iPhone, Share → Add to Home Screen keeps it as an app.</p>
      {:else if cloud?.state === 'waiting'}
        <div class="note">
          <p>On <a href={cloud.site} target="_blank" rel="noopener">{cloud.site.replace(/^https:\/\//, '')}</a>, signed in, type this code:</p>
          <p class="ccode">{cloud.code}</p>
          <p class="small">Waiting… This changes by itself once it is typed there. The code works for 10 minutes.</p>
        </div>
      {:else if cloud}
        <button class="primary" disabled={cloudBusy} onclick={linkCloud}>{cloudBusy ? 'Asking for a code…' : 'Connect your account'}</button>
      {/if}
    </div>
  </details>

  <details class="step" id="remote" {@attach unfolded}>
    <summary><h2>Remote access {#if remote?.on}<span class="pill on">On</span>{:else if remote}<span class="pill">Off</span>{/if}</h2></summary>
    <div class="body">
      <p class="tip">Open misala.tv from your phone, tablet or another computer on the same Wi-Fi, with nothing to install. Each new device is allowed once from here: it shows a code, and you allow it.</p>
      {#if remote}
        <div class="sink">
          <div class="dn"><b>Open to my home network</b>
            <span>{remote.fixed ? 'On: config.toml serves misala.tv on the network (listen)' : remote.on ? 'On · devices you allow can open it' : remote.here ? 'Off · only this computer' : 'Off · turn it on from the computer misala.tv runs on'}</span>
          </div>
          <label class="live">
            <input type="checkbox" role="switch" checked={remote.on} disabled={remoteBusy || remote.fixed || (!remote.here && !remote.on)}
              onchange={flip(setRemote)} />
            <span>{remote.on ? 'On' : 'Off'}</span>
          </label>
        </div>
        {#if remote.on}
          {#if remote.urls?.length}
            <div class="note">
              <p>On your phone, connected to the same Wi-Fi, open:</p>
              {#each remote.urls as u (u)}<p class="url"><a href={u}>{u.replace(/^http:\/\//, '').replace(/\/$/, '')}</a></p>{/each}
              <p class="small">It asks to come in with a code; allow it here. On Android, misala.tv's phone app opens this dashboard inside it, with no code of its own: you need nothing else. On iPhone, Share → Add to Home Screen keeps it as an app.</p>
            </div>
          {:else}
            <p class="warn">This computer is not on a home network right now (no local address found).</p>
          {/if}
          {#each remote.pending as p (p.id)}
            <div class="sink">
              <div class="dn"><b>{p.kind === 'browser' ? `${p.name} wants to add what it plays (extension)` : `${p.name} wants to come in`}</b><span>{p.ip} · {#if p.typed}type the code its screen shows{:else}its screen shows <b class="pcode">{p.code}</b>{/if}</span></div>
              {#if p.typed}<input class="pcode-in" inputmode="numeric" maxlength="7" placeholder="000000" aria-label="The code it shows" bind:value={pairCodes[p.id]} />{/if}
              <button class="primary" disabled={p.typed && (pairCodes[p.id] ?? '').replace(/\s/g, '').length !== 6} onclick={async () => { try { remote = await api.answerPair(p.id, true, p.typed ? pairCodes[p.id] : undefined); toast(p.kind === 'browser' ? `${p.name} is linked` : `${p.name} can open misala.tv now`) } catch (e) { toast((e as Error).message) } }}>Allow</button>
              <button class="ghost" onclick={async () => { try { remote = await api.answerPair(p.id, false) } catch (e) { toast((e as Error).message) } }}>Refuse</button>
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
  </details>

  <h3 class="group">Data</h3>
  <a class="step go" href="#/services"><h2>What you pay</h2></a>

  <div id="s-import"><ImportPanel open={first} /></div>
  <div id="s-backup"><BackupPanel open={first} /></div>

  {#if !first}<a class="step go" href="#/about"><h2>About misala.tv <span class="pill plain">{versionText(app.status?.version)}</span></h2></a>{/if}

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
  .pc { flex: none; }
  .page { counter-reset: step; }
  .group { margin: 52px 0 10px; font-size: 20px; }
  .first .group { display: none; }
  .first .content { margin-top: 34px; }
  .small, .tip.small { font-size: 13px; }
  .short { width: 80px; flex: 0 0 80px !important; text-transform: uppercase; }
  .label { margin: 8px 0 -4px; font-weight: 600; font-size: 14px; }
  .more summary { width: fit-content; color: var(--muted); font-size: 14px; cursor: pointer; list-style: none; text-decoration: underline; text-decoration-color: var(--line-2); text-underline-offset: 4px; }
  .more summary::-webkit-details-marker { display: none; }
  .more summary:hover { color: var(--text); }
  .more p { margin-top: 10px; }
  .finish { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 14px; margin-top: 40px; }
  .finish p { margin: 0; color: var(--text-2); }
  .ask { display: grid; gap: 12px; }
  .ask p { margin: 0; }
  ul { list-style: none; margin: 0; padding: 0; }
  .devs li, .found li { display: flex; flex-wrap: wrap; align-items: center; gap: 8px 14px; padding: 12px 0; border-top: 1px solid var(--line); }
  .devs li:first-child, .found li:first-child { border-top: 0; }
  .devs li .ds { margin-left: auto; text-align: right; }
  .devs button, .fa button { min-height: 36px; padding: 0 14px; font-size: 13px; }
  .rename { flex: 1; display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
  .rename input { flex: 1 1 180px; }
  .rename small { flex-basis: 100%; color: var(--muted); }
  .dot { width: 7px; height: 7px; border-radius: 50%; background: #6b6a6e; flex: none; }
  .dot.playing, .dot.paused { background: var(--ok); } .dot.waiting { background: var(--warn); }
  .ds { font-size: 14px; color: var(--text-2); }
  .pct { display: flex; flex-wrap: wrap; gap: 8px; }
  .pct button { min-height: 38px; padding: 0 16px; border: 0; border-radius: 999px; background: rgba(255, 255, 255, 0.08); color: var(--text-2); font-size: 14px; font-weight: 500; }
  .pct button.on { background: var(--text); color: var(--on-text); }
  .ccode { font-size: 34px; font-weight: 600; letter-spacing: 0.16em; }
  .testsw { display: flex; align-items: center; gap: 6px; font-size: 13px; color: var(--text-2); cursor: pointer; }
  .testsw input { accent-color: var(--text); }
  .fl { display: flex; align-items: center; gap: 14px; flex: 1; min-width: 220px; }
  .fa { display: flex; gap: 8px; }
  .fa input { width: 180px; }
  .added { font-size: 14px; color: var(--text-2); }
  code { font-size: 13px; }
  .url { font-size: 18px; font-weight: 600; }
  .pcode { letter-spacing: 0.12em; }
  .pcode-in { width: 8em; font-size: 18px; font-weight: 600; letter-spacing: 0.15em; font-variant-numeric: tabular-nums; }
  @media (max-width: 640px) { .devs li .ds { margin-left: 21px; text-align: left; flex-basis: 100%; } }
</style>
