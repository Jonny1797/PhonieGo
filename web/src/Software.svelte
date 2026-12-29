<script lang="ts">
  // The box's software: which version runs, and whether there is a newer one.
  import { box } from './box.svelte'
  import { t } from './i18n'

  type Answer = { status: 'up_to_date' | 'available' | 'no_connection' | 'failed'; version?: string; notes_url?: string }

  const update = $derived(box.state.update)
  let checking = $state(false)
  let answer = $state<Answer | null>(null)

  async function check() {
    checking = true
    answer = null
    try {
      const r = await fetch('api/update/check', { method: 'POST' })
      if (r.ok) answer = await r.json()
      // 403: the PIN wasn't entered, so there is nothing to say.
      else if (r.status !== 403) answer = { status: 'failed' }
    } catch {
      answer = { status: 'failed' }
    }
    checking = false
  }
</script>

<section class="field software" aria-labelledby="software-title">
  <span id="software-title">{t('software.title')}</span>
  {#if !update.available}
    <small>{t('software.unavailable')}</small>
  {:else}
    <p>{t('software.version', { version: update.version })}</p>
    {#if update.previous}<small>{t('software.previous', { version: update.previous })}</small>{/if}
    <button type="button" class="btn" disabled={checking} onclick={check}>{t('software.check')}</button>
    <div role="status">
      {#if checking}
        <p>{t('software.checking')}</p>
      {:else if answer?.status === 'available'}
        <p><strong>{t('software.available', { version: answer.version! })}</strong></p>
        <a href={answer.notes_url} target="_blank" rel="noopener noreferrer">{t('software.notes')}</a>
      {:else if answer?.status === 'up_to_date'}
        <p>{t('software.upToDate')}</p>
      {:else if answer}
        <p class="problem">{t(answer.status === 'no_connection' ? 'software.noConnection' : 'software.failed')}</p>
      {/if}
    </div>
  {/if}
</section>
