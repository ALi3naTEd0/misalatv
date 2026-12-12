<script lang="ts">
  // media servers: where you play from, not a screen you play on
  const LIBRARIES = ['plex', 'jellyfin', 'emby']
  // apps followed on their own (Kodi): what they play shows on the device it plays on
  const APPS = ['kodi']
  import { app, go, guesses, toIdentify, type Route } from './store.svelte'
  import { sinkName, versionText } from './format'
  import Logo from './Logo.svelte'
  import Fold from './Fold.svelte'
  import { folded } from './fold.svelte'

  const count = $derived(toIdentify(app.history).length + guesses(app.history).length)
  const STATE: Record<string, string> = { playing: 'Playing', paused: 'Paused', idle: 'On', off: 'Off', waiting: 'Not connected' }
  function deviceState(id: number) {
    const d = app.status?.devices.find(x => x.id === id)
    if (d?.state) return d.kind === 'phoneapp' && d.state.state === 'off' ? 'Linked' : STATE[d.state.state] ?? ''
    return app.now.some(s => s.device.id === id) ? 'Playing' : ''
  }
  const dotClass = (id: number) => app.status?.devices.find(x => x.id === id)?.state?.state ?? (app.now.some(s => s.device.id === id) ? 'playing' : '')
  const links = $derived<{ r: Route; label: string; icon: string }[]>([
    { r: 'home', label: 'Home', icon: 'M3 11l9-7 9 7v9a1 1 0 0 1-1 1h-5v-6H9v6H4a1 1 0 0 1-1-1z' },
    { r: 'history', label: 'History', icon: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 7v5l3 2' },
    { r: 'list', label: 'Your list', icon: 'M6 3h12a1 1 0 0 1 1 1v17l-7-4-7 4V4a1 1 0 0 1 1-1z' },
    { r: 'insights', label: 'Insights', icon: 'M4 20V10M10 20V4M16 20v-7M22 20H2' },
    { r: 'services', label: 'Services', icon: 'M2 7a2 2 0 0 1 2-2h16a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2zM2 10h20' },
    // TEMP: the test devices' home (see TestHome.svelte), while one is in test mode
    ...(app.status?.devices.some(d => d.test) ? [{ r: 'test' as Route, label: 'Test', icon: 'M9 3h6M10 3v6l-5 9a2 2 0 0 0 2 3h10a2 2 0 0 0 2-3l-5-9V3' }] : []),
    // where devices, Plex, Netflix, Trakt and Simkl are connected
    { r: 'setup', label: 'Settings', icon: 'M4 6h10M18 6h2M4 12h4M12 12h8M4 18h12M20 18h0M16 4v4M10 10v4M18 16v4' },
  ])
  // inside MiSalaTV's phone app, whose own bar already shows the icon and name
  const inApp = navigator.userAgent.includes('MiSalaTV-App')
  function toIdentifyTab() { sessionStorage.setItem('history-tab', 'identify'); go('history'); dispatchEvent(new Event('history-tab')) }
</script>

<nav aria-label="Main" class:inapp={inApp}>
  {#if !inApp}
    <a class="brand" href="#/" aria-label="MiSalaTV home">
      <img src="favicon.svg" alt="" width="34" height="34" />
      <span>MiSalaTV</span>
    </a>
  {/if}
  <!-- Where to watch reads as a search box: it looks anything up, not a page of yours -->
  <a class="find" class:active={app.route === 'where'} href="#/where" aria-current={app.route === 'where' ? 'page' : undefined}
    title="Where to watch: search any movie or show">
    <svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" aria-hidden="true"><circle cx="11" cy="11" r="7"/><path d="M21 21l-4.3-4.3"/></svg>
    <span class="lbl">Where to watch…</span>
  </a>
  <div class="links">
    {#each links as l (l.r)}
      <a class="item" class:active={app.route === l.r || (l.r === 'insights' && app.route === 'recap')} href={l.r === 'home' ? '#/' : `#/${l.r}`}
        aria-current={app.route === l.r ? 'page' : undefined}>
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d={l.icon} /></svg>
        <span class="lbl">{l.label}</span>
      </a>
    {/each}
    {#if count}
      <button class="item" onclick={toIdentifyTab}>
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" aria-hidden="true"><circle cx="11" cy="11" r="7"/><path d="M21 21l-4.3-4.3"/></svg>
        <span class="lbl grow">To identify</span>
        <span class="count">{count}</span>
      </button>
    {/if}
  </div>

  {#if app.status}
    <div class="side">
      <div class="label"><Fold id="nav-devices" controls="nav-devices">Devices</Fold></div>
      <div id="nav-devices" hidden={folded('nav-devices')}>
      {#each app.status.devices.filter(d => !LIBRARIES.includes(d.kind) && !APPS.includes(d.kind)) as d (d.id)}
        <div class="dev">
          <span class="dot {dotClass(d.id)}"></span>
          <span class="grow nm">{d.name}{#if d.test}<small class="test" title="Test mode: kept apart from your history">test</small>{/if}{#if d.state?.model}<small title="What the device says it is">{d.state.model}</small>{/if}</span>
          <span class="state">{deviceState(d.id)}</span>
        </div>
      {/each}
      <a class="add" href="#/setup">+ Add a TV or box</a>
      </div>
      {#if app.status.devices.some(d => LIBRARIES.includes(d.kind))}
        <div class="label"><Fold id="nav-library" controls="nav-library">Library</Fold></div>
        <div id="nav-library" hidden={folded('nav-library')}>
        {#each app.status.devices.filter(d => LIBRARIES.includes(d.kind)) as d (d.id)}
          {@const name = ({ plex: 'Plex', jellyfin: 'Jellyfin', emby: 'Emby' } as Record<string, string>)[d.kind]}
          <a class="dev link" href="#/setup" title="What plays on {name}, on any device, comes from your {name} server">
            <Logo slug={d.kind} size={24} fallback={name} />
            <span class="grow">{name}</span>
            <span class="state">{app.now.some(x => x.device.id === d.id) ? 'Playing' : d.kind === 'plex' || d.state?.state !== 'off' ? 'Connected' : d.kind === 'phoneapp' ? 'Linked' : 'Off'}</span>
          </a>
        {/each}
        </div>
      {/if}
      {#if app.status.sinks.length || app.status.discord !== 'off'}
        <div class="label"><Fold id="nav-sends" controls="nav-sends">Sends to</Fold></div>
        <div id="nav-sends" hidden={folded('nav-sends')}>
        {#each app.status.sinks as k (k)}
          <a class="dev link" href="#/setup" title="Connect or change {sinkName(k)} in Settings">
            <Logo slug={k} size={24} fallback={k} />
            <span class="grow">{sinkName(k)}</span>
            {#if app.status.read_only}<span class="state" title="Checks only while the old dashboard sends">check only</span>
            {:else if app.status.live?.includes(k)}<span class="livebadge" title="Live: {sinkName(k)} shows what you watch while it plays">live</span>{/if}
          </a>
        {/each}
        {#if app.status.discord !== 'off'}
          <a class="dev link" href="#/setup" title="What you watch shows as your Discord status (Settings to change it)">
            <Logo slug="discord" size={24} fallback="Discord" />
            <span class="grow">Discord</span>
            {#if app.status.discord === 'dry-run'}<span class="state">preview only</span>
            {:else if app.status.discord_live}<span class="livebadge" title="Live: your Discord status shows what you watch">live</span>{/if}
          </a>
        {/if}
        </div>
      {/if}
      <div class="label"><Fold id="nav-account" controls="nav-account">Account</Fold></div>
      <div id="nav-account" hidden={folded('nav-account')}>
      {#if app.status.cloud?.state === 'linked'}
        <a class="dev link" href="#/setup" title={app.status.cloud.relay ? `${app.status.cloud.name || 'This computer'} is linked to ${app.status.cloud.account} on misala.tv: open it from there, anywhere` : 'Linked; connecting to misala.tv…'}>
          <span class="dot {app.status.cloud.relay ? 'playing' : 'waiting'}"></span>
          <span class="grow nm">{app.status.cloud.name || 'This computer'}<small>{app.status.cloud.account}</small></span>
          <span class="state">Connected</span>
        </a>
      {:else}
        <a class="dev link" href="#/setup" title="Link this MiSalaTV to a misala.tv account, to open it from there">
          <span class="dot"></span>
          <span class="grow nm">misala.tv</span>
          <span class="state">{app.status.cloud?.state === 'waiting' ? 'Waiting for the code' : 'Connect'}</span>
        </a>
      {/if}
      </div>
      <a class="ver" href="#/about" class:on={app.route === 'about'}>About MiSalaTV · {versionText(app.status.version)}</a>
    </div>
  {/if}
</nav>

<style>
  .livebadge { display: inline-flex; align-items: center; gap: 5px; font-size: 11px; font-weight: 700; color: #86efac; text-transform: lowercase; }
  .livebadge::before { content: ""; width: 6px; height: 6px; border-radius: 3px; background: var(--ok); }
  a.dev.link { color: inherit; text-decoration: none; border-radius: 8px; }
  a.dev.link:hover { background: rgba(255, 255, 255, 0.05); }
  nav { flex: 1 1 220px; max-width: 250px; padding: 28px 18px; display: flex; flex-direction: column; gap: 6px;
    border-right: 1px solid #1e2027; position: sticky; top: 0; height: 100vh; overflow-y: auto; }
  .brand { display: flex; align-items: center; gap: 10px; padding: 0 10px 24px; text-decoration: none; color: var(--text); }
  .brand span { font-family: var(--display); font-weight: 700; font-size: 20px; letter-spacing: -0.02em; }
  .find { display: flex; align-items: center; gap: 10px; min-height: 42px; margin: 0 0 14px; padding: 0 14px; border-radius: 999px;
    color: var(--muted); text-decoration: none; font-size: 14px; background: #15171c; border: 1px solid var(--track);
    transition: border-color 0.15s, color 0.15s, box-shadow 0.15s; }
  .find svg { color: var(--accent); flex: none; }
  .find:hover, .find.active { color: var(--text); border-color: var(--accent); box-shadow: 0 0 0 3px var(--accent-soft); }
  .links { display: flex; flex-direction: column; gap: 6px; }
  .item { display: flex; align-items: center; gap: 12px; min-height: 44px; padding: 0 12px; border-radius: 10px;
    color: #b4b9c2; text-decoration: none; font-weight: 500; font-size: 15px; background: none; border: 0; text-align: left; }
  .item:hover { color: var(--text); background: #15171c; }
  .item.active { background: var(--nav-active); color: var(--text); font-weight: 600; }
  .count { min-width: 22px; height: 22px; padding: 0 7px; border-radius: 11px; background: var(--accent); color: var(--surface-2);
    font-size: 12px; font-weight: 700; display: flex; align-items: center; justify-content: center; }
  .side { display: flex; flex-direction: column; flex: 1; }
  .label { margin-top: 24px; padding: 0 12px 4px; font-size: 12px; font-weight: 600; letter-spacing: 0.08em;
    text-transform: uppercase; color: var(--muted); }
  .dev { display: flex; align-items: center; gap: 10px; min-height: 38px; padding: 0 12px; font-size: 14px; color: var(--text-2); }
  .grow { flex: 1; }
  .nm { display: flex; flex-direction: column; line-height: 1.25; min-width: 0; }
  .nm small.test { color: var(--accent); }
  .nm small { font-size: 11px; color: var(--muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  .dot { width: 8px; height: 8px; border-radius: 4px; background: #4b505a; }
  .dot.playing, .dot.paused { background: var(--ok); }
  .dot.idle { background: #6ea8fe; }
  .dot.waiting { background: var(--accent); }
  .add { display: block; padding: 6px 12px; font-size: 13px; color: var(--muted); text-decoration: none; }
  .add:hover { color: var(--accent); }
  .state { font-size: 12px; color: var(--muted); }
  .ver { margin-top: auto; padding: 24px 12px 0; font-size: 11px; color: #5b616c; text-decoration: none; }
  .ver:hover, .ver.on { color: var(--text-2); }
  @media (max-width: 760px) {
    nav { max-width: none; flex-basis: 100%; height: auto; position: sticky; z-index: 5; background: var(--bg);
      flex-direction: row; align-items: center; padding: 10px 12px; border-right: 0; border-bottom: 1px solid #1e2027; gap: 4px; }
    .brand { padding: 0 6px 0 0; }
    .brand span, .lbl, .side { display: none; }
    .find { order: 2; margin: 0; min-height: 40px; padding: 0 11px; }
    .links { flex-direction: row; gap: 2px; flex: 1; justify-content: flex-end; }
    .item { padding: 0 11px; }
    /* in the phone app (no brand here): the icons share the whole width */
    nav.inapp { padding: 8px 6px; gap: 0; }
    nav.inapp .links { justify-content: space-between; gap: 0; }
    nav.inapp .item { flex: 1; justify-content: center; padding: 0; }
    nav.inapp .find { flex: none; width: 44px; justify-content: center; padding: 0; margin-left: 4px; }
  }
</style>
