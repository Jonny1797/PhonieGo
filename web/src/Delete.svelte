<script lang="ts">
  import { t } from './i18n'

  // What to delete: the request fields of the folder, album or song, and its name for the question.
  let { target, name, ondone, onclose }: {
    target: Record<string, string>; name: string; ondone: () => void; onclose: () => void
  } = $props()

  interface Impact { songs: number; cards: { id: string; name: string }[] }
  let impact = $state<Impact | null>(null)
  let busy = $state(false)
  let failed = $state(false)

  // svelte-ignore state_referenced_locally
  const query = new URLSearchParams(target)
  $effect(() => {
    fetch('api/library/impact?' + query)
      .then((r) => (r.ok ? r.json() : Promise.reject()))
      .then((v) => (impact = v), () => (failed = true))
  })

  async function remove() {
    busy = true
    failed = false
    try {
      const r = await fetch('api/library/delete', { method: 'POST', body: new URLSearchParams(target) })
      if (!r.ok) throw new Error(r.statusText)
      ondone()
    } catch {
      failed = true
      busy = false
    }
  }
</script>

<div class="sheet" role="alertdialog" aria-label={t('delete.title')} aria-describedby="delete-text">
  <p id="delete-text"><strong>{t('delete.question', { name })}</strong></p>
  {#if impact}
    {#if impact.cards.length}
      <p>{t('delete.cards')}</p>
      <ul>{#each impact.cards as c (c.id)}<li>{c.name || c.id}</li>{/each}</ul>
    {/if}
  {/if}
  {#if busy}
    <progress aria-label={t('delete.progress')}></progress>
    <p role="status">{t('delete.progress')}</p>
  {/if}
  {#if failed}<p role="alert">{t('delete.failed')}</p>{/if}
  <div class="actions">
    <button class="btn" onclick={onclose} disabled={busy}>{t('delete.cancel')}</button>
    <button class="btn danger" onclick={remove} disabled={busy || !impact}>{t('delete.confirm')}</button>
  </div>
</div>
