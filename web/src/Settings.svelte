<script lang="ts">
  import { box } from './box.svelte'
  import { t } from './i18n'
  import { pin } from './pin.svelte'
  import Software from './Software.svelte'
  import Wifi from './prototype/WifiPrototype.svelte' // PROTOTYPE

  const s = $derived(box.state)
  const locked = $derived(!!s.settings_error)
  let failed = $state(false)
  let confirming = $state(false)
  // What a slider shows while it is dragged, until it is let go.
  let dragging = $state<{ startup?: number; max?: number }>({})

  async function save(params: Record<string, string | number | boolean>) {
    failed = !(await box.saveSettings(params))
  }

  function saveMax(v: number) {
    // The startup volume can't be above the maximum: lower it along.
    save(v < s.startup_volume ? { max_volume: v, startup_volume: v } : { max_volume: v })
    dragging = { ...dragging, max: undefined }
  }

  function saveIdle(e: Event & { currentTarget: HTMLInputElement }) {
    const n = Number(e.currentTarget.value)
    if (!Number.isInteger(n) || n < 0) {
      e.currentTarget.value = String(s.idle_shutdown_minutes)
      return
    }
    save({ idle_shutdown_minutes: n })
  }

  let newPin = $state('')
  let pinNote = $state<'' | 'invalid' | 'failed'>('')

  async function savePin(e: Event) {
    e.preventDefault()
    if (!/^\d{4,8}$/.test(newPin)) { pinNote = 'invalid'; return }
    pinNote = (await pin.set(newPin)) ? '' : 'failed'
    if (!pinNote) newPin = ''
  }

  async function removePin() {
    pinNote = (await pin.remove()) ? '' : 'failed'
  }

  // A download link can't ask for the PIN, so the log is fetched first.
  async function downloadLog() {
    const r = await fetch('api/log')
    if (!r.ok) { failed = true; return }
    const a = document.createElement('a')
    a.href = URL.createObjectURL(await r.blob())
    a.download = 'phoniego.log'
    a.click()
    URL.revokeObjectURL(a.href)
  }

  function shutdown() {
    confirming = false
    box.command('shutdown')
  }
  // PROTOTYPE: variant A also separates all sections of this page.
  import { p } from './prototype/texts'
  import { view } from './prototype/view.svelte'
</script>

