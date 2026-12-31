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
    if (!confirm(`Replace your history with the one in ${f.name}? What misala.tv recorded since that backup is lost. Your sign-ins and linked devices stay.`)) return
    busy = true
    try {
      await api.restoreBackup(f)
      toast('History restored. misala.tv is starting again…')
      setTimeout(() => location.reload(), 4000)
    } catch (e) {
      busy = false
      toast((e as Error).message)
    }
  }

  let { open = false }: { open?: boolean } = $props()
</script>

<details class="step" open={open}>
  <summary><h2>Backup</h2></summary>
  <div class="body">
    <p class="tip">Your history lives on this computer (or TV). Save a copy now and then, and bring it back if you reset the TV, move to another computer or something goes wrong.
      The file has your history, lists, ratings and settings. <b>It has no passwords or sign-ins</b>: after a restore you stay connected as you are now.</p>
    <div class="row">
      <a class="primary" href="api/v1/backup" download>Download a backup</a>
      <input bind:this={input} type="file" accept=".db,application/vnd.sqlite3,application/x-sqlite3,application/octet-stream" hidden onchange={restore} />
      <button class="ghost" disabled={busy} onclick={() => input.click()}>{busy ? 'Restoring…' : 'Restore from a file'}</button>
    </div>
  </div>
</details>
