<script lang="ts">
  // The box's software: which version runs, whether there is a newer one, and
  // going back to the previous one.
  import { box } from './box.svelte'
  import { t } from './i18n'

  type Answer = { status: 'up_to_date' | 'available' | 'no_connection' | 'failed'; version?: string; notes_url?: string }

  const update = $derived(box.state.update)
  let checking = $state(false)
  let answer = $state<Answer | null>(null)
  /** What waits to be confirmed. */
  let confirming = $state<'' | 'install' | 'back'>('')
  let starting = $state(false)
  let problem = $state<'' | 'software.alreadyRunning' | 'software.uploadRunning' | 'software.installFailed' | 'software.goBackFailed'>('')

  const running = $derived(!!update.operation)
  const offered = $derived(answer?.status === 'available' ? answer.version! : '')
  // A run makes the answer of an earlier check out of date.
  $effect(() => { if (running) { answer = null; confirming = ''; problem = '' } })

  async function check() {
    checking = true
    answer = null
    confirming = ''
    problem = ''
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

  /** Starts an update or going back. What runs then comes with the state. */
  async function start(path: string, params: Record<string, string>, failed: 'software.installFailed' | 'software.goBackFailed') {
    confirming = ''
    starting = true
    problem = ''
    try {
      const r = await fetch(path, { method: 'POST', body: new URLSearchParams(params) })
      if (r.ok) answer = null
      // 403: the PIN wasn't entered.
      else if (r.status !== 403) {
        const { error } = await r.json().catch(() => ({}))
        problem = error === 'upload_running' ? 'software.uploadRunning'
          : error === 'update_running' ? 'software.alreadyRunning' : failed
      }
    } catch {
      problem = failed
    }
    starting = false
  }
</script>

{#snippet confirm(label: string, question: string, yes: string, run: () => void)}
  <div class="sheet" role="alertdialog" aria-label={label}>
    <p><strong>{question}</strong></p>
    <p>{t('software.installWarning')}</p>
    <div class="actions">
      <button type="button" class="btn" onclick={() => (confirming = '')}>{t('settings.cancel')}</button>
      <button type="button" class="btn danger" onclick={run}>{yes}</button>
    </div>
  </div>
{/snippet}

<section class="field software" aria-labelledby="software-title">
  <span id="software-title">{t('software.title')}</span>
  {#if !update.available}
    <small>{t('software.unavailable')}</small>
  {:else}
    <p>{t('software.version', { version: update.version })}</p>
    {#if update.previous}<small>{t('software.previous', { version: update.previous })}</small>{/if}
    <button type="button" class="btn" disabled={checking || starting || running} onclick={check}>{t('software.check')}</button>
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
    {#if offered && !running}
      {#if confirming === 'install'}
        {@render confirm(t('software.install', { version: offered }), t('software.installQuestion', { version: offered }),
          t('software.installConfirm'), () => start('api/update/install', { version: offered }, 'software.installFailed'))}
      {:else}
        <button type="button" class="btn" disabled={starting} onclick={() => (confirming = 'install')}>{t('software.install', { version: offered })}</button>
      {/if}
    {/if}
    {#if update.previous && !running}
      {#if confirming === 'back'}
        {@render confirm(t('software.goBack', { version: update.previous }), t('software.goBackQuestion', { version: update.previous }),
          t('software.goBackConfirm'), () => start('api/update/rollback', {}, 'software.goBackFailed'))}
      {:else}
        <button type="button" class="btn" disabled={starting} onclick={() => (confirming = 'back')}>{t('software.goBack', { version: update.previous })}</button>
      {/if}
    {/if}
    {#if problem}<p class="problem" role="alert">{t(problem)}</p>{/if}
  {/if}
</section>
