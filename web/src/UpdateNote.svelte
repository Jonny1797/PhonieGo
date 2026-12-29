<script lang="ts">
  // What every screen says about an update or going back: how far it is, and
  // afterwards how it ended, until someone dismisses that.
  import { box } from './box.svelte'
  import { t } from './i18n'

  const update = $derived(box.state.update)
  const run = $derived(update.operation)
  const result = $derived(update.result)
</script>

{#if run}
  <div class="offline" role="status">
    {#if !box.connected}
      {t('software.reconnecting')}
    {:else}
      {t(run.operation === 'rollback' ? 'software.goingBackTo' : 'software.updatingTo', { version: run.to ?? '' })}
      {t(`software.phase.${run.phase || 'starting'}`)}
    {/if}
  </div>
{:else if !box.connected}
  <div class="offline" role="status">{t('offline')}</div>
{/if}
{#if result?.result && !run}
  <div class="offer" role="region" aria-label={t('software.resultTitle')}>
    <span>{t(`software.result.${result.result}`, { version: update.version, to: result.to ?? '' })}</span>
    <button class="btn" onclick={box.dismissUpdate}>{t('software.dismiss')}</button>
  </div>
{/if}
