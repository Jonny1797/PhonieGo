<script lang="ts">
  // The Wi-Fi the box is connected to, and the networks it knows.
  import { box } from './box.svelte'
  import { t } from './i18n'
  import { pin } from './pin.svelte'

  type Known = { name: string; in_use: boolean }

  const wifi = $derived(box.state.wifi)
  let known = $state<Known[] | null>(null)
  /** A locked browser doesn't ask for the list: the PIN sheet would open on its own. */
  const locked = $derived(pin.status.set && !pin.status.unlocked)
  let failed = $state(false)
  /** The network whose removal waits to be confirmed. */
  let confirming = $state<string | null>(null)

  async function load() {
    try {
      const r = await fetch('api/wifi/known', { cache: 'no-store' })
      failed = !r.ok
      known = r.ok ? await r.json() : null
    } catch {
      failed = true
    }
  }

  // The list is read again whenever the connection changes.
  $effect(() => {
    if (!wifi?.manageable || locked) return
    void [wifi.connection, wifi.network]
    load()
  })

  async function remove(name: string) {
    confirming = null
    try {
      const r = await fetch('api/wifi/forget', { method: 'POST', body: new URLSearchParams({ name }) })
      failed = !r.ok
    } catch {
      failed = true
    }
    await load()
  }
</script>

<section class="field wifi" aria-labelledby="wifi-title">
  <span id="wifi-title">{t('wifi.title')}</span>
  {#if !wifi?.manageable}
    <small>{t('wifi.unmanageable')}</small>
  {:else}
    <p role="status">{wifi.connection === 'connected' ? t('wifi.connected', { network: wifi.network }) : t('wifi.none')}</p>
    {#if locked}
      <small>{t('wifi.locked')}</small>
      <button type="button" class="btn" onclick={() => pin.ask()}>{t('wifi.unlock')}</button>
    {:else if known}
      <small>{t('wifi.known')}</small>
      {#if known.length === 0}
        <small>{t('wifi.noneKnown')}</small>
      {:else}
        <ul class="known">
          {#each known as n (n.name)}
            <li>
              <span class="name">{n.name}{#if n.in_use} <em>({t('wifi.inUse')})</em>{/if}</span>
              <button type="button" class="btn" aria-label={t('wifi.remove', { network: n.name })}
                onclick={() => (n.in_use ? (confirming = n.name) : remove(n.name))}>{t('wifi.removeConfirm')}</button>
            </li>
          {/each}
        </ul>
      {/if}
    {/if}
    {#if confirming}
      <div class="sheet" role="alertdialog" aria-label={t('wifi.removeQuestion', { network: confirming })}>
        <p><strong>{t('wifi.removeQuestion', { network: confirming })}</strong></p>
        <p>{t('wifi.removeInUse')}</p>
        <div class="actions">
          <button type="button" class="btn" onclick={() => (confirming = null)}>{t('settings.cancel')}</button>
          <button type="button" class="btn danger" onclick={() => remove(confirming!)}>{t('wifi.removeConfirm')}</button>
        </div>
      </div>
    {/if}
    {#if failed}<p class="problem" role="alert">{t('wifi.failed')}</p>{/if}
  {/if}
</section>
