<script lang="ts">
  // Settings: save the whole history to a file, and bring it back.
  import { api } from './api'
  import { toast } from './store.svelte'

  let input: HTMLInputElement
  let busy = $state(false)

  async function restore() {
    const f = input.files?.[0]
    input.value = ''
    if (!f) return
    if (!confirm(`Replace your history with the one in ${f.name}? What MiSalaTV recorded since that backup is lost. Your sign-ins and linked devices stay.`)) return
    busy = true
    try {
      await api.restoreBackup(f)
      toast('History restored. MiSalaTV is starting again…')
      setTimeout(() => location.reload(), 4000)
    } catch (e) {
      busy = false
      toast((e as Error).message)
    }
  }
</script>

<section class="step">
  <div class="num"></div>
  <div class="body">
    <h2>Backup</h2>
    <p class="tip">Your history lives on this computer (or TV). Save a copy now and then, and bring it back if you reset the TV, move to another computer or something goes wrong.
      The file has your history, lists, ratings and settings. <b>It has no passwords or sign-ins</b>: after a restore you stay connected as you are now.</p>
    <div class="row">
      <a class="primary" href="api/v1/backup" download>Download a backup</a>
      <input bind:this={input} type="file" accept=".db,application/vnd.sqlite3,application/x-sqlite3,application/octet-stream" hidden onchange={restore} />
      <button class="ghost" disabled={busy} onclick={() => input.click()}>{busy ? 'Restoring…' : 'Restore from a file'}</button>
    </div>
  </div>
</section>

<style>
  .step { display: flex; gap: 18px; padding: 22px 24px; border-radius: 18px; background: var(--surface); border: 1px solid var(--line); }
  /* numbered only on the first run, like the rest of Settings */
  .num { display: none; }
  :global(.page.first) .num { flex: 0 0 34px; height: 34px; border-radius: 17px; background: var(--accent-soft); color: var(--accent);
    font-family: var(--display); font-weight: 700; display: flex; align-items: center; justify-content: center; }
  :global(.page.first) .num::before { counter-increment: step; content: counter(step); }
  .body { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 12px; }
  h2 { margin: 4px 0 0; font-size: 20px; }
  .tip { margin: 0; color: var(--text-2); font-size: 14px; line-height: 1.5; }
  .row { display: flex; flex-wrap: wrap; gap: 10px; align-items: center; }
  .primary { display: inline-flex; align-items: center; min-height: 42px; padding: 0 18px; border-radius: 11px; background: var(--accent); color: var(--surface-2); font-weight: 700; font-size: 14px; text-decoration: none; }
  .ghost { min-height: 38px; padding: 0 14px; border-radius: 11px; border: 1px solid var(--line-2); background: none; color: var(--text-2); font-weight: 600; font-size: 13px; }
  .ghost:disabled { opacity: 0.55; }
  @media (max-width: 640px) { .step { padding: 18px 16px; gap: 12px; } }
</style>
