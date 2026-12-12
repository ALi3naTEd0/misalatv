<script lang="ts">
  import type { Item, Session } from './api'
  import { shareText, shareURL, storyCard, targets } from './share'
  import { episodeLine, titleOf } from './format'

  // what plays (session, item), or any post (text, link)
  let { session, item, post, link = '', label = 'Share what you are watching' }:
    { session?: Session; item?: Item; post?: string; link?: string; label?: string } = $props()

  let dialog: HTMLDialogElement
  let copied = $state(false)
  const text = $derived(post ?? (session ? shareText(session, item) : ''))
  const url = $derived(post !== undefined ? link : shareURL(item))
  const list = $derived(targets(text, url))
  // inside MiSalaTV's phone app: its web view has no Web Share, the app opens the share sheet
  type AppBridge = { share(text: string): void; shareImage(png: string, text: string, toInstagram: boolean): void }
  const app = typeof window !== 'undefined' ? (window as unknown as { MiSalaTVApp?: AppBridge }).MiSalaTVApp : undefined
  const native = !!app || (typeof navigator !== 'undefined' && 'share' in navigator)

  async function more() {
    if (app) app.share(url ? `${text} ${url}` : text)
    else try { await navigator.share(url ? { text, url } : { text }) } catch { /* closed */ }
    dialog.close()
  }
  // Instagram has no web compose page: it takes a picture. A story-sized
  // card of what plays goes to the phone's share sheet, where Instagram
  // offers Story, Reel, Chats and Feed; elsewhere it is saved to post.
  let igNote = $state('')
  async function instagram() {
    if (!session) return
    igNote = 'Making the picture…'
    const blob = await storyCard({ title: item ? item.title : titleOf(session), line: item ? episodeLine(item) : (session.hint?.subtitle ?? ''),
      where: `on ${session.app.name}`, poster: item?.poster })
    if (!blob) { igNote = 'Could not make the picture'; return }
    if (app) {
      const b64 = await new Promise<string>((ok) => { const r = new FileReader(); r.onload = () => ok(String(r.result).split(',')[1] ?? ''); r.readAsDataURL(blob) })
      app.shareImage(b64, url ? `${text} ${url}` : text, true)
      igNote = ''
      dialog.close()
      return
    }
    const file = new File([blob], 'misalatv-now-watching.png', { type: 'image/png' })
    if (native && navigator.canShare?.({ files: [file] })) {
      try { await navigator.share({ files: [file], text }); igNote = ''; dialog.close() } catch { igNote = '' }
      return
    }
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    a.download = file.name
    a.click()
    setTimeout(() => URL.revokeObjectURL(a.href), 5000)
    try { await navigator.clipboard.writeText(url ? `${text} ${url}` : text) } catch { /* no clipboard */ }
    igNote = 'Picture saved (text copied): post it from Instagram as a story, reel or message.'
  }
  async function copy() {
    try {
      await navigator.clipboard.writeText(url ? `${text} ${url}` : text)
      copied = true
      setTimeout(() => (copied = false), 1600)
    } catch { /* no clipboard (http) */ }
  }
</script>

<button class="btn" aria-haspopup="dialog" onclick={() => dialog.showModal()}>
  <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true"><path fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" d="M4 12v7a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1v-7M16 6l-4-4-4 4M12 2v13" /></svg>
  Share
</button>

<!-- a modal dialog sits above every section (the hero clips and stacks its own content) -->
<dialog bind:this={dialog} aria-label={label} onclick={(e) => e.target === dialog && dialog.close()}>
  <div class="menu">
    <p class="preview">{text}{#if url}<br /><span>{url}</span>{/if}</p>
    <div class="grid">
      {#each list as t (t.name)}
        <a href={t.href} target="_blank" rel="noopener noreferrer" onclick={() => dialog.close()}>{t.name}</a>
      {/each}
      {#if session}<button onclick={instagram}>Instagram</button>{/if}
      <button onclick={copy}>{copied ? 'Copied ✓' : 'Copy'}</button>
      {#if native}<button onclick={more}>More…</button>{/if}
    </div>
    {#if igNote}<p class="note" role="status">{igNote}</p>{/if}
    <button class="close" onclick={() => dialog.close()}>Close</button>
  </div>
</dialog>

<style>
  .btn { display: inline-flex; align-items: center; gap: 8px; min-height: 44px; padding: 0 16px; border-radius: 12px;
    border: 1px solid rgba(255, 255, 255, 0.18); background: rgba(255, 255, 255, 0.06); color: var(--text);
    font-weight: 700; font-size: 14px; }
  .btn:hover { background: rgba(255, 255, 255, 0.12); }
  dialog { padding: 0; border: 1px solid #3a2c44; border-radius: 16px; background: #1c1622; color: var(--text);
    width: min(360px, calc(100vw - 32px)); box-shadow: 0 20px 50px rgba(0, 0, 0, 0.55); }
  dialog::backdrop { background: rgba(0, 0, 0, 0.55); }
  .menu { padding: 16px; display: flex; flex-direction: column; gap: 12px; }
  .preview { margin: 0; font-size: 14px; line-height: 1.45; color: #e3d6ea; overflow-wrap: anywhere; }
  .preview span { color: #a995b6; font-size: 12px; }
  .grid { display: grid; grid-template-columns: repeat(2, 1fr); gap: 6px; }
  .grid a, .grid button { display: flex; align-items: center; justify-content: center; min-height: 44px; border-radius: 10px;
    background: rgba(255, 255, 255, 0.07); border: 0; color: var(--text); font-size: 14px; font-weight: 600;
    text-decoration: none; }
  .grid a:hover, .grid button:hover { background: rgba(255, 255, 255, 0.14); }
  .note { margin: 0; font-size: 13px; color: #a995b6; }
  .close { min-height: 40px; border: 0; border-radius: 10px; background: transparent; color: #a995b6; font-size: 13px; }
  @media (max-width: 640px) {
    dialog { margin: auto 16px 16px; width: auto; max-width: none; }
  }
</style>
