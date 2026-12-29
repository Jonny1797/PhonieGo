<script lang="ts">
  // What every screen says about an update or going back: how far it is, and
  // afterwards how it ended, until someone dismisses that.
  import { box } from './box.svelte'
  import { t } from './i18n'

  const update = $derived(box.state.update)
  const run = $derived(update.operation)
  const result = $derived(update.result)
  // Only these phases take the connection away by themselves.
  const restarts = $derived(run?.phase === 'restarting' || run?.phase === 'going_back')
  const back = $derived(result?.operation === 'rollback')
  // Going back that fails returns, and a result that isn't about an update reads
  // differently.
  const phase = $derived(run?.operation === 'rollback' && run.phase === 'going_back' ? 'software.back.returning' as const
    : `software.phase.${run?.phase || 'starting'}` as const)
  const message = $derived(back && (result?.result === 'rolled_back' || result?.result === 'start_failed')
    ? `software.back.${result.result}` as const : `software.result.${result?.result || 'failed'}` as const)
</script>

{#if !box.connected}
  <div class="offline" role="status">{t(restarts ? 'software.reconnecting' : 'offline')}</div>
{:else if run}
  <div class="offline" role="status">
    {t(run.operation === 'rollback' ? 'software.goingBackTo' : 'software.updatingTo', { version: run.to ?? '' })}
    {t(phase)}
  </div>
{/if}
{#if result?.result && !run}
  <div class="offer" role="region" aria-label={t(back ? 'software.back.resultTitle' : 'software.resultTitle')}>
    <span>{t(message, { version: update.version, to: result.to ?? '' })}</span>
    <button class="btn" onclick={box.dismissUpdate}>{t('software.dismiss')}</button>
  </div>
{/if}
