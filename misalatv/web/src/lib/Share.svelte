<script lang="ts">
  import { api, type Item, type Recap, type Session } from './api'
  import { nowCard, SIZES, yearCard, type Shape } from './cards'
  import { nowTexts, onTV, SITE, targets, yearTexts } from './share'
  import { dateText, episodeLine, hrs, titleOf } from './format'
  import { slugFor } from './logos'
  import { badges } from './quality'

  // what plays (session, item), or a year
  let { session, item, recap, label = 'Share what you are watching' }:
    { session?: Session; item?: Item; recap?: Recap; label?: string } = $props()

  // inside MiSalaTV's phone app: its web view has no Web Share, the app opens the share sheet
  type AppBridge = { share(text: string): void; shareImage(png: string, text: string, toInstagram: boolean): void; shareWhatsApp?(png: string, text: string): void }
  const app = typeof window !== 'undefined' ? (window as unknown as { MiSalaTVApp?: AppBridge }).MiSalaTVApp : undefined
  const touch = !!app || (typeof matchMedia !== 'undefined' && matchMedia('(pointer: coarse)').matches)
  const SHAPES: { id: Shape; name: string }[] = [{ id: 'story', name: 'Story' }, { id: 'post', name: 'Post' }, { id: 'wide', name: 'Wide' }]

  let dialog: HTMLDialogElement
  let shape = $state<Shape>(touch ? 'story' : 'wide')
  let texts = $state<string[]>([])
  let pick = $state(0)
  let blob = $state<Blob>()
  let src = $state('')
  let failed = $state(false)
  let note = $state('')
  let turn = 0

  const text = $derived(texts.length ? texts[pick % texts.length] : '')
  const full = $derived(`${text} ${SITE}`)
  // a link takes only words: in the app, WhatsApp gets the picture itself
  const list = $derived(targets(text, SITE).filter(t => !app || t.name !== 'WhatsApp'))
  const file = $derived(blob && new File([blob], recap ? `my-${recap.year}-on-tv.png` : 'on-my-tv.png', { type: 'image/png' }))
  // the phone's (or the computer's) share sheet takes the picture
  const sheet = $derived(!!app || (!!file && typeof navigator !== 'undefined' && !!navigator.canShare?.({ files: [file] })))
  const canCopy = typeof ClipboardItem !== 'undefined' && typeof navigator !== 'undefined' && !!navigator.clipboard?.write
  const copies = $derived(canCopy && !touch)

  // What plays goes on while this is open: the picture and the words are of
  // the moment Share was pressed.
  let shot: { session: Session; item?: Item } | undefined

  function open() {
    shot = session && { session: $state.snapshot(session) as Session, item: item && ($state.snapshot(item) as Item) }
    pick = 0
    note = ''
    if (recap) texts = yearTexts(recap.year, recap.hours, recap.movies.n, recap.episodes.n, recap.top_shows[0]?.title ?? recap.top_movies[0]?.title)
    else if (shot) texts = nowTexts(shot.session, shot.item)
    dialog.showModal()
    draw(shape)
  }

  async function draw(s: Shape) {
    const mine = ++turn
    shape = s
    failed = false
    blob = undefined
    let b: Blob | null = null
    try { b = recap ? await yearCard(await yearOf(recap), s) : shot ? await nowCard(await nowOf(shot.session, shot.item), s) : null } catch { /* said below */ }
    if (mine !== turn) return
    if (src) URL.revokeObjectURL(src)
    src = b ? URL.createObjectURL(b) : ''
    blob = b ?? undefined
    failed = !b
  }

  async function nowOf(s: Session, it?: Item) {
    const art = it?.ids.tmdb ? await api.art(it.kind === 'movie' ? 'movie' : 'show', it.ids.tmdb).catch(() => undefined) : undefined
    const total = s.duration_secs ?? (it?.runtime_min ? it.runtime_min * 60 : undefined)
    const left = s.progress !== undefined && total ? Math.round(((1 - Math.min(1, s.progress)) * total) / 60) : 0
    return {
      title: titleOf(s),
      line: it ? (it.kind === 'movie' ? [it.year, art?.genres?.slice(0, 2).join(', ')].filter(Boolean).join(' · ') : episodeLine(it)) : (s.hint?.subtitle ?? ''),
      service: s.app.name, slug: slugFor(s.app.id, s.app.name),
      marks: badges(s.quality),
      frac: s.progress, left: left > 0 ? `${left} min left` : undefined,
      paused: s.paused, tv: onTV(s), poster: it?.poster, plain: art?.plain_poster, backdrop: art?.backdrop, logo: art?.logo,
    }
  }

  async function yearOf(r: Recap) {
    const top = [...r.top_shows.map(t => ({ kind: 'show' as const, tmdb: t.tmdb, title: t.title, note: `${t.episodes} episode${t.episodes === 1 ? '' : 's'} · ${hrs(t.hours)}`, poster: t.poster })),
      ...r.top_movies.map(t => ({ kind: 'movie' as const, tmdb: t.tmdb, title: t.title, note: [t.year, hrs(t.hours)].filter(Boolean).join(' · '), poster: t.poster }))].slice(0, 3)
    const from = r.from ? new Date(r.from) : undefined
    return {
      year: r.year, hours: r.hours < 10 ? r.hours.toFixed(1) : Math.round(r.hours).toLocaleString('en-US'),
      since: from && from > new Date(r.year, 0, 8) ? dateText(from, { month: 'long', day: 'numeric' }) : undefined,
      stats: [{ n: String(r.movies.n), what: r.movies.n === 1 ? 'movie' : 'movies' }, { n: String(r.episodes.n), what: r.episodes.n === 1 ? 'episode' : 'episodes' },
        r.streak > 1 ? { n: String(r.streak), what: 'days in a row' } : { n: String(r.days), what: r.days === 1 ? 'day' : 'days' }],
      top: await Promise.all(top.map(async t => ({ ...t, backdrop: t.tmdb ? (await api.art(t.kind, t.tmdb).catch(() => undefined))?.backdrop : undefined }))),
      services: r.services,
    }
  }

  const base64 = (b: Blob) => new Promise<string>((ok) => {
    const r = new FileReader()
    r.onload = () => ok(String(r.result).split(',')[1] ?? '')
    r.readAsDataURL(b)
  })

  /** The picture with its words, to any app. */
  async function send(instagram = false) {
    if (!blob || !file) return
    if (app) { app.shareImage(await base64(blob), full, instagram); dialog.close(); return }
    try { await navigator.share({ files: [file], text: full }); dialog.close() } catch { /* closed */ }
  }
  /** The picture straight to WhatsApp, its words as the caption; an app from before that opens the share sheet. */
  async function whatsApp() {
    if (!blob || !app) return
    const png = await base64(blob)
    if (app.shareWhatsApp) app.shareWhatsApp(png, full)
    else app.shareImage(png, full, false)
    dialog.close()
  }
  /** On a computer the site opens with the words and the picture is already copied, to paste there. */
  async function go(e: MouseEvent, t: { name: string; href: string }) {
    if (!copies || !blob) { dialog.close(); return }
    e.preventDefault()
    // copied first: once the other page is in front, this one may not copy
    const copied = await navigator.clipboard.write([new ClipboardItem({ 'image/png': blob })]).then(() => true, () => false)
    window.open(t.href, '_blank', 'noopener,noreferrer')
    if (copied) { clearTimeout(saying); note = `Picture copied: paste it in ${t.name}` } else say('The picture could not be copied: save it and add it there')
  }
  function save() {
    if (!file) return
    const a = document.createElement('a')
    a.href = src
    a.download = file.name
    a.click()
    say('Saved')
  }
  async function copyPicture() {
    if (!blob) return
    try { await navigator.clipboard.write([new ClipboardItem({ 'image/png': blob })]); say('Picture copied: paste it in any chat or post') } catch { save() }
  }
  async function copyText() {
    try { await navigator.clipboard.writeText(full); say('Text copied') } catch { say('This browser does not let misala.tv copy') }
  }
  let saying: ReturnType<typeof setTimeout>
  function say(t: string) { note = t; clearTimeout(saying); saying = setTimeout(() => (note = ''), 3500) }
