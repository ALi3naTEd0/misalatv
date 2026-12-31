<script lang="ts">
  import { onMount } from 'svelte'
  import Logo from './Logo.svelte'
  import { api } from './api'
  import { app, loadStatus, toast } from './store.svelte'
  import { sinkName, versionText } from './format'

  // MiSalaTV's apps and extensions linked to this copy, with their versions
  const APP: Record<string, string> = { browser: 'Extension', phoneapp: 'Phone app', androidtv: 'TV app', tvapp: 'TV app' }
  // the browsers last, together
  const linked = $derived((app.status?.devices ?? []).filter(d => APP[d.kind] && (d.kind === 'browser' || d.state?.app_linked))
    .sort((a, b) => Number(a.kind === 'browser') - Number(b.kind === 'browser')))

  const up = $derived(app.status?.update)
  let busy = $state(false)
  // looked for when this page opens, not only every few hours
  let look = $state<'on' | 'done' | 'failed'>('on')
  onMount(() => { api.checkUpdate().then(() => { look = 'done' }, () => { look = 'failed' }).finally(loadStatus) })
  async function act(fn: () => Promise<unknown>) {
    busy = true
    try { await fn() } catch (e) { toast((e as Error).message) } finally { await loadStatus(); busy = false }
  }
</script>

