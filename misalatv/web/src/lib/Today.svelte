<script lang="ts">
  // The day at a glance, from midnight to now, and each title under it.
  import type { Session } from './api'
  import { clock } from './clock.svelte'
  import { howLong, time } from './format'
  import { byTitle } from './group'
  import Still from './Still.svelte'
  import TitleRow from './TitleRow.svelte'
  let { sessions }: { sessions: Session[] } = $props()

  const titles = $derived(byTitle(sessions))
  const total = $derived(titles.reduce((n, t) => n + t.secs, 0))
  const midnight = $derived.by(() => { const d = new Date(clock.now); d.setHours(0, 0, 0, 0); return d.getTime() })
  const MIN = 60_000, DAY = 24 * 60
  const now = $derived((clock.now - midnight) / MIN)
  // sittings of the same title close together are one block
  const blocks = $derived(titles.flatMap(t => {
    const out: { key: string; t: typeof t; at: number; end: number; parts: number[]; live: boolean }[] = []
    for (const s of t.sessions) {
      const at = (Date.parse(s.started_at) - midnight) / MIN
      const len = Math.max(1, s.open ? now - at : s.played_secs / 60)
      const last = out.at(-1)
      if (last && at - last.end < 45) { last.parts.push(len); last.end = Math.max(last.end, at + len); last.live ||= s.open }
      else out.push({ key: `${t.key}:${s.id}`, t, at, end: at + len, parts: [len], live: s.open })
    }
    return out
  }).filter(b => b.end - b.at >= 3))
  const hour = (h: number) => time(midnight + h * 3600_000)
</script>

<section aria-labelledby="today-h">
  <div class="sh"><h2 id="today-h">Today</h2>{#if sessions.length}<span>{howLong(total)}</span>{/if}</div>
  {#if titles.length}
    <div class="day" aria-hidden="true">
      {#each blocks as b (b.key)}
        <span class="blk" class:live={b.live} title="{b.t.title} · {time(midnight + b.at * MIN)}" style:left="{(b.at / DAY) * 100}%" style:width="{(Math.max(b.end - b.at, 8) / DAY) * 100}%">
          <Still kind={b.t.kind} tmdb={b.t.tmdb} poster={b.t.poster} title={b.t.title} size="w780" fill />
          {#each b.parts as p, i (i)}<i style:flex={p}></i>{/each}
        </span>
      {/each}
      <span class="base"></span>
      {#each [[0, 'Midnight', false], [6, hour(6), true], [12, 'Noon', false], [18, hour(18), true]] as [h, label, thin] (h)}
        {#if Math.abs((h as number) * 60 - now) > 75}<span class="tk" class:thin style:left="{(h as number) / 0.24}%">{label}</span>{/if}
      {/each}
      <span class="tk now" class:end={now > 1380} style:left="{(now / DAY) * 100}%">Now</span>
    </div>
    {#each titles as t (t.key)}<TitleRow {t} />{/each}
  {:else}
    <p>Nothing watched yet today.</p>
  {/if}
</section>

<style>
  .day { position: relative; height: 104px; margin-bottom: 40px; }
  .base { position: absolute; inset: 76px 0 auto; border-top: 1px solid var(--line); }
  .blk { position: absolute; top: 0; height: 64px; display: flex; overflow: hidden; border-radius: 5px; box-shadow: 0 0 0 2px var(--bg); }
  .blk.live { box-shadow: 0 0 0 2px var(--live); }
  .blk i { position: relative; border-right: 2px solid rgba(10, 10, 11, 0.75); }
  .blk i:last-child { border: 0; }
  .tk { position: absolute; top: 84px; transform: translateX(-50%); color: var(--muted); font-size: 13px; white-space: nowrap; }
  .tk[style*='left: 0%'] { transform: none; }
  .tk.now { color: var(--live); font-weight: 600; }
  .tk.now.end { transform: translateX(-100%); }
  p { margin: 0; color: var(--muted); }
  @media (max-width: 760px) { .tk.thin { display: none; } .blk { height: 52px; } }
</style>
