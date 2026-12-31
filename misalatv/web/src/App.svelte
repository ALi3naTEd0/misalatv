<script lang="ts">
  import { onMount } from 'svelte'
  import History from './lib/History.svelte'
  import Home from './lib/Home.svelte'
  import IdentifyDialog from './lib/IdentifyDialog.svelte'
  import Insights from './lib/Insights.svelte'
  import Recap from './lib/Recap.svelte'
  import List from './lib/List.svelte'
  import Where from './lib/Where.svelte'
  import Nav from './lib/Nav.svelte'
  import Services from './lib/Services.svelte'
  import About from './lib/About.svelte'
  import Browser from './lib/Browser.svelte'
  import TestHome from './lib/TestHome.svelte' // TEMP: test devices' home
  import Setup from './lib/Setup.svelte'
  import Pair from './lib/Pair.svelte'
  import PairAsk from './lib/PairAsk.svelte'
  import { markState, tabIcon } from './lib/mark.svelte'
  import { app, go, loadHistory, loadNow, loadRatings, loadStatus } from './lib/store.svelte'

  onMount(() => {
    loadStatus(); loadNow(); loadHistory(); loadRatings()
    const timers = [setInterval(loadNow, 5000), setInterval(loadHistory, 30000), setInterval(loadStatus, 60000)]
    return () => timers.forEach(clearInterval)
  })
  // a first run opens the setup assistant once
  let sentToSetup = false
  $effect(() => {
    if (!sentToSetup && app.status) { sentToSetup = true; if (app.status.setup_needed && app.route === 'home') go('setup') }
  })
  const titles = { home: 'misala.tv', history: 'History · misala.tv', list: 'Your list · misala.tv', where: 'Where to watch · misala.tv', insights: 'Insights · misala.tv', recap: 'Your year · misala.tv', services: 'What you pay · misala.tv', about: 'About · misala.tv', browser: 'Your browser · misala.tv', test: 'Test · misala.tv', setup: 'Settings · misala.tv' }
  $effect(() => { document.title = titles[app.route] })
  // the tab's icon says what goes on, like the mark in the header
  $effect(() => { document.querySelector<HTMLLinkElement>('link[rel="icon"]')!.href = tabIcon(markState()) })
</script>

{#if app.pairing}
<Pair />
{:else}
<PairAsk />
{#if app.offline}<div class="offline" role="status">Can't reach misala.tv. Retrying…</div>{/if}
<Nav />
<main>
  {#if app.route === 'history'}<History />
  {:else if app.route === 'insights'}<Insights />
  {:else if app.route === 'recap'}<Recap />
  {:else if app.route === 'list'}<List />
  {:else if app.route === 'where'}<Where />
  {:else if app.route === 'services'}<Services />
  {:else if app.route === 'about'}<About />
  {:else if app.route === 'browser'}<Browser />
  {:else if app.route === 'test'}<TestHome /><!-- TEMP -->
  {:else if app.route === 'setup'}<Setup />
  {:else}<Home />{/if}
</main>

{#if app.identifying}
  {#key app.identifying.id}<IdentifyDialog session={app.identifying} />{/key}
{/if}
{/if}
{#if app.toast}<div class="toast" role="status">{app.toast}</div>{/if}

<style>
  .offline { padding: 10px var(--side); background: #3a1d1f; color: #ffb4b8; font-size: 14px; }
  .toast { position: fixed; left: 50%; bottom: 28px; transform: translateX(-50%); z-index: 50; max-width: calc(100vw - 32px);
    padding: 13px 20px; border-radius: 14px; background: var(--text); color: var(--on-text); font-size: 14px; font-weight: 600;
    box-shadow: 0 16px 40px rgba(0, 0, 0, 0.5); animation: up 0.18s ease-out; }
  @keyframes up { from { transform: translate(-50%, 8px); opacity: 0; } }
  @media (max-width: 760px) { .toast { bottom: 88px; width: max-content; } }
</style>
