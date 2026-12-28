<script lang="ts">
  import { box } from './box.svelte'
  import { t } from './i18n'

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

  function shutdown() {
    confirming = false
    box.command('shutdown')
  }
</script>

<div class="settings">
  {#if s.settings_error}
    <div class="problem" role="alert">
      <strong>{t('settings.errorTitle')}</strong>
      <code>{s.settings_error}</code>
      <p>{t('settings.errorHelp')}</p>
    </div>
  {/if}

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

  <label class="field">
    <span>{t('settings.startupVolume')}: <b>{dragging.startup ?? s.startup_volume}</b></span>
    <input type="range" min="0" max={s.max_volume} disabled={locked} value={s.startup_volume}
      oninput={(e) => (dragging = { ...dragging, startup: e.currentTarget.valueAsNumber })}
      onchange={(e) => { save({ startup_volume: e.currentTarget.valueAsNumber }); dragging = { ...dragging, startup: undefined } }} />
  </label>

  <label class="field">
    <span>{t('settings.maxVolume')}: <b>{dragging.max ?? s.max_volume}</b></span>
    <input type="range" min="0" max="100" disabled={locked} value={s.max_volume}
      oninput={(e) => (dragging = { ...dragging, max: e.currentTarget.valueAsNumber })}
      onchange={(e) => saveMax(e.currentTarget.valueAsNumber)} />
  </label>

  <label class="field">
    <span>{t('settings.idle')}</span>
    <input type="number" min="0" step="1" inputmode="numeric" disabled={locked} value={s.idle_shutdown_minutes} onchange={saveIdle} />
  </label>

  <label class="check">
    <input type="checkbox" disabled={locked} checked={s.startup_sound} onchange={(e) => save({ startup_sound: e.currentTarget.checked })} />
    {t('settings.startupSound')}
  </label>

  <label class="field">
    <span>{t('settings.language')}</span>
    <select disabled={locked} value={s.language} onchange={(e) => save({ language: e.currentTarget.value })}>
      <option value="">{t('settings.langAuto')}</option>
      <option value="de">{t('settings.langDe')}</option>
      <option value="en">{t('settings.langEn')}</option>
    </select>
  </label>

  {#if failed}<p class="problem" role="alert">{t('settings.failed')}</p>{/if}

  <div class="field">
    <a class="btn" href="api/log" download="phoniego.log">{t('settings.log')}</a>
    <small>{t('settings.logHint')}</small>
  </div>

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

  <small class="hint">{t('settings.buttonsHint')}</small>
</div>