{#snippet error()}
  {#if s.settings_error}
    <div class="problem" role="alert">
      <strong>{t('settings.errorTitle')}</strong>
      <code>{s.settings_error}</code>
      <p>{t('settings.errorHelp')}</p>
    </div>
  {/if}
{/snippet}
{#snippet cardMode()}
  <fieldset class="field" disabled={locked}>
    <legend>{t('settings.cardMode')}</legend>
    <div class="seg" role="group" aria-label={t('settings.cardMode')}>
      {#each ['hold', 'tap'] as const as mode}
        <button type="button" aria-pressed={s.card_mode === mode} onclick={() => save({ card_mode: mode })}>
          {t(`settings.${mode}`)}
        </button>
      {/each}
    </div>
    <small>{t(s.card_mode === 'tap' ? 'settings.tapHint' : 'settings.holdHint')}</small>
  </fieldset>
{/snippet}
{#snippet startVol()}
  <label class="field">
    <span>{t('settings.startupVolume')}: <b>{dragging.startup ?? s.startup_volume}</b></span>
    <input type="range" min="0" max={s.max_volume} disabled={locked} value={s.startup_volume}
      oninput={(e) => (dragging = { ...dragging, startup: e.currentTarget.valueAsNumber })}
      onchange={(e) => { save({ startup_volume: e.currentTarget.valueAsNumber }); dragging = { ...dragging, startup: undefined } }} />
  </label>
{/snippet}
{#snippet maxVol()}
  <label class="field">
    <span>{t('settings.maxVolume')}: <b>{dragging.max ?? s.max_volume}</b></span>
    <input type="range" min="0" max="100" disabled={locked} value={s.max_volume}
      oninput={(e) => (dragging = { ...dragging, max: e.currentTarget.valueAsNumber })}
      onchange={(e) => saveMax(e.currentTarget.valueAsNumber)} />
  </label>
{/snippet}
{#snippet idle()}
  <label class="field">
    <span>{t('settings.idle')}</span>
    <input type="number" min="0" step="1" inputmode="numeric" disabled={locked} value={s.idle_shutdown_minutes} onchange={saveIdle} />
  </label>
{/snippet}
{#snippet sound()}
  <label class="check">
    <input type="checkbox" disabled={locked} checked={s.startup_sound} onchange={(e) => save({ startup_sound: e.currentTarget.checked })} />
    {t('settings.startupSound')}
  </label>
{/snippet}
{#snippet language()}
  <label class="field">
    <span>{t('settings.language')}</span>
    <select disabled={locked} value={s.language} onchange={(e) => save({ language: e.currentTarget.value })}>
      <option value="">{t('settings.langAuto')}</option>
      <option value="de">{t('settings.langDe')}</option>
      <option value="en">{t('settings.langEn')}</option>
    </select>
  </label>
{/snippet}
{#snippet pinForm()}
  <form class="field pin" onsubmit={savePin} aria-label={t('settings.pin')}>
    <span>{t('settings.pin')}</span>
    <small>{t('settings.pinHint')}</small>
    <small>{pin.status.set ? t('settings.pinOn') : t('settings.pinOff')}</small>
    <input type="password" inputmode="numeric" autocomplete="new-password" maxlength="8" disabled={locked}
      placeholder={view.variant === 'A' ? p('pinDigits') : t('settings.pinNew')} aria-label={t('settings.pinNew')} bind:value={newPin} />
    <div class="actions">
      <button type="submit" class="btn" disabled={locked || !newPin}>{pin.status.set ? t('settings.pinChange') : t('settings.pinSet')}</button>
      {#if pin.status.set}
        <button type="button" class="btn" disabled={locked} onclick={removePin}>{t('settings.pinRemove')}</button>
        {#if pin.status.unlocked}<button type="button" class="btn" onclick={() => pin.lock()}>{t('settings.pinLock')}</button>{/if}
      {/if}
    </div>
    {#if pin.status.set}<small>{t('settings.pinChanged')}</small>{/if}
    {#if pinNote === 'invalid'}<p class="problem" role="alert">{t('settings.pinInvalid')}</p>{/if}
    {#if pinNote === 'failed'}<p class="problem" role="alert">{t('settings.failed')}</p>{/if}
    <small>{t('settings.pinForgot')}</small>
  </form>
{/snippet}
{#snippet failure()}
  {#if failed}<p class="problem" role="alert">{t('settings.failed')}</p>{/if}
{/snippet}
{#snippet wifi()}
  <Wifi />
{/snippet}
{#snippet software()}
  <Software />
{/snippet}
{#snippet log()}
  <div class="field">
    <button type="button" class="btn" onclick={downloadLog}>{t('settings.log')}</button>
    <small>{t('settings.logHint')}</small>
  </div>
{/snippet}
{#snippet shutDown()}
  {#if confirming}
    <div class="sheet" role="alertdialog" aria-label={t('settings.shutdown')}>
      <p><strong>{t('settings.shutdownQuestion')}</strong></p>
      <div class="actions">
        <button type="button" class="btn" onclick={() => (confirming = false)}>{t('settings.cancel')}</button>
        <button type="button" class="btn danger" onclick={shutdown}>{t('settings.shutdownConfirm')}</button>
      </div>
    </div>
  {:else}
    <button type="button" class="btn danger" onclick={() => (confirming = true)}>{t('settings.shutdown')}</button>
  {/if}
{/snippet}
{#snippet buttons()}
  <small class="hint">{t('settings.buttonsHint')}</small>
{/snippet}

<div class="settings" class:p-grouped={view.variant === 'A'}>
  {#if view.variant === 'A'}
      {@render error()}
      {@render failure()}
    <section class="p-group"><h2>{p('gPlayback')}</h2><div class="p-gcard">
      {@render cardMode()}
      {@render startVol()}
      {@render maxVol()}
      {@render sound()}
    </div></section>
      {@render wifi()}
    <section class="p-group"><h2>{t('settings.pin')}</h2><div class="p-gcard">
      {@render pinForm()}
    </div></section>
    <section class="p-group"><h2>{t('software.title')}</h2><div class="p-gcard">
      {@render software()}
      {@render log()}
    </div></section>
    <section class="p-group"><h2>{p('gOther')}</h2><div class="p-gcard">
      {@render language()}
      {@render idle()}
      {@render buttons()}
      {@render shutDown()}
    </div></section>
  {:else}
      {@render error()}
      {@render cardMode()}
      {@render startVol()}
      {@render maxVol()}
      {@render idle()}
      {@render sound()}
      {@render language()}
      {@render pinForm()}
      {@render failure()}
      {@render wifi()}
      {@render software()}
      {@render log()}
      {@render shutDown()}
      {@render buttons()}
  {/if}
</div>
