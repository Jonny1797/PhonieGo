<script lang="ts">
  import { pin } from './pin.svelte'
  import { t } from './i18n'

  let value = $state('')
  let busy = $state(false)
  let input = $state<HTMLInputElement>()

  $effect(() => { if (pin.asking) { value = ''; input?.focus() } })

  async function submit(e: Event) {
    e.preventDefault()
    if (busy || !value) return
    busy = true
    await pin.unlock(value)
    busy = false
    value = ''
  }
</script>

{#if pin.asking}
  <div class="pin-backdrop">
    <div class="pin-dialog" role="dialog" aria-modal="true" aria-label={t('pin.title')}>
    <form onsubmit={submit}>
      <h2>{t('pin.title')}</h2>
      <p>{t('pin.text')}</p>
      <input bind:this={input} bind:value type="password" inputmode="numeric" autocomplete="off" maxlength="8"
        aria-label={t('pin.label')} aria-invalid={pin.error ? 'true' : undefined} />
      {#if pin.error === 'wrong'}<p class="bad" role="alert">{t('pin.wrong')}</p>{/if}
      {#if pin.error === 'wait'}<p class="bad" role="alert">{t('pin.wait', { seconds: pin.wait })}</p>{/if}
      <div class="actions">
        <button type="button" class="btn" onclick={pin.cancel}>{t('settings.cancel')}</button>
        <button type="submit" class="btn primary" disabled={busy || !value}>{t('pin.unlock')}</button>
      </div>
    </form>
    </div>
  </div>
{/if}