<div class="page read">
  <h1>About misala.tv</h1>
  <p class="lead">Your own history of what you watch on TV, kept on this computer. misala.tv organizes what already exists;
    Trakt, Simkl and Discord are optional places it sends to.</p>

  <section class="card">
    <h2>This copy</h2>
    <dl>
      <dt>Devices</dt><dd>{app.status?.devices.map(d => d.name).join(', ') || '—'}</dd>
      <dt>Sends to</dt><dd>{app.status?.sinks.map(sinkName).join(', ') || 'nowhere: it only records'}{app.status?.read_only ? ' (checking only)' : ''}</dd>
    </dl>
  </section>

  <section class="card">
    <h2>Versions</h2>
    <dl class="versions">
      <dt>misala.tv <small>computer</small></dt><dd title={app.status?.version}>{app.status ? versionText(app.status.version) : '…'}</dd>
      {#each linked as d (d.id)}
        <dt>{APP[d.kind]} <small>{d.name}</small></dt><dd title={d.state?.app_version}>{versionText(d.state?.app_version)}</dd>
      {/each}
    </dl>
    {#if up && up.how !== 'store'}
      <div class="up">
        <div>
          {#if up.working}<b>Updating to {up.latest}…</b><span>misala.tv is back in a moment.</span>
          {:else if up.latest}<b>{up.latest} is out</b>
            {#if up.error}<span class="err">{up.error}</span>
            {:else if up.how === 'docker'}<span>Pull the new image and start the container again: <code>docker pull ghcr.io/ali3nated0/misalatv</code></span>
            {:else if up.how === 'system'}<span>It comes with your system's updates: apt, dnf, or yay on Arch.</span>
            {:else if up.how === 'package'}<span><a href="https://github.com/ALi3naTEd0/misalatv/releases/tag/v{up.latest}" target="_blank" rel="noopener noreferrer">Download it</a> and install it over this one. Your history stays.</span>
            {:else if up.auto}<span>It installs by itself when nothing is playing.</span>
            {:else}<span>Your history stays.</span>{/if}
          {:else if look === 'on'}<b>Looking for a new version…</b>
          {:else if look === 'failed'}<b>Could not look for a new version</b><span>misala.tv tries again by itself.</span>
          {:else}<b>Up to date</b><span>{up.how === 'self' && up.auto ? 'New versions install by themselves when nothing is playing.' : up.how === 'system' ? "New versions come with your system's updates." : 'New versions show here.'}</span>{/if}
        </div>
        {#if up.how === 'self'}
          {#if up.latest && !up.working}<button class="primary" disabled={busy} onclick={() => act(api.updateNow)}>Update now</button>{/if}
          <label class="live"><input type="checkbox" role="switch" checked={up.auto} disabled={busy}
            onchange={(e) => { const on = e.currentTarget.checked; act(() => api.applySetup({ auto_update: on })) }} /><span>Automatic</span></label>
        {/if}
      </div>
    {/if}
    <p class="note">misala.tv and its TV and phone apps share one version. The browser extension has its own.
      <a href="https://github.com/ALi3naTEd0/misalatv/blob/main/CHANGELOG.md" target="_blank" rel="noopener noreferrer">What changed</a> · <a href="https://github.com/ALi3naTEd0/misalatv/blob/main/PRIVACY.md" target="_blank" rel="noopener noreferrer">Privacy</a></p>
  </section>

  <section class="card tmdb">
    <a href="https://www.themoviedb.org/" target="_blank" rel="noopener noreferrer" aria-label="The Movie Database (TMDB)">
      <Logo slug="themoviedatabase" size={56} color />
    </a>
    <div>
      <h2>Titles, posters and episodes from TMDB</h2>
      <p>This product uses the TMDB API but is not endorsed or certified by TMDB.</p>
    </div>
  </section>

  <section class="card">
    <h2>Credits</h2>
    <ul>
      <li>misala.tv uses Trakt but is not endorsed or certified by Trakt.</li>
      <li>Posters TMDB does not have yet come from IMDb's public pages.</li>
      <li>Episode lengths TMDB does not have yet come from <a href="https://thetvdb.com/subscribe" target="_blank" rel="noopener noreferrer">TheTVDB</a>
        (metadata provided by TheTVDB; please consider adding missing information or subscribing), then from Trakt.</li>
      <li>Service logos are from <a href="https://simpleicons.org/" target="_blank" rel="noopener noreferrer">Simple Icons</a> (CC0);
        Disney+'s wordmark from <a href="https://commons.wikimedia.org/wiki/File:Disney%2B_logo.svg" target="_blank" rel="noopener noreferrer">Wikimedia Commons</a>.
        Netflix, HBO Max, Disney+, Plex, YouTube, Tubi, Trakt, Simkl, Discord, IMDb, TheTVDB and TMDB are trademarks of their owners;
        misala.tv is not affiliated with them.</li>
      <li>Font: Inter (SIL Open Font License).</li>
    </ul>
    <p class="note">misala.tv is free and open source. If you like my open source work, you can support it on
      <a href="https://ko-fi.com/edfortuny" target="_blank" rel="noopener noreferrer">Ko-fi</a> or
      <a href="https://github.com/sponsors/ALi3naTEd0" target="_blank" rel="noopener noreferrer">GitHub Sponsors</a>.</p>
  </section>
</div>

<style>
  .card { padding: 26px 0; border-top: 1px solid var(--line); }
  .lead + .card { margin-top: 34px; }
  h2 { margin: 0 0 8px; font-size: 20px; }
  dl { display: grid; grid-template-columns: 120px 1fr; gap: 8px 16px; margin: 0; font-size: 14px; }
  .versions { grid-template-columns: minmax(0, 1fr) auto; }
  .versions dt { color: var(--text-2); }
  .versions small { color: var(--muted); font-size: 13px; margin-left: 6px; white-space: nowrap; }
  .up { display: flex; flex-wrap: wrap; align-items: center; gap: 12px 18px; margin-top: 18px; padding-top: 16px; border-top: 1px solid var(--line); }
  .up > div { flex: 1 1 260px; display: flex; flex-direction: column; gap: 3px; font-size: 14px; }
  .up b { font-weight: 500; }
  .up span { color: var(--muted); font-size: 13px; line-height: 1.5; }
  .up .err { color: #ffb4b8; }
  .up code { overflow-wrap: anywhere; }
  .note { margin: 14px 0 0; color: var(--muted); font-size: 13px; line-height: 1.5; }
  dt { color: var(--muted); }
  dd { margin: 0; }
  .tmdb { display: flex; align-items: center; gap: 20px; }
  .tmdb p { margin: 0; color: var(--text-2); font-size: 14px; }
  ul { margin: 0; padding-left: 18px; color: var(--text-2); font-size: 14px; line-height: 1.6; }
  @media (max-width: 640px) { dl:not(.versions) { grid-template-columns: 1fr; } }
</style>