</script>

<button class="ghost" aria-haspopup="dialog" onclick={open}>
  <svg viewBox="0 0 24 24" width="16" height="16" aria-hidden="true"><path fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" d="M4 12v7a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1v-7M16 6l-4-4-4 4M12 2v13" /></svg>
  Share
</button>

<!-- a modal dialog sits above every section (the hero clips and stacks its own content) -->
<dialog bind:this={dialog} aria-label={label} onclick={(e) => e.target === dialog && dialog.close()}>
  <div class="sheet">
    <div class="stage">
      <div class="frame" style:aspect-ratio="{SIZES[shape][0]} / {SIZES[shape][1]}" class:busy={!blob && !failed}>
        {#if src && blob}<img {src} alt="The picture to share: {text}" />
        {:else if failed}<span class="msg">Could not make the picture</span>{/if}
      </div>
    </div>
    <div class="side">
      <div class="head">
        <h2>Share</h2>
        <button class="x" aria-label="Close" onclick={() => dialog.close()}>✕</button>
      </div>
      <div class="seg" role="group" aria-label="Shape of the picture">
        {#each SHAPES as s (s.id)}<button class:on={shape === s.id} aria-pressed={shape === s.id} onclick={() => draw(s.id)}>{s.name}</button>{/each}
      </div>
      <div class="words">
        <p>{text}</p>
        {#if texts.length > 1}<button onclick={() => pick++}>↻ Say it another way</button>{/if}
      </div>
      <div class="main">
        {#if sheet}<button class="primary" disabled={!blob} onclick={() => send()}>Share picture</button>
        {:else if canCopy}<button class="primary" disabled={!blob} onclick={copyPicture}>Copy picture</button>{/if}
        {#if app}<button class="ghost" disabled={!blob} onclick={whatsApp}>WhatsApp</button>
          <button class="ghost" disabled={!blob} onclick={() => send(true)}>Instagram</button>
        {:else}<button class="ghost" disabled={!blob} onclick={save}>Save picture</button>{/if}
      </div>
      <div class="only">
        <span>{copies ? 'Opens with the words, and the picture copied to paste' : 'Only the words'}</span>
        <div>
          {#each list as t (t.name)}
            <a href={t.href} target="_blank" rel="noopener noreferrer" onclick={(e) => go(e, t)}>{t.name}</a>
          {/each}
          <button onclick={copyText}>Copy</button>
        </div>
      </div>
      <p class="note" role="status">{note}</p>
    </div>
  </div>
</dialog>

<style>
  dialog { padding: 0; border: 0; border-radius: 18px; background: var(--surface); color: var(--text);
    width: min(920px, calc(100vw - 32px)); max-height: calc(100dvh - 32px); overflow: auto; box-shadow: 0 30px 80px rgba(0, 0, 0, 0.6); }
  dialog::backdrop { background: rgba(0, 0, 0, 0.7); }
  .sheet { display: grid; grid-template-columns: minmax(0, 1fr) 340px; }
  .stage { display: grid; place-items: center; padding: 24px; background: var(--surface-2); min-height: 540px; }
  .frame { position: relative; width: 100%; max-height: min(600px, calc(100dvh - 100px)); border-radius: 14px; overflow: hidden; background: #08090c;
    box-shadow: 0 18px 50px rgba(0, 0, 0, 0.55); display: grid; place-items: center; }
  .frame[style*='1080'] { width: auto; height: min(600px, calc(100dvh - 100px)); max-width: 100%; }
  .frame img { width: 100%; height: 100%; object-fit: contain; display: block; }
  .busy::after { content: ''; position: absolute; inset: 0; background: linear-gradient(100deg, transparent 30%, rgba(255, 255, 255, 0.07) 50%, transparent 70%);
    background-size: 220% 100%; animation: sweep 1.3s linear infinite; }
  @keyframes sweep { from { background-position: 160% 0; } to { background-position: -60% 0; } }
  .msg { color: var(--muted); font-size: 14px; }
  .side { display: flex; flex-direction: column; gap: 16px; padding: 20px; min-width: 0; }
  .head { display: flex; align-items: center; justify-content: space-between; }
  h2 { margin: 0; font-size: 22px; }
  .x { width: 40px; height: 40px; margin: -8px -8px -8px 0; border: 0; border-radius: 10px; background: none; color: var(--muted); font-size: 16px; }
  .x:hover { background: var(--surface-3); color: var(--text); }
  .seg { display: grid; grid-template-columns: repeat(3, 1fr); gap: 4px; padding: 4px; border-radius: 999px; background: rgba(255, 255, 255, 0.07); }
  .seg button { min-height: 38px; border: 0; border-radius: 999px; background: none; color: var(--muted); font-size: 14px; font-weight: 600; }
  .seg button.on { background: var(--text); color: var(--on-text); }
  .words { display: grid; gap: 8px; }
  .words p { margin: 0; font-size: 15px; line-height: 1.5; overflow-wrap: anywhere; }
  .words button { justify-self: start; min-height: 32px; padding: 0; border: 0; background: none; color: var(--text-2); font-size: 13px; font-weight: 600; }
  .main { display: grid; grid-template-columns: 1fr 1fr; gap: 8px; }
  .main button { min-height: 46px; padding: 0 10px; }
  .main button:only-child, .main button:first-child:nth-last-child(3) { grid-column: 1 / -1; }
  .only { display: grid; gap: 8px; }
  .only span { font-size: 13px; color: var(--muted); }
  .only div { display: flex; flex-wrap: wrap; gap: 6px; }
  .only a, .only button { display: inline-flex; align-items: center; min-height: 36px; padding: 0 12px; border-radius: 999px; border: 0;
    background: rgba(255, 255, 255, 0.08); color: var(--text); font-size: 13px; font-weight: 600; text-decoration: none; }
  .only a:hover, .only button:hover { background: var(--surface-3); color: var(--text); }
  .note { margin: 0; min-height: 18px; font-size: 13px; color: var(--text-2); }
  @media (max-width: 760px) {
    dialog { margin: auto auto 0; width: 100%; max-width: none; max-height: 94dvh; border-radius: 20px 20px 0 0; }
    .sheet { grid-template-columns: minmax(0, 1fr); }
    .stage { order: 1; min-height: 0; padding: 4px 20px 16px; background: none; }
    .side { display: contents; }
    .head { order: 0; padding: 16px 20px 12px; }
    .seg { order: 2; margin: 0 20px 12px; }
    .words { order: 3; margin: 0 20px 12px; }
    .main { order: 4; margin: 0 20px 16px; }
    .only { order: 5; margin: 0 20px; }
    .note { order: 6; margin: 10px 20px 16px; }
    .frame, .frame[style*='1080'] { max-height: 46dvh; }
    .frame[style*='1080'] { height: 46dvh; }
  }
  @media (prefers-reduced-motion: reduce) { .busy::after { animation: none; } }
</style>
